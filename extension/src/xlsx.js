// xlsx-process：表头识别、筛选、列映射、行序与双 sheet 导出（03 §6）。
import * as XLSX from 'xlsx';

export const MAX_ROWS = 5000;
export const DEFAULT_EXPORT_PAGE_SIZE = 2000;

export const COLUMN_KEYS = ['factId', 'task', 'adoptionStatus', 'explanation', 'rewrittenText', 'evidenceLinks', 'workflow'];

const HEADER_ALIASES = {
  factId: ['Fact ID', 'Fact_ID', 'fact_id', '编号'],
  task: ['待改写事实点', 'task_text', '陈述'],
  adoptionStatus: ['采纳情况', 'adoption_status', '结论'],
  explanation: ['查证说明', 'explanation'],
  rewrittenText: ['改写后事实点', 'rewritten_claim', '改写后陈述'],
  evidenceLinks: ['证据链接', 'evidence_links', '证据'],
  workflow: ['作业流程', 'workflow', '作业状态'],
};

/** 表头归一：去空白、全角括号转半角、取末尾括号内文本（03 §6.2）。 */
export function normalizeHeader(header) {
  let h = String(header ?? '')
    .replace(/\s+/g, '')
    .replace(/（/g, '(')
    .replace(/）/g, ')');
  const m = /\(([^()]*)\)$/.exec(h);
  if (m) h = m[1];
  return h.toLowerCase();
}

export function resolveMapping(headers, explicit = {}) {
  const normalized = headers.map(normalizeHeader);
  const mapping = {};
  const missing = [];
  for (const key of COLUMN_KEYS) {
    const explicitIndex = explicit[key];
    if (typeof explicitIndex === 'number' && explicitIndex >= 0) {
      mapping[key] = explicitIndex;
      continue;
    }
    const aliases = (HEADER_ALIASES[key] ?? []).map(normalizeHeader);
    const index = normalized.findIndex((h) => aliases.includes(h));
    if (index >= 0) mapping[key] = index;
    else if (key === 'factId' || key === 'task') missing.push(key);
  }
  return { mapping, missing };
}

export function mapWorkflow(raw, rules = [], defaultAction = { type: 'keep' }) {
  const value = String(raw ?? '').trim();
  for (const rule of rules) {
    if (String(rule.from ?? '').trim() === value) return rule.to;
  }
  if (defaultAction.type === 'set') return defaultAction.value;
  if (defaultAction.type === 'ignore') return 'ignore';
  return raw || 'pending';
}

function cell(row, index) {
  if (index === undefined) return '';
  const value = row[index];
  return value === undefined || value === null ? '' : String(value);
}

/**
 * 解析工作表为标注任务行：筛选（AND，空串表示空值）→ 空陈述过滤 → 行序重排。
 * 只提交映射列、原始行号与 fact_id，不提交整表（03 §6.1）。
 */
export function parseWorkbookRows(workbook, options = {}) {
  const {
    sheetName,
    explicitMapping = {},
    filters = {},
    workflowRules = [],
    workflowDefault = { type: 'keep' },
  } = options;
  const sheet = sheetName ? workbook.Sheets[sheetName] : workbook.Sheets[workbook.SheetNames[0]];
  if (!sheet) throw new Error('工作表不存在');
  const matrix = XLSX.utils.sheet_to_json(sheet, { header: 1, raw: false, defval: '' });
  if (matrix.length === 0) throw new Error('空表格');
  const headers = matrix[0].map((h) => String(h ?? ''));
  const { mapping, missing } = resolveMapping(headers, explicitMapping);
  if (missing.length) throw new Error(`缺少必需列：${missing.join(', ')}`);

  const filterIndexes = Object.entries(filters)
    .filter(([key]) => mapping[key] !== undefined)
    .map(([key, values]) => ({ index: mapping[key], values: (values ?? []).map(String) }));

  const rows = [];
  for (let i = 1; i < matrix.length; i += 1) {
    const raw = matrix[i];
    if (!raw || raw.every((v) => String(v ?? '').trim() === '')) continue;
    const matched = filterIndexes.every(({ index, values }) => {
      const value = String(raw[index] ?? '').trim();
      return values.includes(value);
    });
    if (!matched) continue;
    const taskText = cell(raw, mapping.task).trim();
    if (!taskText) continue; // 空陈述在客户端过滤（D13）
    if (rows.length >= MAX_ROWS) throw new Error(`超过 ${MAX_ROWS} 行，请先筛选或拆分`);
    rows.push({
      row_seq: rows.length + 1,
      fact_id: cell(raw, mapping.factId).trim(),
      task_text: taskText,
      workflow: mapWorkflow(cell(raw, mapping.workflow), workflowRules, workflowDefault),
      original: raw.map((v) => String(v ?? '')),
    });
  }
  return { headers, mapping, rows };
}

