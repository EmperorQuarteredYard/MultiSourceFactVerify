'use strict';

/**
 * P7 export tests. Run with:
 *   node --test extension/test
 *
 * Covers: pagination, row-order validation, response-shape rejection, sheet
 * layout, evidence-link joining, chunking, and a round-trip through the real
 * SheetJS build the extension ships.
 */

const test = require('node:test');
const assert = require('node:assert/strict');
const path = require('node:path');

const exp = require('../src/export.js');
const XLSX = require('../lib/xlsx.full.min.js');

const BASE = '/api/v1';

function row(seq, over) {
  return Object.assign(
    {
      row_seq: seq,
      fact_id: 'N' + String(seq).padStart(4, '0'),
      adoption_status: 'adopt',
      adoption_status_display: '采纳',
      explanation: '说明' + seq,
      rewritten_claim: '',
      evidence_links: [{ url: 'https://example.com/' + seq, raw_key_text: ['2001'] }],
      workflow: 'pending',
    },
    over || {}
  );
}

function response(body, status) {
  const code = status || 200;
  return {
    ok: code >= 200 && code < 300,
    status: code,
    json: async () => body,
  };
}

/** Fake fetch that serves the given pages in order and records URLs. */
function pagedFetch(pages) {
  const calls = [];
  const fn = async (url) => {
    calls.push(url);
    const idx = calls.length - 1;
    if (idx >= pages.length) throw new Error('unexpected request ' + url);
    return pages[idx];
  };
  fn.calls = calls;
  return fn;
}

function page(rows, total, nextCursor) {
  return response({ task_id: '208272', total, seq_ok: true, rows, next_cursor: nextCursor });
}

test('fetches a single page and returns its rows', async () => {
  const fetchImpl = pagedFetch([page([row(1), row(2)], 2, null)]);
  const out = await exp.fetchExportRows({ taskId: '208272', apiKey: 'ak_x', fetchImpl });
  assert.equal(out.total, 2);
  assert.equal(out.rows.length, 2);
  assert.equal(fetchImpl.calls.length, 1);
  assert.match(fetchImpl.calls[0], /\/tasks\/208272\/export-data\?cursor=0&limit=2000$/);
});

test('follows next_cursor across pages and keeps row order', async () => {
  const fetchImpl = pagedFetch([
    page([row(1), row(2)], 3, 2),
    page([row(3)], 3, null),
  ]);
  const out = await exp.fetchExportRows({ taskId: '208272', fetchImpl, limit: 2 });
  assert.deepEqual(out.rows.map((r) => r.row_seq), [1, 2, 3]);
  assert.match(fetchImpl.calls[1], /cursor=2&limit=2$/);
});

test('rejects when the server reports seq_ok = false', async () => {
  const fetchImpl = pagedFetch([
    response({ task_id: 't', total: 2, seq_ok: false, rows: [row(1)], next_cursor: null }),
  ]);
  await assert.rejects(
    exp.fetchExportRows({ taskId: 't', fetchImpl }),
    (err) => err.code === exp.Errors.SEQ_BROKEN
  );
});

test('rejects a gap that spans a page boundary', async () => {
  const fetchImpl = pagedFetch([
    page([row(1), row(2)], 4, 2),
    page([row(4)], 4, null),
  ]);
  await assert.rejects(
    exp.fetchExportRows({ taskId: 't', fetchImpl, limit: 2 }),
    (err) => err.code === exp.Errors.SEQ_BROKEN && err.expected === 3
  );
});

test('rejects when collected rows do not match total', async () => {
  const fetchImpl = pagedFetch([page([row(1), row(2)], 3, null)]);
  await assert.rejects(
    exp.fetchExportRows({ taskId: 't', fetchImpl }),
    (err) => err.code === exp.Errors.ROW_COUNT
  );
});

test('rejects an HTTP error', async () => {
  const fetchImpl = pagedFetch([response({ code: 'E_NOT_FOUND' }, 404)]);
  await assert.rejects(
    exp.fetchExportRows({ taskId: 't', fetchImpl }),
    (err) => err.code === exp.Errors.HTTP && err.status === 404
  );
});

test('rejects a malformed body', async () => {
  const fetchImpl = pagedFetch([response({ total: 1, seq_ok: true, rows: null })]);
  await assert.rejects(
    exp.fetchExportRows({ taskId: 't', fetchImpl }),
    (err) => err.code === exp.Errors.BAD_RESPONSE
  );
});

test('rejects a cursor that does not advance', async () => {
  const fetchImpl = pagedFetch([page([row(1)], 5, 0)]);
  await assert.rejects(
    exp.fetchExportRows({ taskId: 't', fetchImpl }),
    (err) => err.code === exp.Errors.BAD_RESPONSE
  );
});

