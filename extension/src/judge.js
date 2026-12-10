// copilot 判定：页面可达性、raw_key_text 命中与染色（03 §7.3–§7.7）。
export const ERROR_KEYWORDS = ['502', 'Bad Gateway', '服务器错误', '找不到页面', '页面不存在', '访问出错'];
export const MS_DOC_HOSTS = [
  'docs.microsoft.com',
  'learn.microsoft.com',
  'sharepoint.com',
  'onedrive.live.com',
  'login.microsoftonline.com',
];

const ZERO_WIDTH = /[​-‍﻿]/g;

/** 归一化只用于比对：折叠空白、全角转半角、去零宽、统一小写。 */
export function normalizeForMatch(text) {
  let s = String(text ?? '')
    .replace(ZERO_WIDTH, '')
    .replace(/[！-～]/g, (ch) => String.fromCharCode(ch.charCodeAt(0) - 0xfee0))
    .replace(/　/g, ' ')
    .replace(/\s+/g, ' ')
    .trim();
  return s.toLowerCase();
}

export function validKeyTexts(rawKeyTexts) {
  return (rawKeyTexts ?? []).map((t) => String(t ?? '').trim()).filter((t) => t.length > 0);
}

/**
 * raw_key_text 必须子串匹配（不分词、不做语义匹配）。
 * 返回 { hits, result, hitRate }；无有效 key 时 result = n/a 且不计算命中率。
 */
export function judgeHits(rawKeyTexts, pageText) {
  const keys = validKeyTexts(rawKeyTexts);
  if (keys.length === 0) return { hits: [], result: 'n/a', hitRate: null };
  const exact = String(pageText ?? '');
  const normalized = normalizeForMatch(pageText);
  const hits = keys.map((key) => {
    if (exact.includes(key)) return true;
    return normalized.includes(normalizeForMatch(key));
  });
  const hitCount = hits.filter(Boolean).length;
  const result = hitCount === keys.length ? 'all' : hitCount === 0 ? 'none' : 'partial';
  return { hits, result, hitRate: hitCount / keys.length };
}

export function hostOf(url) {
  try {
    return new URL(url).hostname.toLowerCase();
  } catch {
    return '';
  }
}

export function isMicrosoftDocHost(url) {
  const host = hostOf(url);
  return MS_DOC_HOSTS.some((h) => host === h || host.endsWith('.' + h));
}

export function isDownloadContentType(contentType) {
  if (!contentType) return false;
  const ct = String(contentType).toLowerCase();
  if (ct.includes('text/html') || ct.includes('application/xhtml')) return false;
  return (
    ct.startsWith('application/') ||
    ct.startsWith('image/') ||
    ct.startsWith('audio/') ||
    ct.startsWith('video/') ||
    ct.includes('octet-stream')
  );
}

/**
 * 第一层：页面可达性。
 * 传入 { status, finalUrl, title, snippet, contentType, wasDownload, hasLoginForm, hasKeyHit }。
 */
export function classifyPage(input) {
  const { status, finalUrl = '', title = '', snippet = '', contentType = '', wasDownload = false, hasLoginForm = false, hasKeyHit = false } = input ?? {};
  if (wasDownload || isDownloadContentType(contentType)) return 'download';
  if (isMicrosoftDocHost(finalUrl)) return 'download';
  if (typeof status === 'number' && status >= 500) return 'error';
  const haystack = `${title}\n${snippet}`;
  if (ERROR_KEYWORDS.some((k) => haystack.toLowerCase().includes(k.toLowerCase()))) return 'error_custom';
  if (hasLoginForm) return 'login_required';
  const reachable = typeof status === 'number' && status >= 200 && status < 400;
  if (reachable) {
    try {
      const u = new URL(finalUrl);
      if (u.pathname === '/' && !hasKeyHit) return 'redirect_home';
    } catch {
      /* URL 不合法时不做根路径判断 */
    }
    return 'ok';
  }
  return 'n/a';
}

/**
 * 染色与联动：颜色不是唯一载体，调用方还要配文字/图标。
 * 返回 { prefix, body, autoUnrelated, reason }。
 */
export function judgeEvidence({ pageState = 'unchecked', hitResult = 'n/a', authority = false, isDownload = false } = {}) {
  const body = hitResult === 'all' ? 'green' : hitResult === 'partial' ? 'yellow' : hitResult === 'none' ? 'red' : 'gray';
  let prefix = 'gray';
  if (pageState === 'ok') prefix = authority ? 'green' : 'yellow';
  else if (pageState === 'error' || pageState === 'error_custom' || pageState === 'redirect_home') prefix = 'red';
  else if (pageState === 'download') prefix = isDownload ? 'gray' : 'gray';

  const protectedStates = new Set(['download', 'login_required', 'n/a', 'unchecked', 'opening']);
  const autoUnrelated = !protectedStates.has(pageState) && (body === 'red' || prefix === 'red');
  const reason = prefix === 'red' ? 'page_error' : body === 'red' ? 'text_missing' : null;
  return { prefix, body, autoUnrelated, reason };
}

/** 人工反馈优先级最高：copilot 不得覆盖 human（03 §7.8）。 */
export function canOverwrite(existingSource, incomingSource) {
  if (existingSource === 'human' && incomingSource !== 'human') return false;
  return true;
}

/** 事件序号去重与缺口检测（03 §5.5）。 */
export function nextEvent(lastEventId, eventId) {
  const last = Number(lastEventId) || 0;
  const next = Number(eventId) || 0;
  if (next <= last) return { apply: false, gap: false, lastEventId: last };
  return { apply: true, gap: last > 0 && next !== last + 1, lastEventId: next };
}
