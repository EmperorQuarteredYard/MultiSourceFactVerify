import test from 'node:test';
import assert from 'node:assert/strict';
import * as XLSX from 'xlsx';
import {
  buildExportWorkbook,
  checkSequence,
  evidenceCell,
  exportFileName,
  mapWorkflow,
  normalizeHeader,
  parseWorkbookRows,
  resolveMapping,
  splitRows,
  workbookToBuffer,
} from '../src/xlsx.js';

function sheetFromAoA(rows) {
  const wb = XLSX.utils.book_new();
  XLSX.utils.book_append_sheet(wb, XLSX.utils.aoa_to_sheet(rows), 'Sheet1');
  return wb;
}

const HEADERS = ['Fact ID', '待改写事实点', '采纳情况', '作业流程', '备注'];
const DATA = [
  HEADERS,
  ['N0001', '陈述一', '采纳', '已完成', 'x'],
  ['N0002', '   ', '采纳', '已完成', '空陈述应被过滤'],
  ['N0003', '陈述三', '', '忽略', 'z'],
];

test('表头归一：空白、全角括号、末尾括号内文本', () => {
  assert.equal(normalizeHeader(' Fact ID '), 'factid');
  assert.equal(normalizeHeader('待改写事实点（task）'), 'task');
});

test('列映射：显式优先，缺少必需列要报错', () => {
  const { mapping, missing } = resolveMapping(HEADERS);
  assert.equal(mapping.task, 1);
  assert.equal(mapping.adoptionStatus, 2);
  assert.deepEqual(missing, []);
  const explicit = resolveMapping(HEADERS, { task: 4 });
  assert.equal(explicit.mapping.task, 4);
  assert.deepEqual(resolveMapping(['备注']).missing, ['factId', 'task']);
});

test('解析：过滤空陈述、重排行序、只保留映射列', () => {
  const { rows } = parseWorkbookRows(sheetFromAoA(DATA));
  assert.deepEqual(rows.map((r) => [r.row_seq, r.fact_id, r.task_text]), [
    [1, 'N0001', '陈述一'],
    [2, 'N0003', '陈述三'],
  ]);
  assert.equal(rows[0].workflow, '已完成');
  assert.deepEqual(rows[0].original, ['N0001', '陈述一', '采纳', '已完成', 'x']);
});

test('筛选是 AND 条件，空串表示空值', () => {
  const { rows } = parseWorkbookRows(sheetFromAoA(DATA), { filters: { adoptionStatus: ['采纳'] } });
  assert.equal(rows.length, 1);
  const empty = parseWorkbookRows(sheetFromAoA(DATA), { filters: { adoptionStatus: [''] } });
  assert.equal(empty.rows.length, 1);
  assert.equal(empty.rows[0].fact_id, 'N0003');
});

test('作业流程映射与默认动作', () => {
  const rules = [{ from: '已完成', to: 'done' }];
  assert.equal(mapWorkflow('已完成', rules), 'done');
  assert.equal(mapWorkflow('未知', rules, { type: 'set', value: 'pending' }), 'pending');
  assert.equal(mapWorkflow('未知', rules, { type: 'ignore' }), 'ignore');
  assert.equal(mapWorkflow('', rules), 'pending');
});

test('导出：双 sheet、证据列换行、行序校验', () => {
  const before = [
    { row_seq: 1, fact_id: 'N0001', task_text: '陈述一', adoption_status_display: '', explanation: '', rewritten_claim: '', evidence_links: [], workflow: 'pending' },
    { row_seq: 2, fact_id: 'N0002', task_text: '陈述二', adoption_status_display: '', explanation: '', rewritten_claim: '', evidence_links: [], workflow: 'pending' },
  ];
  const after = [
    { row_seq: 1, fact_id: 'N0001', task_text: '陈述一', adoption_status_display: '改写', explanation: '说明', rewritten_claim: '新陈述', evidence_links: ['https://a.test', 'https://b.test'], workflow: 'pending' },
    { row_seq: 2, fact_id: 'N0002', task_text: '陈述二', adoption_status_display: '无需查证', explanation: '', rewritten_claim: '', evidence_links: [], workflow: 'pending' },
  ];
  const wb = buildExportWorkbook({ beforeRows: before, afterRows: after });
  assert.deepEqual(wb.SheetNames, ['处理前', '处理后']);
  const round = XLSX.read(workbookToBuffer(wb), { type: 'buffer' });
  const rows = XLSX.utils.sheet_to_json(round.Sheets['处理后'], { header: 1, defval: '' });
  assert.equal(rows.length, 3);
  assert.equal(rows[1][6], 'https://a.test\nhttps://b.test');
  assert.equal(rows[1][3], '改写');
  assert.equal(evidenceCell([]), '');
  assert.equal(checkSequence(after), true);
  assert.throws(() => buildExportWorkbook({ beforeRows: before, afterRows: [after[1]] }), /拒绝生成/);
});

test('行序不连续拒绝生成；分页与文件名', () => {
  const rows = [{ row_seq: 1 }, { row_seq: 3 }];
  assert.equal(checkSequence(rows), false);
  assert.deepEqual(splitRows([1, 2, 3, 4, 5], 2), [[1, 2], [3, 4], [5]]);
  assert.match(exportFileName(new Date('2026-12-10T08:09:10')), /^2026-12-10-08-09-10-AFCresult$/);
});