test('joins evidence links with newlines and drops non-url entries', () => {
  const rows = [
    row(1, {
      evidence_links: [
        { url: 'https://a.example/1', raw_key_text: ['x'] },
        { url: 'https://b.example/2?q=1,2;3', raw_key_text: [] },
      ],
    }),
    row(2, { evidence_links: [] }),
    row(3, { evidence_links: undefined }),
  ];
  const data = exp.buildSheetData(rows);
  assert.equal(data.after[1][5], 'https://a.example/1\nhttps://b.example/2?q=1,2;3');
  assert.equal(data.after[2][5], '');
  assert.equal(data.after[3][5], '');
});

test('sheet headers follow 03 §5.3 and both sheets share row count', () => {
  const rows = [row(1), row(2)];
  const data = exp.buildSheetData(rows, {
    headers: { factId: 'ID' },
    beforeRows: { 1: { claim: '原始陈述', adoption_status: 'pending' } },
  });
  assert.deepEqual(data.after[0], [
    'ID',
    '待改写事实点',
    '采纳情况',
    '查证说明',
    '改写后事实点',
    '证据链接',
    '作业流程',
  ]);
  assert.equal(data.after.length, 3);
  assert.equal(data.before.length, 3);
  // 处理前 uses the caller's snapshot; missing keys become blank, not the result.
  assert.equal(data.before[1][1], '原始陈述');
  assert.equal(data.before[1][2], 'pending');
  assert.equal(data.before[2][1], '');
  assert.equal(data.before[2][2], '');
  // 处理后 uses the server result.
  assert.equal(data.after[1][2], '采纳');
});

test('builds a workbook with the two named sheets in order', () => {
  const rows = [row(1), row(2)];
  const wb = exp.buildWorkbook(XLSX, exp.buildSheetData(rows));
  assert.deepEqual(wb.SheetNames, ['处理后', '处理前']);
  assert.ok(wb.Sheets['处理后']['!cols']);
});

test('round-trips through SheetJS: values and evidence column survive', () => {
  const rows = [row(1), row(2, { rewritten_claim: '改写后的陈述' })];
  const wb = exp.buildWorkbook(XLSX, exp.buildSheetData(rows));
  const bytes = XLSX.write(wb, { bookType: 'xlsx', type: 'buffer' });
  const back = XLSX.read(bytes, { type: 'buffer' });

  const after = XLSX.utils.sheet_to_json(back.Sheets['处理后'], { header: 1, raw: false });
  assert.equal(after.length, 3);
  assert.equal(after[0][2], '采纳情况');
  assert.equal(after[1][0], 'N0001');
  assert.equal(after[2][4], '改写后的陈述');
  assert.equal(after[1][5], 'https://example.com/1');

  const before = XLSX.utils.sheet_to_json(back.Sheets['处理前'], { header: 1, raw: false });
  assert.equal(before.length, after.length);
});

test('splits into one file per chunk with a numbered suffix after the first', () => {
  const rows = [row(1), row(2), row(3), row(4), row(5)];
  const files = exp.buildExportFiles(rows, XLSX, {
    chunkSize: 2,
    fileBase: '2026-10-23-11-00-00-AFCresult',
  });
  assert.deepEqual(
    files.map((f) => f.name),
    [
      '2026-10-23-11-00-00-AFCresult.xlsx',
      '2026-10-23-11-00-00-AFCresult-part2.xlsx',
      '2026-10-23-11-00-00-AFCresult-part3.xlsx',
    ]
  );
  assert.deepEqual(files.map((f) => f.rows.length), [2, 2, 1]);
});

test('file name uses the local timestamp format', () => {
  const d = new Date(2026, 9, 23, 11, 4, 5);
  assert.equal(exp.defaultFileName(d), '2026-10-23-11-04-05-AFCresult.xlsx');
  assert.equal(exp.timestamp(d), '2026-10-23-11-04-05');
});

test('exportTask wires fetch, split, and save together', async () => {
  const fetchImpl = pagedFetch([page([row(1), row(2), row(3)], 3, null)]);
  const saved = [];
  const result = await exp.exportTask({
    taskId: '208272',
    apiKey: 'ak_x',
    fetchImpl,
    XLSX,
    chunkSize: 2,
    fileBase: 'out',
    save: async (name, wb, bytes) => {
      assert.ok(wb);
      assert.ok(bytes && bytes.byteLength > 0);
      saved.push(name);
    },
  });
  assert.deepEqual(saved, ['out.xlsx', 'out-part2.xlsx']);
  assert.equal(result.total, 3);
  assert.equal(result.rows, 3);
  assert.deepEqual(result.files, [
    { name: 'out.xlsx', rows: 2 },
    { name: 'out-part2.xlsx', rows: 1 },
  ]);
});

