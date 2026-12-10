// copilot：证据页探测与判定（03 §7.2–§7.9）。
import { classifyPage, isDownloadContentType, judgeEvidence, judgeHits } from './judge.js';

/** 同一 URL 5 分钟内只探测一次。 */
export function createProbeCache(options = {}) {
  const ttlMs = options.ttlMs ?? 5 * 60_000;
  const now = options.now ?? (() => Date.now());
  const store = new Map();
  return {
    get(url) {
      const hit = store.get(url);
      if (!hit) return null;
      if (now() - hit.at > ttlMs) {
        store.delete(url);
        return null;
      }
      return hit.value;
    },
    set(url, value) {
      store.set(url, { at: now(), value });
    },
    clear() {
      store.clear();
    },
  };
}

const LOGIN_MARKERS = ['type="password"', 'name="password"', 'id="password"', '登录', 'sign in'];

/**
 * 探测单个 URL。默认走 fetch 代理；需要真实渲染时由 background 的隐藏 tab 实现替换 fetchImpl。
 */
export async function probeUrl(url, options = {}) {
  const { fetchImpl = globalThis.fetch, timeoutMs = 8000 } = options;
  const controller = typeof AbortController !== 'undefined' ? new AbortController() : null;
  const timer = controller ? setTimeout(() => controller.abort(), timeoutMs) : null;
  try {
    const res = await fetchImpl(url, {
      redirect: 'follow',
      signal: controller?.signal,
      headers: { accept: 'text/html,application/xhtml+xml,application/pdf,*/*;q=0.8' },
    });
    const contentType = res.headers?.get?.('content-type') ?? '';
    const isHtml = String(contentType).toLowerCase().includes('text/html');
    const bodyText = isHtml && typeof res.text === 'function' ? (await res.text()).slice(0, 4000) : '';
    return { status: res.status, finalUrl: res.url || url, contentType, bodyText };
  } catch {
    return { status: 0, finalUrl: url, contentType: '', bodyText: '' };
  } finally {
    if (timer) clearTimeout(timer);
  }
}

function titleOf(html) {
  const m = /<title[^>]*>([\s\S]*?)<\/title>/i.exec(html ?? '');
  return m ? m[1].replace(/\s+/g, ' ').trim() : '';
}

function textOf(html) {
  return String(html ?? '')
    .replace(/<script[\s\S]*?<\/script>/gi, ' ')
    .replace(/<style[\s\S]*?<\/style>/gi, ' ')
    .replace(/<[^>]+>/g, ' ')
    .replace(/\s+/g, ' ')
    .trim();
}

/**
 * 合并探测结果与 raw_key_text，产出页面状态、命中结果与是否自动置无关。
 * 下载类 / 登录页 / 无 key / 读不到正文，都不自动置无关（03 §7.6）。
 */
export function judgeProbe({ probe, rawKeyTexts, wasDownload = false }) {
  const html = probe?.bodyText ?? '';
  const title = titleOf(html);
  const text = textOf(html);
  const snippet = text.slice(0, 2000);
  const hit = judgeHits(rawKeyTexts, text);
  const hasLoginForm = LOGIN_MARKERS.some((m) => html.toLowerCase().includes(m.toLowerCase()));
  const pageState = classifyPage({
    status: probe?.status,
    finalUrl: probe?.finalUrl,
    title,
    snippet,
    contentType: probe?.contentType,
    wasDownload,
    hasLoginForm,
    hasKeyHit: hit.hits.some(Boolean),
  });
  const verdict = judgeEvidence({ pageState, hitResult: hit.result, authority: false, isDownload: isDownloadContentType(probe?.contentType) });
  return { pageState, hit, title, snippet, ...verdict };
}
