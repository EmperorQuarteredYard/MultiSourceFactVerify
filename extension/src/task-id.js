// 批次 / 任务标识提取（03 §4.2）。取不到就返回 null，不填任何默认值。
export const BATCH_PATTERN = /_batch([0-9A-Za-z]+)_/;

/** 标题归一：连续空白折成一个空格，首尾去空白（03 §3.2）。 */
export function normalizeTitle(text) {
  return String(text ?? '').replace(/\s+/g, ' ').trim();
}

/**
 * 从页面标题文本提取 batch_id。
 * 命中 0 个或多个不同值时返回 null，并给出候选，调用方写日志而不是猜。
 */
export function extractBatchId(titleText) {
  const text = String(titleText ?? '');
  const found = [...text.matchAll(new RegExp(BATCH_PATTERN.source, 'g'))].map((m) => `batch${m[1]}`);
  const unique = [...new Set(found)];
  if (unique.length === 1) return { batchId: unique[0], candidates: unique };
  return { batchId: null, candidates: unique };
}

/** URL 兜底：/task/<id>（平台不保证，只用于最后兜底）。 */
export function extractTaskIdFromUrl(url) {
  const m = /\/task\/([0-9A-Za-z_-]+)/.exec(String(url ?? ''));
  return m ? m[1] : null;
}

/** 批次归域：事件是否属于当前面板（03 §9）。 */
export function belongsToBatch(eventBatchId, panelBatchId) {
  if (!eventBatchId || !panelBatchId) return false;
  return String(eventBatchId) === String(panelBatchId);
}
