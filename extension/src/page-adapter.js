// page-process 的 DOM 读写实现（03 §3）。全部函数显式接收 document，便于在 jsdom 里测试。
import {
  ADOPTION_TO_CHINESE,
  CHINESE_TO_ADOPTION,
  DEFAULT_SELECTORS,
  normalizeTitle,
  titleMatches,
} from './page-selectors.js';
import { BATCH_PATTERN, extractTaskIdFromUrl, normalizeTitle as normalizeText } from './task-id.js';

export function readCards(doc, selectors = DEFAULT_SELECTORS) {
  return [...doc.querySelectorAll(selectors.cards.root)].map((card) => {
    const titleEl = card.querySelector(selectors.cards.titleText) ?? card.querySelector(selectors.cards.title);
    const bodyEl = card.querySelector(selectors.cards.body);
    return {
      title: normalizeTitle(titleEl?.textContent ?? ''),
      body: (bodyEl?.textContent ?? '').trim(),
    };
  });
}

export function readCardByTitle(doc, title, selectors = DEFAULT_SELECTORS) {
  return readCards(doc, selectors).find((c) => titleMatches(c.title, title)) ?? null;
}

/**
 * batch_id：主路径 → 兜底容器（上限 200）→ 样例页属性 → URL。
 * 命中多个不同值时返回 null，不猜（03 §4.2）。
 */
export function readBatchId(doc, url = '', selectors = DEFAULT_SELECTORS) {
  const candidates = [];
  const collect = (text, source) => {
    const matches = [...String(text ?? '').matchAll(new RegExp(BATCH_PATTERN.source, 'g'))].map((m) => `batch${m[1]}`);
    for (const id of matches) candidates.push({ id, source });
  };

  collect(doc.querySelector(selectors.header.title)?.textContent, 'header');
  if (candidates.length === 0) {
    const nodes = selectors.header.fallbacks
      .flatMap((sel) => [...doc.querySelectorAll(sel)])
      .slice(0, selectors.header.fallbackLimit);
    for (const node of nodes) collect(node.textContent, 'fallback');
  }
  const sample = doc.querySelector('[data-msfv-task-id]');
  if (sample) collect(sample.getAttribute('data-msfv-task-id'), 'sample');

  const unique = [...new Set(candidates.map((c) => c.id))];
  if (unique.length === 1) return { batchId: unique[0], candidates, source: candidates[0].source };
  if (unique.length === 0) {
    const fromUrl = extractTaskIdFromUrl(url);
    if (fromUrl) return { batchId: fromUrl, candidates: [], source: 'url' };
  }
  return { batchId: null, candidates, source: null };
}

export function readFactId(doc, selectors = DEFAULT_SELECTORS) {
  return readCardByTitle(doc, selectors.cards.factIdTitle, selectors)?.body || null;
}

export function readText(doc, selectors = DEFAULT_SELECTORS) {
  return readCardByTitle(doc, selectors.cards.taskTitle, selectors)?.body || null;
}

export function readQuery(doc, selectors = DEFAULT_SELECTORS) {
  return readCardByTitle(doc, selectors.cards.queryTitle, selectors)?.body || null;
}

export function isReady(doc, selectors = DEFAULT_SELECTORS) {
  return Boolean(readFactId(doc, selectors) && readText(doc, selectors) && doc.querySelector(selectors.fields.adoptionStatus));
}

