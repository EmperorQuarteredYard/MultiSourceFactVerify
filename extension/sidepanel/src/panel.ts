/**
 * Side panel state and effects (03 §1): connection lifecycle, event fan-out,
 * evidence probing and the four page operations.
 *
 * The panel is a React view over one state object; every rule the design doc
 * pins lives here rather than in a component:
 *   - 06 §3.2 event dedupe and `last_event_id` persistence,
 *   - 03 §3.1 reconnect backoff and heartbeat,
 *   - 03 §4.5 evidence probing (cache, auto-unrelated, manual feedback wins),
 *   - 03 §7.2 write → verify → click → report ordering.
 */
import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { createAppClient, type AppClient } from '../../../web/shared/api/app';
import { createStore } from '../../../web/shared/api/transport';
import type { SocketLike } from '../../../web/shared/mock/socket';
import { makePageBridge, type PageBridge, type ProbeResult } from './bridge';
import { clientMsgId, eventItemId, eventTaskId, isOwnEvent, ownsItem, pickCurrent } from './scope';

// 03 §3.1: reconnect backoff, in milliseconds.
const BACKOFF_MS = [1000, 2000, 4000, 8000, 16000, 30000];
const MAX_LOGS = 800;

export type Phase = 'idle' | 'connecting' | 'online' | 'offline';
export type Pane = 'workbench' | 'sample' | 'config' | 'logs';

export interface PanelItem {
  item_id: string;
  task_id: string;
  fact_id: string;
  claim_text?: string;
  status: string;
  adoption_status: string;
  rewritten_claim: string;
  explanation: string;
  evidence_links: Array<{ url: string; raw_key_text: string[]; authority: boolean }>;
  illusion: any;
  version: number;
}

export interface PanelTask {
  task_id: string;
  external_task_id?: string;
  status: string;
  progress: number;
  counts: { total: number; submitted: number; archived: number };
}

export interface LogLine {
  at: string;
  level: string;
  msg: string;
}

export interface PanelState {
  pane: Pane;
  phase: Phase;
  detail: string;
  connected: boolean;
  lastEventId: number;
  hello: any;
  task: PanelTask | null;
  items: PanelItem[];
  currentId: string | null;
  probe: Record<string, ProbeResult>;
  logs: LogLine[];
  queuePreviewOpen: boolean;
  reviewBusy: boolean;
  lastStats: any;
  targetTabId: number | null;
  targetTabUrl: string;
  targetWindowId: number | null;
  editing: string | null;
  evidenceGroups: Array<{ title: string; collapsed: boolean }>;
  /** The task this panel works on (B1); events and writes of other tasks are dropped. */
  panelTaskId: string | null;
  /** Events seen for other tasks, i.e. other panels on the same account. */
  foreignEvents: number;
}

export interface Prefs {
  mode: 'demo' | 'live';
  baseUrl: string;
  appKey: string;
  taskId: string;
  rigor: string;
  source: 'page' | 'xlsx';
  lastEventId: number;
  authority?: string;
  pendingFeedback?: unknown[];
}

const DEFAULT_PREFS: Prefs = {
  mode: 'demo',
  baseUrl: 'http://127.0.0.1:18080',
  appKey: 'ak_live_demo',
  // Empty on purpose: the task id is read from the page header (14 §1.1). A
  // hardcoded default would make two panels share one task and defeat the
  // per-task scoping in `scope.ts`.
  taskId: '',
  rigor: 'full',
  source: 'page',
  lastEventId: 0,
};

/** Persisted prefs: localStorage in a page (the extension shares one origin). */
function loadPrefs(): Prefs {
  try {
    const raw = typeof localStorage === 'undefined' ? null : localStorage.getItem('msfv.panel.prefs');
    const merged = raw ? { ...DEFAULT_PREFS, ...JSON.parse(raw) } : { ...DEFAULT_PREFS };
    // Per-panel state never comes from the shared store.
    delete merged.pendingFeedback;
    merged.lastEventId = 0;
    return merged;
  } catch {
    return { ...DEFAULT_PREFS };
  }
}

/**
 * Per-panel state store (03 §8).
 *
 * `sessionStorage` is one store per side panel document, so two panels holding
 * different tasks cannot advance each other's cursor or flush each other's
 * offline feedback queue — both of which `localStorage` used to cause.
 */
const panelStore = {
  get(key: string): string | null {
    try {
      return typeof sessionStorage === 'undefined' ? null : sessionStorage.getItem(key);
    } catch {
      return null;
    }
  },
  set(key: string, value: string): void {
    try {
      if (typeof sessionStorage !== 'undefined') sessionStorage.setItem(key, value);
    } catch {
      // a private window: the panel still works, it just replays on reload
    }
  },
};