test('exportTask with zero rows produces no file', async () => {
  const fetchImpl = pagedFetch([page([], 0, null)]);
  const saved = [];
  const result = await exp.exportTask({
    taskId: 't',
    fetchImpl,
    XLSX,
    save: async (n) => saved.push(n),
  });
  assert.deepEqual(result.files, []);
  assert.equal(result.total, 0);
  assert.deepEqual(saved, []);
});

test('exportTask refuses to save anything when seq is broken', async () => {
  const fetchImpl = pagedFetch([
    response({ task_id: 't', total: 2, seq_ok: false, rows: [row(1)], next_cursor: null }),
  ]);
  let saves = 0;
  await assert.rejects(
    exp.exportTask({ taskId: 't', fetchImpl, XLSX, save: async () => saves++ }),
    (err) => err.code === exp.Errors.SEQ_BROKEN
  );
  assert.equal(saves, 0);
});

test('patches wrapText onto the evidence column in the written xlsx', () => {
  const rows = [row(1), row(2)];
  const wb = exp.buildWorkbook(XLSX, exp.buildSheetData(rows));
  const bytes = exp.workbookToArray(XLSX, wb);

  const cfb = XLSX.CFB.read(bytes, { type: 'array' });
  const styles = Buffer.from(XLSX.CFB.find(cfb, '/xl/styles.xml').content).toString('utf8');
  assert.match(styles, /<alignment vertical="top" wrapText="1"\/>/);
  assert.match(styles, /<cellXfs count="2">/);

  for (const sheet of ['sheet1.xml', 'sheet2.xml']) {
    const xml = Buffer.from(XLSX.CFB.find(cfb, '/xl/worksheets/' + sheet).content).toString('utf8');
    // 证据链接 is the 6th column → F.
    assert.match(xml, /<c r="F1" s="1"/);
    assert.match(xml, /<c r="F2" s="1"/);
    assert.doesNotMatch(xml, /<c r="A1" s="1"/);
  }

  // Row heights are written for every data row.
  const sheet1 = Buffer.from(XLSX.CFB.find(cfb, '/xl/worksheets/sheet1.xml').content).toString('utf8');
  assert.match(sheet1, /<row r="1" ht="20" customHeight="1">/);
  assert.match(sheet1, /<row r="2" ht="48" customHeight="1"/);

  // The patched file still opens with SheetJS and keeps its values.
  const reread = XLSX.read(bytes, { type: 'array' });
  const data = XLSX.utils.sheet_to_json(reread.Sheets['处理后'], { header: 1 });
  assert.equal(data[1][0], 'N0001');
});

test('applyWrapStyle returns the input untouched when CFB is unavailable', () => {
  const bytes = new Uint8Array([1, 2, 3]);
  assert.equal(exp.applyWrapStyle({}, bytes, 5), bytes);
});

test('assembles the full 5000-row acceptance set across pages', async () => {
  // MVP-PLAN P7 验收：5000 行数据可拉完并组装。
  const TOTAL = 5000;
  const PAGE = 2000;
  const all = [];
  for (let i = 1; i <= TOTAL; i++) {
    all.push(
      row(i, {
        fact_id: 'N' + String(i).padStart(4, '0'),
        adoption_status_display: i % 3 === 0 ? '改写' : '采纳',
      })
    );
  }
  const pages = [];
  for (let start = 0; start < TOTAL; start += PAGE) {
    const chunk = all.slice(start, start + PAGE);
    const next = start + PAGE < TOTAL ? start + PAGE : null;
    pages.push(page(chunk, TOTAL, next));
  }
  const fetchImpl = pagedFetch(pages);

  const saved = [];
  const result = await exp.exportTask({
    taskId: '208272',
    fetchImpl,
    XLSX,
    limit: PAGE,
    chunkSize: 2000,
    fileBase: 'big',
    save: async (name, wb, bytes) => {
      saved.push({ name, rows: wb.SheetNames.length });
      assert.ok(bytes && bytes.byteLength > 0);
    },
  });

  assert.equal(fetchImpl.calls.length, 3, '2000 + 2000 + 1000 rows → 3 requests');
  assert.equal(result.total, TOTAL);
  assert.equal(result.rows, TOTAL);
  assert.deepEqual(
    result.files.map((f) => f.rows),
    [2000, 2000, 1000]
  );
  assert.deepEqual(
    saved.map((s) => s.name),
    ['big.xlsx', 'big-part2.xlsx', 'big-part3.xlsx']
  );

  // Every row lands in exactly one file, in order, with both sheets present.
  const files = exp.buildExportFiles(all, XLSX, { chunkSize: 2000 });
  let seen = 0;
  for (const f of files) {
    assert.deepEqual(f.workbook.SheetNames, ['处理后', '处理前']);
    for (const r of f.rows) {
      assert.equal(r.row_seq, ++seen);
    }
  }
  assert.equal(seen, TOTAL);
});