/** URL 归一后去重（同一地址只写一行）。 */
export function normalizeUrl(raw) {
  const text = String(raw ?? '').trim();
  if (!text) return '';
  try {
    const u = new URL(text);
    u.hash = '';
    const path = u.pathname.replace(/\/+$/, '') || '/';
    return `${u.protocol}//${u.host.toLowerCase()}${path}${u.search}`;
  } catch {
    return text.replace(/#.*$/, '');
  }
}

export function dedupeLinks(links) {
  const seen = new Set();
  const out = [];
  for (const link of links ?? []) {
    const normalized = normalizeUrl(link);
    if (!normalized || seen.has(normalized)) continue;
    seen.add(normalized);
    out.push(String(link).trim());
  }
  return out;
}

function nativeSetter(el) {
  const proto =
    el.tagName === 'TEXTAREA'
      ? globalThis.HTMLTextAreaElement?.prototype
      : el.tagName === 'INPUT'
        ? globalThis.HTMLInputElement?.prototype
        : null;
  return proto ? Object.getOwnPropertyDescriptor(proto, 'value')?.set : undefined;
}

/** React 受控组件写入：走原型 setter，再派发 input / change（03 §3.5）。 */
export function setNativeValue(el, value) {
  const setter = nativeSetter(el);
  if (setter) setter.call(el, value);
  else el.value = value;
  const EventCtor = el.ownerDocument?.defaultView?.Event ?? globalThis.Event;
  el.dispatchEvent(new EventCtor('input', { bubbles: true }));
  el.dispatchEvent(new EventCtor('change', { bubbles: true }));
}

function clickAdoption(doc, chinese, selectors) {
  const inputs = [...doc.querySelectorAll(selectors.fields.adoptionStatus)];
  const target = inputs.find((input) => normalizeTitle(input.value) === chinese);
  if (!target) return false;
  const label = target.closest('label');
  target.checked = true;
  if (label && typeof label.click === 'function') label.click();
  else target.click();
  const EventCtor = doc.defaultView?.Event ?? globalThis.Event;
  target.dispatchEvent(new EventCtor('change', { bubbles: true }));
  return true;
}

/**
 * 回填：采纳情况 → 改写（仅 rewrite）→ 说明 → 证据（去重后每行一条）。
 * 返回 { ok, failed }，failed 为字段名数组，与 sidepanel 的提示一致。
 */
export function writeResult(doc, result, selectors = DEFAULT_SELECTORS) {
  const failed = [];
  const adoption = ADOPTION_TO_CHINESE[result.adoptionStatus] ?? result.adoptionStatus;
  if (!adoption || !clickAdoption(doc, adoption, selectors)) failed.push('adoption_status');

  if (result.adoptionStatus === 'rewrite') {
    const el = doc.querySelector(selectors.fields.rewrittenText);
    if (!el) failed.push('rewritten_fact');
    else setNativeValue(el, String(result.rewrittenText ?? ''));
  }

  const explanationEl = doc.querySelector(selectors.fields.explanation);
  if (!explanationEl) failed.push('verification_explanation');
  else setNativeValue(explanationEl, String(result.explanation ?? ''));

  const evidenceEl = doc.querySelector(selectors.fields.evidenceLinks);
  if (!evidenceEl) failed.push('evidence_link');
  else setNativeValue(evidenceEl, dedupeLinks(result.evidenceLinks).join('\n'));

  return { ok: failed.length === 0, failed };
}

export function readResult(doc, selectors = DEFAULT_SELECTORS) {
  const checked = [...doc.querySelectorAll(selectors.fields.adoptionStatus)].find((i) => i.checked);
  return {
    adoptionStatus: checked ? CHINESE_TO_ADOPTION[normalizeTitle(checked.value)] ?? normalizeTitle(checked.value) : null,
    explanation: doc.querySelector(selectors.fields.explanation)?.value ?? '',
    evidenceText: doc.querySelector(selectors.fields.evidenceLinks)?.value ?? '',
  };
}

function normalizeLineText(text) {
  return String(text ?? '')
    .replace(/\r\n/g, '\n')
    .split('\n')
    .map((line) => line.replace(/\s+$/, ''))
    .join('\n')
    .trim();
}

/** 逐字段比对；返回不一致的字段名（03 §3.5）。 */
export function verifyResult(doc, expected, selectors = DEFAULT_SELECTORS) {
  const actual = readResult(doc, selectors);
  const failed = [];
  if ((actual.adoptionStatus ?? '') !== (expected.adoptionStatus ?? '')) failed.push('adoption_status');
  if (normalizeLineText(actual.explanation) !== normalizeLineText(expected.explanation)) failed.push('verification_explanation');
  const expectedLinks = dedupeLinks(expected.evidenceLinks).map(normalizeUrl).join('\n');
  const actualLinks = dedupeLinks(actual.evidenceText.split('\n')).map(normalizeUrl).join('\n');
  if (expectedLinks !== actualLinks) failed.push('evidence_link');
  return failed;
}

/** 按文本全等找提交按钮，候选顺序按 03 §4.4。 */
export function findSubmitButton(doc, action, selectors = DEFAULT_SELECTORS) {
  const label = action === 'stop' ? selectors.buttons.submitStop : selectors.buttons.submitContinue;
  const candidates = [
    ...doc.querySelectorAll('button.submit-btn.primary-submit'),
    ...doc.querySelectorAll('button.submit-btn'),
    ...doc.querySelectorAll('button'),
  ];
  return candidates.find((b) => normalizeText(b.textContent) === label) ?? null;
}

export function isSubmitBusy(button) {
  if (!button) return false;
  const cls = String(button.className ?? '');
  return Boolean(button.disabled) || cls.includes('loading') || Boolean(button.querySelector('.anticon-loading, .ant-spin, .ant-btn-loading-icon'));
}

const FEEDBACK_SELECTOR = '.ant-message, .ant-notification, .ant-alert, .ant-modal-confirm, [class*="toast"], [role="alert"]';

/**
 * 点击后 3 秒内轮询（默认 100ms），任一判据成立即视为已接收（03 §3.6）。
 * 依赖可注入，便于单测。
 */
export async function waitForAccepted(options) {
  const {
    doc,
    button,
    beforeText = '',
    timeoutMs = 3000,
    intervalMs = 100,
    now = () => Date.now(),
    sleep = (ms) => new Promise((r) => setTimeout(r, ms)),
    selectors = DEFAULT_SELECTORS,
  } = options;
  const start = now();
  const beforeFeedback = doc.querySelectorAll(FEEDBACK_SELECTOR).length;
  const beforeTexts = {
    explanation: doc.querySelector(selectors.fields.explanation)?.value ?? '',
    evidence: doc.querySelector(selectors.fields.evidenceLinks)?.value ?? '',
  };
  while (now() - start <= timeoutMs) {
    if (!doc.contains(button)) return true;
    if (isSubmitBusy(button)) return true;
    if (normalizeText(button.textContent) !== beforeText) return true;
    if (doc.querySelectorAll(FEEDBACK_SELECTOR).length > beforeFeedback) return true;
    const explanation = doc.querySelector(selectors.fields.explanation)?.value ?? '';
    const evidence = doc.querySelector(selectors.fields.evidenceLinks)?.value ?? '';
    if (beforeTexts.explanation && beforeTexts.evidence && !explanation && !evidence) return true;
    await sleep(intervalMs);
  }
  return false;
}

/** 监听事实点文本变化（MutationObserver + 定时兜底），返回取消函数。 */
export function watchTaskChange(doc, onChange, options = {}) {
  const { intervalMs = 2000, selectors = DEFAULT_SELECTORS, setIntervalImpl = setInterval, clearIntervalImpl = clearInterval } = options;
  let last = readText(doc, selectors);
  const check = () => {
    const next = readText(doc, selectors);
    if (next !== last) {
      last = next;
      onChange(next);
    }
  };
  let observer = null;
  if (typeof MutationObserver !== 'undefined') {
    observer = new MutationObserver(check);
    observer.observe(doc.body, { subtree: true, childList: true, characterData: true });
  }
  const timer = setIntervalImpl(check, intervalMs);
  return () => {
    observer?.disconnect();
    clearIntervalImpl(timer);
  };
}
