/**
 * Panel ↔ page bridge (03 §2.1, §4.6, §6).
 *
 * Same contract the legacy `page-bridge.js` exposes — `read` / `write` /
 * `submit` / `probe` — so the React panel only ever sees four promises and no
 * call site cares which mode it is in.
 *
 *   real: relay to the content scripts through the background worker
 *   demo: drive the sample-page iframe directly
 */
export interface PageRead {
  task_id?: string;
  fact_id?: string;
  claim?: string;
}

export interface WriteResult {
  ok: boolean;
  failed?: string[];
  attempts?: number;
  error?: string;
}

export interface SubmitResult {
  ok: boolean;
  reason?: string | null;
}

export interface ProbeResult {
  state: string;
  hit: { result?: string; total?: number; matched?: number } | null;
  detail?: string;
}

export interface PageResult {
  adoption_status: string;
  rewritten_claim: string;
  explanation: string;
  links: string[];
}

export interface PageBridge {
  read(): Promise<PageRead>;
  write(result: PageResult): Promise<WriteResult>;
  submit(kind: 'continue' | 'stop'): Promise<SubmitResult>;
  probe(req: { content_id: string; link: string; raw_key_text: string[] }): Promise<ProbeResult>;
}

function hasRuntime(): boolean {
  const c = (globalThis as { chrome?: any }).chrome;
  return !!(c && c.runtime && typeof c.runtime.sendMessage === 'function');
}

function broker(msg: Record<string, unknown>): Promise<any> {
  return new Promise((resolve, reject) => {
    const chrome = (globalThis as { chrome?: any }).chrome;
    chrome.runtime.sendMessage({ __broker: true, ...msg }, (reply: any) => {
      const err = chrome.runtime.lastError;
      if (err) return reject(new Error(err.message || String(err)));
      if (!reply) return reject(new Error('background 无响应'));
      if (reply.ok === false) return reject(new Error(reply.error || 'background 返回失败'));
      resolve(reply);
    });
  });
}

const demoCache: Record<string, { at: number; value: ProbeResult }> = {};

function demoPage(frameOf: () => HTMLIFrameElement | null): PageBridge {
  const adapter = () => {
    const frame = frameOf();
    if (!frame || !frame.contentWindow) return null;
    try {
      return (frame.contentWindow as any).MSFVPageAdapter || null;
    } catch {
      return null;
    }
  };
  const probeApi = () => (globalThis as any).MSFVEvidenceProbe || null;

  return {
    read: async () => {
      const a = adapter();
      if (!a) return {};
      try {
        return { task_id: a.readTaskId(), fact_id: a.readFactId(), claim: a.readClaim() };
      } catch {
        return {};
      }
    },
    write: async (result) => {
      const a = adapter();
      if (!a) return { ok: false, failed: ['adapter'], attempts: 0 };
      try {
        return { attempts: 1, ...a.writeResult(result) };
      } catch (e) {
        return { ok: false, failed: ['adapter'], attempts: 1, error: String(e) };
      }
    },
    submit: async (kind) => {
      const a = adapter();
      if (!a) return { ok: false, reason: 'adapter' };
      try {
        const ok = kind === 'stop' ? a.clickSubmitAndStop() : a.clickSubmitAndContinue();
        const frame = frameOf();
        if (ok && frame?.contentWindow && typeof (frame.contentWindow as any).advanceFact === 'function' && kind !== 'stop') {
          // The sample page cycles facts on submit; doing it here keeps the
          // advance synchronous with the panel's expectation.
          (frame.contentWindow as any).advanceFact();
        }
        return { ok, reason: ok ? null : 'button_not_found' };
      } catch (e) {
        return { ok: false, reason: String(e) };
      }
    },
    probe: async (req) => {
      const p = probeApi();
      if (!p) return { state: 'ok', hit: null, detail: 'probe 未加载' };
      const key = String(req.link || '');
      const cached = demoCache[key];
      if (cached && Date.now() - cached.at < 5 * 60 * 1000) return cached.value;
      // The evidence page's text is not readable cross-document without CORS, so
      // the sample page's own text stands in for it in demo mode.
      let text = '';
      try {
        const frame = frameOf();
        text = frame?.contentWindow ? frame.contentWindow.document.body.innerText || '' : '';
      } catch {
        text = '';
      }
      const raw = (req.raw_key_text || []).filter((s) => String(s).trim() !== '');
      const value: ProbeResult = {
        state: 'ok',
        hit: p.summariseResult(raw.length ? p.hitRawKeyText(raw, text) : []),
        detail: '样例页正文',
      };
      demoCache[key] = { at: Date.now(), value };
      return value;
    },
  };
}

function livePage(tabIdOf: () => number | null): PageBridge {
  const withTab = <T>(fn: (id: number) => Promise<T>): Promise<T> => {
    const id = tabIdOf();
    if (id == null) return Promise.reject(new Error('没有绑定的目标标签页'));
    return fn(id);
  };
  const envelope = (kind: string, payload: unknown) => ({ __broker: true, kind, payload });

  return {
    read: () =>
      withTab(async (id) => {
        const r = await broker({ kind: 'relay', tabId: id, envelope: envelope('read', {}) });
        return r.reply || {};
      }),
    write: (result) =>
      withTab(async (id) => {
        // 03 §7.2 step 4: bring the target tab forward before writing.
        await broker({ kind: 'focus-tab', tabId: id }).catch(() => undefined);
        const r = await broker({ kind: 'relay', tabId: id, envelope: envelope('write', result) });
        return r.reply || { ok: false, failed: ['no_reply'] };
      }),
    submit: (kind) =>
      withTab(async (id) => {
        const r = await broker({ kind: 'relay', tabId: id, envelope: envelope(kind === 'stop' ? 'stop' : 'continue', {}) });
        return r.reply || { ok: false, reason: 'no_reply' };
      }),
    probe: async (req) => {
      const id = tabIdOf();
      if (id == null) return { state: 'ok', hit: null, detail: '未绑定目标标签页' };
      try {
        const r = await broker({
          kind: 'probe-evidence', tabId: id, contentId: req.content_id, rawKeyText: req.raw_key_text,
        });
        return {
          state: r.page_state || 'ok',
          hit: r.result || null,
          detail: r.signals?.title || '',
        };
      } catch (e) {
        // The tab is gone or the probe refused: report a reachability failure
        // rather than pretending the evidence is fine.
        return { state: 'error', hit: null, detail: String(e instanceof Error ? e.message : e) };
      }
    },
  };
}

export function makePageBridge(opts: {
  mode: 'demo' | 'live';
  frame?: () => HTMLIFrameElement | null;
  tabId?: () => number | null;
}): PageBridge {
  if (opts.mode === 'live' && hasRuntime()) return livePage(opts.tabId || (() => null));
  return demoPage(opts.frame || (() => null));
}
