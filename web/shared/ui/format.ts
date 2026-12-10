// 展示格式化：纯函数，便于单测（08 §5.1）。

export function formatDateTime(iso: string | null | undefined): string {
  if (!iso) return '—';
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return '—';
  const p = (n: number) => String(n).padStart(2, '0');
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())} ${p(d.getHours())}:${p(d.getMinutes())}`;
}

export function formatDate(iso: string | null | undefined): string {
  if (!iso) return '—';
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return '—';
  const p = (n: number) => String(n).padStart(2, '0');
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}`;
}

export function formatPercent(value: number | null | undefined, digits = 1): string {
  if (value === null || value === undefined || Number.isNaN(value)) return '—';
  return `${(value * 100).toFixed(digits)}%`;
}

export function truncate(text: string, max = 60): string {
  const chars = [...(text ?? '')];
  return chars.length > max ? `${chars.slice(0, max).join('')}…` : text;
}

export function formatCredits(value: number | null | undefined): string {
  return `${value ?? 0} 积分`;
}

export function formatMicros(value: number | null | undefined): string {
  if (value === null || value === undefined) return '—';
  return `¥${(value / 1_000_000).toFixed(4)}`;
}

export function shortId(value: string, head = 8): string {
  return value.length > head ? `${value.slice(0, head)}…` : value;
}

/** 把大段文本按行拆成批量入库的行（编辑器里粘贴用）。 */
export function parseTaskLines(text: string): Array<{ row_seq: number; fact_id: string; task_text: string }> {
  return text
    .split(/\r?\n/)
    .map((line) => line.trim())
    .filter((line) => line.length > 0)
    .map((line, i) => ({ row_seq: i + 1, fact_id: `N${String(i + 1).padStart(4, '0')}`, task_text: line }));
}