/** The event cursor, keyed by task so switching tabs back resumes that task. */
const cursorStore = {
  key(taskId: string | null): string {
    return `msfv.panel.cursor.${taskId || 'none'}`;
  },
  get(taskId: string | null): number {
    const raw = panelStore.get(cursorStore.key(taskId));
    const n = raw ? Number(raw) : 0;
    return Number.isFinite(n) ? n : 0;
  },
  set(taskId: string | null, eventId: number): void {
    panelStore.set(cursorStore.key(taskId), String(eventId));
  },
};

const QUEUE_KEY = 'msfv.panel.pendingFeedback';

function loadQueue(): unknown[] {
  try {
    const raw = panelStore.get(QUEUE_KEY);
    const parsed = raw ? JSON.parse(raw) : [];
    return Array.isArray(parsed) ? parsed : [];
  } catch {
    return [];
  }
}

function saveQueue(queue: unknown[]): void {
  panelStore.set(QUEUE_KEY, JSON.stringify(queue));
}

function savePrefs(prefs: Prefs): void {
  try {
    if (typeof localStorage !== 'undefined') localStorage.setItem('msfv.panel.prefs', JSON.stringify(prefs));
  } catch {
    // quota or a private window: the panel works without persistence
  }
}

export interface PanelApi extends PanelState {
  app: AppClient;
  prefs: Prefs;
  setPrefs(next: Partial<Prefs>): void;
  /** Appends one payload to the per-panel offline feedback queue. */
  enqueueFeedback(payload: unknown): void;
  /** Empties the offline queue after it has been re-sent. */
  clearPendingFeedback(): void;
  setPane(pane: Pane): void;
  log(level: string, msg: string): void;
  connect(): void;
  reconnect(): void;
  simulateDrop(): void;
  send(frame: Record<string, unknown>): boolean;
  submitClaim(): Promise<void>;
  review(action: 'continue' | 'stop'): Promise<void>;
  patchItem(itemId: string, body: Record<string, unknown>): Promise<void>;
  sendFeedback(evidence: any, feedback: string, reason?: string, owner?: PanelItem | null): void;
  selectItem(itemId: string): void;
  toggleQueue(): void;
  setEditing(itemId: string | null): void;
  bindTargetTab(): Promise<void>;
  openEvidenceGroup(item: PanelItem): Promise<void>;
  closeEvidenceGroup(item: PanelItem): Promise<void>;
  refreshGroups(): Promise<void>;
  currentItem(): PanelItem | null;
  currentTaskId(): string | null;
  /** Reads the bound page and adopts its task id as this panel's scope. */
  adoptTaskId(taskId?: string | null, force?: boolean): void;
  setFrame(el: HTMLIFrameElement | null): void;
  bridge: PageBridge;
}