/** row_seq 必须从 1 开始连续无重复（导出前再次校验，03 §6.5）。 */
export function checkSequence(rows) {
  return rows.every((row, i) => Number(row.row_seq) === i + 1);
}

export function splitRows(rows, pageSize = DEFAULT_EXPORT_PAGE_SIZE) {
  const size = Math.max(1, Number(pageSize) || DEFAULT_EXPORT_PAGE_SIZE);
  const pages = [];
  for (let i = 0; i < rows.length; i += size) pages.push(rows.slice(i, i + size));
  return pages;
}

export const EXPORT_COLUMNS = ['row_seq', 'fact_id', 'task_text', 'adoption_status_display', 'explanation', 'rewritten_claim', 'evidence_links', 'workflow'];

export const EXPORT_HEADERS = {
  row_seq: '行序',
  fact_id: 'Fact ID',
  task_text: '待改写事实点',
  adoption_status_display: '采纳情况',
  explanation: '查证说明',
  rewritten_claim: '改写后事实点',
  evidence_links: '证据链接',
  workflow: '作业流程',
};

/** 证据链接列：换行分隔，只写 URL 本身；unrelated 已由服务端剔除。 */
export function evidenceCell(links) {
  return (links ?? []).map((l) => String(l ?? '').trim()).filter(Boolean).join('\n');
}

/**
 * 组装双 sheet 工作簿：处理前 = 原始快照，处理后 = 回写结果；两者行序与行数一致。
 */
export function buildExportWorkbook({ beforeRows, afterRows }) {
  if (beforeRows.length !== afterRows.length || !checkSequence(afterRows)) {
    throw new Error('行序不连续或前后行数不一致，拒绝生成');
  }
  const before = [EXPORT_HEADERS.row_seq ? EXPORT_COLUMNS.map((c) => EXPORT_HEADERS[c]) : []];
  for (const row of beforeRows) {
    before.push(EXPORT_COLUMNS.map((c) => (c === 'evidence_links' ? evidenceCell(row.evidence_links) : row[c] ?? '')));
  }
  const after = [EXPORT_COLUMNS.map((c) => EXPORT_HEADERS[c])];
  for (const row of afterRows) {
    after.push(EXPORT_COLUMNS.map((c) => (c === 'evidence_links' ? evidenceCell(row.evidence_links) : row[c] ?? '')));
  }
  const workbook = XLSX.utils.book_new();
  const beforeSheet = XLSX.utils.aoa_to_sheet(before);
  const afterSheet = XLSX.utils.aoa_to_sheet(after);
  for (const sheet of [beforeSheet, afterSheet]) {
    const evidenceCol = EXPORT_COLUMNS.indexOf('evidence_links');
    for (let r = 1; r <= afterRows.length; r += 1) {
      const addr = XLSX.utils.encode_cell({ r, c: evidenceCol });
      if (sheet[addr]) sheet[addr].z = '@';
      const row = sheet[`${XLSX.utils.encode_col(evidenceCol)}${r + 1}`];
      if (row) row.s = { alignment: { wrapText: true } };
    }
    sheet['!rows'] = Array.from({ length: afterRows.length + 1 }, () => ({ hpt: 30 }));
    sheet['!cols'] = EXPORT_COLUMNS.map((c) => ({ wch: c === 'evidence_links' ? 48 : 18 }));
  }
  XLSX.utils.book_append_sheet(workbook, beforeSheet, '处理前');
  XLSX.utils.book_append_sheet(workbook, afterSheet, '处理后');
  return workbook;
}

export function exportFileName(date = new Date()) {
  const p = (n) => String(n).padStart(2, '0');
  return `${date.getFullYear()}-${p(date.getMonth() + 1)}-${p(date.getDate())}-${p(date.getHours())}-${p(date.getMinutes())}-${p(date.getSeconds())}-AFCresult`;
}

/** 写入 buffer，供测试与下载。 */
export function workbookToBuffer(workbook) {
  return XLSX.write(workbook, { type: 'buffer', bookType: 'xlsx' });
}