/** The panel's single hook; components read fields off it. */
export function usePanel(): PanelApi {
  const [prefs, setPrefsState] = useState<Prefs>(loadPrefs);
  const [state, setState] = useState<PanelState>(() => ({
    pane: 'workbench',
    phase: 'connecting',
    detail: '初始化…',
    connected: false,
    lastEventId: cursorStore.get(null),
    hello: null,
    task: null,
    items: [],
    currentId: null,
    probe: {},
    logs: [],
    queuePreviewOpen: false,
    reviewBusy: false,
    lastStats: null,
    targetTabId: null,
    targetTabUrl: '',
    targetWindowId: null,
    editing: null,
    evidenceGroups: [],
    panelTaskId: null,
    foreignEvents: 0,
  }));

  const app = useMemo(() => {
    const store = createStore();
    return createAppClient({ session: store, mode: prefs.mode, baseUrl: prefs.baseUrl });
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  const socketRef = useRef<SocketLike | null>(null);
  const frameRef = useRef<HTMLIFrameElement | null>(null);
  const seenEvents = useRef<Set<number>>(new Set());
  const prefsRef = useRef(prefs);
  prefsRef.current = prefs;
  const stateRef = useRef(state);
  stateRef.current = state;
  const sendFeedbackRef = useRef<((evidence: any, feedback: string, reason?: string, owner?: PanelItem | null) => void) | null>(null);
  const adoptTaskIdRef = useRef<(taskId?: string | null, force?: boolean) => void>(() => undefined);
  // The socket callbacks are created once; they read the latest handler here.
  const handleFrameRef = useRef<(frame: any) => void>(() => undefined);

  const patch = useCallback((next: Partial<PanelState>) => {
    setState((prev) => ({ ...prev, ...next }));
  }, []);

  const log = useCallback((level: string, msg: string) => {
    setState((prev) => {
      const logs = [...prev.logs, { at: new Date().toISOString(), level, msg }];
      return { ...prev, logs: logs.length > MAX_LOGS ? logs.slice(logs.length - MAX_LOGS) : logs };
    });
  }, []);

  const setPrefs = useCallback((next: Partial<Prefs>) => {
    setPrefsState((prev) => {
      const merged = { ...prev, ...next };
      savePrefs(merged);
      return merged;
    });
  }, []);

  // The offline feedback queue is per panel (sessionStorage), for the same
  // reason as the cursor: `localStorage` is shared by every panel window, so a
  // queue written by one panel would be flushed — and cleared — by another.
  const enqueueFeedback = useCallback((payload: unknown) => {
    const queued = [...loadQueue(), payload];
    saveQueue(queued);
    setPrefsState((prev) => ({ ...prev, pendingFeedback: queued }));
    return queued.length;
  }, []);

  const clearPendingFeedback = useCallback(() => {
    saveQueue([]);
    setPrefsState((prev) => ({ ...prev, pendingFeedback: [] }));
  }, []);

  const bridge = useMemo(
    () =>
      makePageBridge({
        mode: prefs.mode,
        frame: () => frameRef.current,
        tabId: () => stateRef.current.targetTabId,
      }),
    [prefs.mode],
  );

  // 03 §8: the panel works on one task. `pickCurrent` never falls back to
  // another task's item, which is what a plain `|| items[0]` did.
  const currentItem = useCallback((): PanelItem | null => {
    const s = stateRef.current;
    return pickCurrent({ taskId: s.panelTaskId, items: s.items, currentId: s.currentId });
  }, []);

  const currentTaskId = useCallback((): string | null => {
    const s = stateRef.current;
    if (s.panelTaskId) return s.panelTaskId;
    if (s.task?.external_task_id) return s.task.external_task_id;
    const it = currentItem();
    return it ? it.task_id : null;
  }, [currentItem]);

  const api = useCallback(
    (method: string, path: string, body?: unknown): Promise<any> =>
      app.client.request(method, path, body, { apiKey: prefsRef.current.appKey || undefined }),
    [app],
  );

  const upsertItem = useCallback((item: PanelItem | undefined) => {
    if (!item) return;
    setState((prev) => {
      const idx = prev.items.findIndex((x) => x.item_id === item.item_id);
      if (idx >= 0) {
        // item.updated carries a version; never let a stale frame overwrite.
        if (prev.items[idx].version > item.version) return prev;
        const items = [...prev.items];
        items[idx] = item;
        return { ...prev, items };
      }
      return { ...prev, items: [...prev.items, item], currentId: prev.currentId || item.item_id };
    });
  }, []);

  const send = useCallback((frame: Record<string, unknown>): boolean => {
    const socket = socketRef.current;
    if (!socket || socket.readyState !== 1) return false;
    socket.send(JSON.stringify(frame));
    return true;
  }, []);

  const reportProbe = useCallback(
    (item: PanelItem, ev: any, value: ProbeResult) => {
      // 06 §3.3 `probe.report`: layers 1 and 2 only; authority stays on the
      // evidence row and never travels up (B3). Silent when offline.
      if (!stateRef.current.connected || !item?.item_id) return;
      const hit = value.hit?.result;
      const pageState = value.state;
      if (!pageState && !hit) return;
      send({
        v: 1,
        type: 'probe.report',
        payload: {
          client_msg_id: clientMsgId(item.task_id, 'probe', Date.now(), ev.content_id),
          item_id: item.item_id,
          results: [{ content_id: ev.content_id, page_state: pageState || '', hit_result: hit || '' }],
        },
      });
    },
    [send],
  );

  const probeEvidence = useCallback(
    (item: PanelItem | undefined) => {
      if (!item || !item.illusion) return;
      // 03 §8: an item of another task is another panel's work; probing it would
      // paint this panel's evidence list with rows it cannot submit.
      if (!ownsItem({ taskId: stateRef.current.panelTaskId, items: stateRef.current.items }, item)) return;
      const sections = item.illusion.content || [];
      for (const section of sections) {
        for (const ev of section.verification_note?.content || []) {
          const raw = (ev.raw_key_text || []).filter((s: string) => String(s).trim() !== '');
          // 03 §4.5: "opening" until the probe answers, so a row is never green
          // before it has been checked.
          setState((prev) => ({ ...prev, probe: { ...prev.probe, [ev.content_id]: { state: 'opening', hit: null } } }));
          bridge
            .probe({ content_id: ev.content_id, link: ev.link, raw_key_text: raw })
            .then((value) => {
              // A late probe result must not repaint the panel after the scope
              // changed (task switch): its content_id belongs to the old item.
              if (stateRef.current.panelTaskId !== item.task_id) return;
              setState((prev) => ({ ...prev, probe: { ...prev.probe, [ev.content_id]: value } }));
              log('info', `探测 ${ev.link} → ${value.state} / ${value.hit?.result || 'n/a'}`);
              // 03 §4.5: body red → prefix red → auto-unrelated, but manual
              // feedback always wins.
              if (value.hit?.result === 'none' && ev.feedback === 'unreviewed') {
                sendFeedbackRef.current?.(ev, 'unrelated', 'page_error', item);
                log('warn', `自动置无关（page_error）：${ev.content_id}`);
              }
              reportProbe(item, ev, value);
            })
            .catch((e: Error) => {
              setState((prev) => ({
                ...prev,
                probe: { ...prev.probe, [ev.content_id]: { state: 'error', hit: null, detail: e.message } },
              }));
              log('err', `探测失败 ${ev.link}：${e.message}`);
            });
        }
      }
    },
    [bridge, log, reportProbe],
  );

  /**
   * Adopt a task id as this panel's scope (03 §8).
   *
   * `force` is false when the id comes from a server push: that can only
   * confirm a scope, never move the panel onto another task. Switching tasks
   * clears the local view — an item of the previous task must not stay
   * selectable, or the next write would land on the new page.
   */
  const adoptTaskId = useCallback((taskId?: string | null, force = true) => {
    const next = (taskId || '').trim();
    if (!next) return;
    const prev = stateRef.current.panelTaskId;
    if (prev === next) return;
    if (prev && !force) return;
    setState((s) => ({
      ...s,
      panelTaskId: next,
      items: [],
      currentId: null,
      probe: {},
      task: null,
      editing: null,
      lastStats: null,
    }));
    log('info', `本面板任务：${next}${prev ? `（原 ${prev}）` : ''}`);
  }, [log]);

  // The socket callback is installed once; it reaches the latest handler here.
  adoptTaskIdRef.current = adoptTaskId;

  const refreshStats = useCallback(() => {
    const task = currentTaskId();
    if (!task) return;
    // 03 §1 Q4: the daily submitted count can only come from the server.
    api('GET', `/tasks/${encodeURIComponent(task)}/stats`)
      .then((data) => patch({ lastStats: data }))
      .catch(() => undefined);
  }, [api, currentTaskId, patch]);

  handleFrameRef.current = (frame: any) => {
    if (frame.event_id) {
      if (seenEvents.current.has(frame.event_id)) return; // 06 §3.2 dedupe
      seenEvents.current.add(frame.event_id);
      const lastEventId = Math.max(stateRef.current.lastEventId, frame.event_id);
      patch({ lastEventId });
      cursorStore.set(stateRef.current.panelTaskId, lastEventId);
    }
    // 03 §8: every user connection shares one event stream (06 §3.2), so an
    // event must be claimed before it is applied. `hello_ack` and `pong` carry
    // no task and are always this connection's own; `error` without a task id
    // is claimed only through a known item id (see `scope.ts`).
    const appliesToThisConnection = frame.type === 'hello_ack' || frame.type === 'pong';
    if (!appliesToThisConnection) {
      const s = stateRef.current;
      const scope = { taskId: s.panelTaskId, items: s.items };
      const taskId = eventTaskId(frame);
      if (!isOwnEvent(scope, frame)) {
        const label = taskId || eventItemId(frame);
        if (taskId && taskId !== s.panelTaskId) {
          setState((prev) => ({ ...prev, foreignEvents: prev.foreignEvents + 1 }));
          log('debug', `忽略其他任务的 ${frame.type}（${label}）`);
        } else {
          log('debug', `丢弃来源不明的 ${frame.type}（${label || '无标识'}）`);
        }
        return;
      }
    }
    switch (frame.type) {
      case 'hello_ack':
        patch({
          connected: true,
          phase: 'online',
          hello: frame.payload,
          detail: `已连接 · ${frame.payload.user_id}`,
        });
        log('ok', `hello_ack：${frame.payload.authority} / ${frame.payload.rigors.join(',')}`);
        if (frame.payload.replay_truncated) {
          log('warn', 'replay_truncated=true：事件窗口已截断，改为全量对齐');
          api('GET', '/tasks')
            .then((data) => log('info', `全量对齐：任务 ${data.tasks.length} 个`))
            .catch((e: any) => log('err', `全量对齐失败：${e.code || e.message}`));
        }
        refreshStats();
        break;
      case 'item.created':
      case 'item.updated':
      case 'item.result':
        upsertItem(frame.payload.item);
        if (frame.type === 'item.result') log('ok', `收到 item.result：${frame.payload.item.fact_id}`);
        if (frame.payload.item?.illusion) {
          // 06 §3.3: a re-submitted claim resolves to item.updated, so probing
          // must not depend on which event arrived.
          patch({ currentId: frame.payload.item.item_id });
          probeEvidence(frame.payload.item);
        }
        break;
      case 'task.state':
        // `task_id` here is the internal id; `external_task_id` is the one the
        // panel scopes on (06 §3.3). Keep both: the stop button needs the id
        // the gateway accepts, and the UI shows the platform id.
        patch({ task: frame.payload });
        if (frame.payload?.external_task_id) adoptTaskIdRef.current(frame.payload.external_task_id, false);
        break;
      case 'task.done':
        log('ok', `任务完成：${JSON.stringify(frame.payload.summary)}`);
        patch({ detail: '任务已完成' });
        break;
      case 'error':
        log('err', `error ${frame.payload.code}：${frame.payload.message}`);
        break;
      case 'pong':
        patch({ detail: '已连接 · 心跳正常' });
        break;
      default:
        log('debug', `未处理事件 ${frame.type}`);
    }
  };

  const connect = useCallback(() => {
    const previous = socketRef.current as any;
    if (previous) {
      previous.onclose = null;
      try {
        previous.close(1000, 'reconnect');
      } catch {
        // already closed
      }
    }
    const cfg = app.configure({});
    patch({ phase: 'connecting', detail: cfg.live ? `正在连接 ${cfg.wsUrl}` : '正在连接…', connected: false });

    let socket: SocketLike;
    try {
      socket = app.openSocket({});
    } catch (e) {
      patch({ phase: 'offline', detail: `无法建立连接：${(e as Error).message}` });
      log('err', `无法建立连接：${(e as Error).message}`);
      return;
    }
    socketRef.current = socket;

    let backoff = 0;
    socket.onopen = () => {
      log('info', `WS 已连接${cfg.live ? `（${cfg.wsUrl}）` : ''}`);
      backoff = 0;
      // 03 §8 / Q4: the id cursor only makes sense for the task this panel
      // works on. Until the page has been read there is no task, so keep 0: the
      // panel then restores from `GET /tasks/{id}/items` once it adopts one.
      stateRef.current.lastEventId = cursorStore.get(stateRef.current.panelTaskId);
      socket.send(
        JSON.stringify({
          v: 1,
          type: 'hello',
          payload: {
            app_key: prefsRef.current.appKey || '',
            client_version: '0.1.0-alpha',
            last_event_id: stateRef.current.lastEventId,
          },
        }),
      );
    };
    socket.onmessage = (ev) => {
      try {
        handleFrameRef.current(JSON.parse(ev.data));
      } catch {
        // a frame that is not JSON is not ours
      }
    };
    socket.onerror = () => log('warn', 'WS 错误');
    socket.onclose = (ev) => {
      patch({
        connected: false,
        phase: 'offline',
        detail: ev?.code === 1006 ? '连接中断（只读）' : '已断开（只读）',
      });
      log('warn', `WS 断开：${ev ? `${ev.code} ${ev.reason || ''}` : ''}`);
      if ((socket as any).__disposed) return;
      const delay = BACKOFF_MS[Math.min(backoff, BACKOFF_MS.length - 1)];
      backoff += 1;
      log('info', `将在 ${delay / 1000} 秒后重连（退避 1/2/4/8/16/30）`);
      setTimeout(() => {
        if (stateRef.current.phase === 'offline' && socketRef.current === socket) connect();
      }, Math.min(delay, 6000)); // demo: capped so the UI stays usable
    };
  }, [app, log, patch]);

  const sendFeedback = useCallback(
    (evidence: any, feedback: string, reason?: string, owner?: PanelItem | null) => {
      // 03 §4.5: manual feedback wins. The row must belong to the item the user
      // is looking at, so the owner is passed in rather than re-derived from
      // `currentItem()` — by the time an async probe resolves, the panel may
      // already be showing another item.
      const it = owner ?? currentItem();
      if (!it || !ownsItem({ taskId: stateRef.current.panelTaskId, items: stateRef.current.items }, it)) return;
      evidence.feedback = feedback;
      const payload = { item_id: it.item_id, content_id: evidence.content_id, feedback, reason: reason || 'manual' };
      if (!stateRef.current.connected) {
        // 03 §3.3: feedback queues locally while offline.
        const queued = enqueueFeedback(payload);
        log('warn', `断线：反馈已本地暂存（${queued} 条待补传）`);
        return;
      }
      api('POST', '/feedback', { items: [payload] })
        .then(() => log('ok', `反馈已提交：${evidence.content_id} → ${feedback}`))
        .catch((e: any) => log('err', `反馈失败：${e.message}`));
    },
    [api, currentItem, enqueueFeedback, log],
  );
  sendFeedbackRef.current = sendFeedback;

  const submitClaim = useCallback(async () => {
    if (!stateRef.current.connected) {
      log('err', '断线时禁止提交（03 §3.3）');
      return;
    }
    // 03 §7.2 step 1: read the bound tab first, submit what the page shows, then
    // let the answer flow back.
    const page = (await bridge.read().catch(() => ({}))) as Record<string, string | undefined>;
    // The task id is what scopes this panel (03 §8). It comes from the page
    // header (14 §1.1); the config field is only a manual fallback, and an
    // empty value is a hard stop rather than a made-up id that would make this
    // panel's events indistinguishable from another panel's.
    const taskId = page.task_id || prefsRef.current.taskId || '';
    if (!taskId) {
      log('err', '未读到 task_id：检查是否绑定作业平台页面，或在配置区填写');
      patch({ detail: '未读到 task_id，禁止提交' });
      return;
    }
    adoptTaskId(taskId);
    const previousTask = stateRef.current.panelTaskId;
    const factId = page.fact_id || `N${String(Date.now()).slice(-4)}`;
    let claim = page.claim || '';
    if (!claim) {
      log('warn', `页面未读到陈述（${app.client.live ? '检查是否绑定到作业平台页面' : '样例页 iframe 不可读'}），使用占位陈述`);
    }
    if (!claim && !app.client.live) claim = '公司于 1999 年成立于深圳，总部位于南山区';
    if (!claim) {
      log('err', '页面上没有读到待改写事实点');
      return;
    }
    send({
      v: 1,
      type: 'claim.submit',
      payload: {
        // 03 §8: the idem key is scoped per task so two panels submitting in the
        // same millisecond cannot replay each other's batch.
        client_msg_id: clientMsgId(taskId || previousTask || 'panel', 'claim', Date.now(), Math.random().toString(36).slice(2, 8)),
        source: prefsRef.current.source,
        page: {
          url: stateRef.current.targetTabUrl || location.href,
          title: stateRef.current.targetTabUrl ? 'workbench' : 'side panel demo',
        },
        claims: [{ task_id: taskId, fact_id: factId, text: claim, rigor: prefsRef.current.rigor }],
      },
    });
    log('info', `claim.submit ${taskId}/${factId}（${prefsRef.current.rigor}）`);
    patch({ detail: `已提交 ${factId}，等待核查结果` });
  }, [app, bridge, log, patch, send, adoptTaskId]);

  const review = useCallback(
    async (action: 'continue' | 'stop') => {
      const it = currentItem();
      if (!stateRef.current.connected) return log('err', '断线时禁止提交');
      if (!it) return log('err', '没有待确认条目');
      // 03 §8: this panel writes into the tab it bound, so it may only submit an
      // item of its own task. Without this check a second panel sharing the
      // account could write the other task's result into this page.
      if (!ownsItem({ taskId: stateRef.current.panelTaskId, items: stateRef.current.items }, it)) {
        return log('err', `条目 ${it.item_id} 不属于本面板任务 ${stateRef.current.panelTaskId || '（未读取）'}，拒绝回填`);
      }
      if (stateRef.current.reviewBusy) return;
      patch({ reviewBusy: true });

      const wantPageWrite = prefsRef.current.source === 'page';
      try {
        const write = wantPageWrite
          ? await bridge.write({
              adoption_status: it.adoption_status,
              rewritten_claim: it.rewritten_claim,
              explanation: it.explanation,
              links: (it.evidence_links || []).map((l) => l.url),
            })
          : { ok: true, failed: [] as string[], attempts: 1 };
        if (!write.ok) {
          patch({ reviewBusy: false });
          const failed = write.failed || ['unknown'];
          log('err', `回填失败字段：${failed.join('、')}（尝试 ${write.attempts || 0} 次）`);
          return;
        }
        log('ok', `回填校验通过（${write.attempts || 1} 次尝试）`);
        const submitRes = wantPageWrite ? await bridge.submit(action) : { ok: true, reason: null };
        if (!submitRes.ok) {
          // 14 §4: the click did not take effect; keep the evidence on screen.
          patch({ reviewBusy: false, detail: `平台未确认提交（${submitRes.reason || '无变化'}）` });
          log('warn', `点击后 3 秒内未见平台变化：${submitRes.reason || 'no_change'}，保留本轮证据`);
          return;
        }
        // 03 §8: the scope may have moved while the page write was in flight. If
        // it did, the click landed on a page this item no longer belongs to;
        // report the platform-side outcome but do not mark the item reviewed.
        if (stateRef.current.panelTaskId !== it.task_id) {
          patch({ reviewBusy: false });
          log('warn', `回填期间任务已切换（${it.task_id} → ${stateRef.current.panelTaskId}），本轮不上报 item.review`);
          return;
        }
        // external_action reports the platform-side outcome; a failed write
        // never reaches this call (14 §4/§5).
        send({
          v: 1,
          type: 'item.review',
          payload: { item_id: it.item_id, action: 'confirm', external_action: action === 'stop' ? 'stop' : 'continue' },
        });
        log('ok', `item.review ${it.item_id} → ${action}`);
        setTimeout(() => {
          patch({ reviewBusy: false, detail: action === 'stop' ? '已提交并停止' : '已提交，等待下一题' });
        }, 200);
      } catch (e) {
        patch({ reviewBusy: false });
        log('err', `提交失败：${(e as Error).message}`);
      }
    },
    [bridge, currentItem, log, patch, send],
  );

  const patchItem = useCallback(
    async (itemId: string, body: Record<string, unknown>) => {
      const updated = await api('PATCH', `/items/${encodeURIComponent(itemId)}`, body);
      upsertItem(updated);
      patch({ editing: null });
      log('ok', `人工编辑已保存 ${updated.item_id} v${updated.version}`);
    },
    [api, log, patch, upsertItem],
  );

  const readTaskIdFromPage = useCallback(async (): Promise<string | null> => {
    if (!stateRef.current.targetTabId) return null;
    try {
      const page = (await bridge.read()) as { task_id?: string };
      return page.task_id || null;
    } catch {
      return null;
    }
  }, [bridge]);

  const bindTargetTab = useCallback(async () => {
    const chrome = (globalThis as { chrome?: any }).chrome;
    if (!chrome?.runtime?.sendMessage) return;
    await new Promise<void>((resolve) => {
      chrome.runtime.sendMessage({ __broker: true, kind: 'query-tab' }, (reply: any) => {
        if (chrome.runtime.lastError || !reply?.ok || !reply.tab) {
          log('err', `绑定失败：${chrome.runtime.lastError?.message || '无活动标签页'}`);
          return resolve();
        }
        patch({ targetTabId: reply.tab.id, targetTabUrl: reply.tab.url || '', targetWindowId: reply.tab.windowId ?? null });
        log('info', `绑定目标页 ${reply.tab.title || reply.tab.url}（tab ${reply.tab.id}）`);
        resolve();
      });
    });
    // 03 §8: the bound tab decides which task this panel owns. Adopting it right
    // away (before the first submit) is what keeps two panels apart.
    const taskId = await readTaskIdFromPage();
    if (taskId) adoptTaskId(taskId);
    else log('warn', '页面上未读到 task_id：开始抢题时会再次读取');
  }, [adoptTaskId, log, patch, readTaskIdFromPage]);

  const brokerPage = useCallback(
    (kind: string, payload: Record<string, unknown>): Promise<any> =>
      new Promise((resolve, reject) => {
        const chrome = (globalThis as { chrome?: any }).chrome;
        if (!chrome?.runtime?.sendMessage) return reject(new Error('扩展运行时不可用'));
        chrome.runtime.sendMessage({ __broker: true, kind, ...payload }, (reply: any) => {
          const err = chrome.runtime.lastError;
          if (err) return reject(new Error(err.message || String(err)));
          if (!reply) return reject(new Error('background 无响应'));
          if (reply.ok === false) return reject(new Error(reply.error || '失败'));
          resolve(reply);
        });
      }),
    [],
  );

  const refreshGroups = useCallback(async () => {
    const s = stateRef.current;
    if (!s.targetTabId) {
      patch({ evidenceGroups: [] });
      return;
    }
    try {
      const res = await brokerPage('list-evidence-groups', { windowId: s.targetWindowId });
      patch({ evidenceGroups: res.groups || [] });
    } catch {
      // no groups is a valid state
    }
  }, [brokerPage, patch]);

  const openEvidenceGroup = useCallback(
    async (item: PanelItem) => {
      if (!stateRef.current.targetTabId) {
        log('warn', '未绑定目标标签页：先点「绑定当前标签页」');
        return;
      }
      // 03 §8: group names are `第{fact_id}号`, and two tasks can carry the same
      // fact_id. Opening another task's group would rearrange this window.
      if (!ownsItem({ taskId: stateRef.current.panelTaskId, items: stateRef.current.items }, item)) {
        log('warn', `条目 ${item.item_id} 不属于本面板任务，未打开证据组`);
        return;
      }
      // 03 §6: only related / unreviewed links are opened.
      const urls = (item.illusion?.content || [])
        .flatMap((sec: any) => sec.verification_note?.content || [])
        .filter((ev: any) => ev.feedback !== 'unrelated')
        .map((ev: any) => ev.link);
      if (!urls.length) return log('info', '这条没有需要打开的证据');
      try {
        const res = await brokerPage('sync-evidence-group', {
          windowId: stateRef.current.targetWindowId,
          factId: item.fact_id,
          urls,
          expand: true,
        });
        log('ok', `证据组「${res.title || `第${item.fact_id}号`}」：${urls.length} 条链接`);
        await refreshGroups();
      } catch (e) {
        log('err', `打开证据组失败：${(e as Error).message}`);
      }
    },
    [brokerPage, log, refreshGroups],
  );

  const closeEvidenceGroup = useCallback(
    async (item: PanelItem) => {
      if (!item || !stateRef.current.targetTabId) return;
      try {
        const res = await brokerPage('close-evidence-group', {
          windowId: stateRef.current.targetWindowId,
          factId: item.fact_id,
        });
        log('info', `关闭证据组：${res.closed} 个 tab`);
        await refreshGroups();
      } catch (e) {
        log('err', `关闭证据组失败：${(e as Error).message}`);
      }
    },
    [brokerPage, log, refreshGroups],
  );

  // ---- Lifecycle --------------------------------------------------------

  useEffect(() => {
    connect();
    return () => {
      const socket = socketRef.current as any;
      if (socket) {
        socket.__disposed = true;
        socket.onclose = null;
        socket.close(1000, 'dispose');
      }
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  // 03 §3.1: heartbeat, 30s ping, two missed pongs means offline.
  useEffect(() => {
    let missed = 0;
    const timer = setInterval(() => {
      if (stateRef.current.phase !== 'online' || !socketRef.current) return;
      if (missed >= 2) {
        log('err', '连续两次无 pong，判定断线');
        const socket = socketRef.current as any;
        if (typeof socket.simulateDrop === 'function') socket.simulateDrop();
        else socket.close();
        missed = 0;
        return;
      }
      missed += 1;
      send({ v: 1, type: 'ping', payload: { ts: Date.now() } });
    }, 30000);
    return () => clearInterval(timer);
  }, [log, send]);

  // Flush queued feedback once reconnected (03 §3.3). The queue is this panel's
  // own (sessionStorage), so flushing it cannot drop another panel's rows.
  useEffect(() => {
    const timer = setInterval(() => {
      const queued = loadQueue();
      if (stateRef.current.phase !== 'online' || !queued.length) return;
      clearPendingFeedback();
      for (const fb of queued) {
        api('POST', '/feedback', { items: [fb] })
          .then(() => log('ok', `补传反馈 ${(fb as any).content_id}`))
          .catch((e: any) => log('err', `补传反馈失败：${e.code || e.message}`));
      }
    }, 5000);
    return () => clearInterval(timer);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  return {
    ...state,
    app,
    prefs,
    setPrefs,
    enqueueFeedback,
    clearPendingFeedback,
    setPane: (pane) => patch({ pane }),
    log,
    connect,
    reconnect: () => {
      seenEvents.current.clear();
      connect();
    },
    simulateDrop: () => {
      const socket = socketRef.current as any;
      if (typeof socket?.simulateDrop === 'function') socket.simulateDrop();
      else socketRef.current?.close();
    },
    send,
    submitClaim,
    review,
    patchItem,
    sendFeedback,
    selectItem: (itemId) => patch({ currentId: itemId }),
    toggleQueue: () => setState((prev) => ({ ...prev, queuePreviewOpen: !prev.queuePreviewOpen })),
    setEditing: (itemId) => patch({ editing: itemId }),
    bindTargetTab,
    openEvidenceGroup,
    closeEvidenceGroup,
    refreshGroups,
    currentItem,
    currentTaskId,
    adoptTaskId,
    setFrame: (el) => {
      frameRef.current = el;
    },
    bridge,
  };
}

export type { ProbeResult };
