/**
 * Client-side export (P7).
 *
 * Pulls `GET /tasks/{id}/export-data` page by page, validates row order, and
 * assembles the xlsx locally with SheetJS. The server never produces or caches
 * a workbook (B4, 03 §5.5).
 *
 * Loaded as a plain script by the sidepanel and as a CommonJS module by the
 * tests, hence the UMD wrapper. No build step.
 */
(function (global, factory) {
  if (typeof module === 'object' && module.exports) {
    module.exports = factory();
  } else {
    global.MSFVExport = factory();
  }
})(typeof self !== 'undefined' ? self : this, function () {
  'use strict';

  var DEFAULT_PAGE_SIZE = 2000;
  var DEFAULT_CHUNK_ROWS = 2000;
  var SHEET_AFTER = '处理后';
  var SHEET_BEFORE = '处理前';

  // Column keys in the order required by 03 §5.3.
  var COLUMN_KEYS = [
    'factId',
    'claim',
    'adoptionStatus',
    'explanation',
    'rewrittenClaim',
    'evidenceLinks',
    'workflow',
  ];

  var DEFAULT_HEADERS = {
    factId: 'Fact ID',
    claim: '待改写事实点',
    adoptionStatus: '采纳情况',
    explanation: '查证说明',
    rewrittenClaim: '改写后事实点',
    evidenceLinks: '证据链接',
    workflow: '作业流程',
  };

  var E_HTTP = 'E_EXPORT_HTTP';
  var E_BAD_RESPONSE = 'E_EXPORT_BAD_RESPONSE';
  var E_SEQ_BROKEN = 'E_EXPORT_SEQ_BROKEN';
  var E_ROW_COUNT = 'E_EXPORT_ROW_COUNT_MISMATCH';

  function ExportError(code, message, extra) {
    var err = new Error(message);
    err.name = 'ExportError';
    err.code = code;
    if (extra) {
      for (var k in extra) {
        if (Object.prototype.hasOwnProperty.call(extra, k)) err[k] = extra[k];
      }
    }
    return err;
  }

  function isFiniteNumber(v) {
    return typeof v === 'number' && isFinite(v);
  }

  /**
   * Fetch every page of export data and verify the row order.
   *
   * Rejects instead of returning partial data when:
   *   - the server reports `seq_ok = false` (06 §2.3: client must refuse),
   *   - row_seq is not 1,2,3,… across page boundaries,
   *   - the collected row count differs from `total`.
   */
  async function fetchExportRows(options) {
    var opts = options || {};
    var baseUrl = String(opts.baseUrl || '/api/v1').replace(/\/+$/, '');
    var limit = opts.limit || DEFAULT_PAGE_SIZE;
    var fetchImpl = opts.fetchImpl || (typeof fetch === 'function' ? fetch : null);
    if (typeof fetchImpl !== 'function') {
      throw ExportError(E_BAD_RESPONSE, 'fetch implementation is required');
    }
    if (!opts.taskId) throw ExportError(E_BAD_RESPONSE, 'taskId is required');

    var rows = [];
    var cursor = 0;
    var expectedSeq = 1;
    var total = null;

    for (;;) {
      var url =
        baseUrl +
        '/tasks/' +
        encodeURIComponent(opts.taskId) +
        '/export-data?cursor=' +
        cursor +
        '&limit=' +
        limit;

      var res = await fetchImpl(url, {
        method: 'GET',
        headers: { 'X-Api-Key': opts.apiKey || '' },
        signal: opts.signal,
      });
      if (!res || !res.ok) {
        throw ExportError(E_HTTP, 'export-data failed with HTTP ' + (res && res.status), {
          status: res && res.status,
        });
      }

      var page = await res.json();
      if (!page || !Array.isArray(page.rows) || !isFiniteNumber(page.total)) {
        throw ExportError(E_BAD_RESPONSE, 'export-data returned an unexpected body');
      }
      // The server already computes continuity within the page; a false value
      // means the task itself is not exportable.
      if (page.seq_ok !== true) {
        throw ExportError(E_SEQ_BROKEN, 'server reported seq_ok = false');
      }

      for (var i = 0; i < page.rows.length; i++) {
        var row = page.rows[i];
        if (!row || !isFiniteNumber(row.row_seq) || row.row_seq !== expectedSeq) {
          throw ExportError(E_SEQ_BROKEN, 'row_seq is not continuous at ' + expectedSeq, {
            expected: expectedSeq,
            got: row && row.row_seq,
          });
        }
        expectedSeq++;
        rows.push(row);
      }

      total = page.total;
      if (typeof opts.onProgress === 'function') {
        opts.onProgress({ loaded: rows.length, total: total, page: cursor });
      }

      if (page.next_cursor === null || page.next_cursor === undefined) break;
      // Guard against a cursor that does not advance, which would loop forever.
      if (!isFiniteNumber(page.next_cursor) || page.next_cursor <= cursor) {
        throw ExportError(E_BAD_RESPONSE, 'next_cursor did not advance');
      }
      cursor = page.next_cursor;
    }

    if (rows.length !== total) {
      throw ExportError(E_ROW_COUNT, 'expected ' + total + ' rows, collected ' + rows.length, {
        expected: total,
        got: rows.length,
      });
    }
    return { rows: rows, total: total };
  }

  function newlineJoin(urls) {
    if (!urls) return '';
    if (typeof urls === 'string') return urls;
    if (!Array.isArray(urls)) return '';
    var out = [];
    for (var i = 0; i < urls.length; i++) {
      var u = urls[i];
      var url = typeof u === 'string' ? u : u && u.url;
      // Only the URL itself: no index, no raw_key_text, no brackets (03 §5.5).
      if (url) out.push(String(url));
    }
    return out.join('\n');
  }

  /**
   * Turn fetched rows into sheet data.
   *
   * `beforeRows` is the caller's snapshot of the uploaded file keyed by
   * row_seq: { row_seq: { claim, adoption_status, explanation,
   *   rewritten_claim, evidence_links, workflow } }. It supplies the column
   * values the server never returns (the original claim) and backs the
   * 处理前 sheet. Both sheets keep the same row count and order.
   */
  function buildSheetData(rows, options) {
    var opts = options || {};
    var headers = opts.headers || DEFAULT_HEADERS;
    var beforeRows = opts.beforeRows || {};

    var headerRow = [];
    for (var c = 0; c < COLUMN_KEYS.length; c++) {
      headerRow.push(headers[COLUMN_KEYS[c]] || DEFAULT_HEADERS[COLUMN_KEYS[c]]);
    }

    var after = [headerRow.slice()];
    var before = [headerRow.slice()];

    for (var i = 0; i < rows.length; i++) {
      var row = rows[i];
      var was = beforeRows[row.row_seq] || {};

      after.push([
        str(row.fact_id),
        str(was.claim),
        str(row.adoption_status_display),
        str(row.explanation),
        str(row.rewritten_claim),
        newlineJoin(row.evidence_links),
        str(row.workflow),
      ]);

      // 处理前 mirrors the original file values. Fields the client does not
      // hold fall back to blank rather than to the result value, so the two
      // sheets stay distinguishable.
      before.push([
        str(row.fact_id),
        str(was.claim),
        str(was.adoption_status),
        str(was.explanation),
        str(was.rewritten_claim),
        newlineJoin(was.evidence_links),
        str(was.workflow),
      ]);
    }

    return { before: before, after: after };
  }

  function str(v) {
    return v === null || v === undefined ? '' : String(v);
  }

  function columnWidths(headerRow, dataRows) {
    var widths = [];
    for (var c = 0; c < headerRow.length; c++) {
      var w = String(headerRow[c] || '').length;
      for (var r = 1; r < dataRows.length; r++) {
        var cell = str(dataRows[r][c]);
        var longest = 0;
        var parts = cell.split('\n');
        for (var p = 0; p < parts.length; p++) {
          if (parts[p].length > longest) longest = parts[p].length;
        }
        if (longest > w) w = longest;
      }
      // wch is measured in characters; clamp so a single long URL does not
      // push every other column off screen.
      widths.push({ wch: Math.min(Math.max(w, 8), 60) });
    }
    return widths;
  }

  /**
   * Build one workbook holding both sheets. `XLSX` is injected so tests can
   * run the official library in Node.
   */
  function buildWorkbook(XLSX, sheetData, sheetNames) {
    if (!XLSX || !XLSX.utils) throw new Error('SheetJS (XLSX) is required');
    var names = sheetNames || {};
    var wb = XLSX.utils.book_new();

    var afterSheet = XLSX.utils.aoa_to_sheet(sheetData.after);
    styleSheet(afterSheet, sheetData.after);
    XLSX.utils.book_append_sheet(wb, afterSheet, names.after || SHEET_AFTER);

    var beforeSheet = XLSX.utils.aoa_to_sheet(sheetData.before);
    styleSheet(beforeSheet, sheetData.before);
    XLSX.utils.book_append_sheet(wb, beforeSheet, names.before || SHEET_BEFORE);

    return wb;
  }

  // 03 §5.5: the evidence column gets a wider row so several newline-separated
  // URLs are readable without manual resizing.
  var HEADER_HEIGHT_HPT = 20;
  var DATA_HEIGHT_HPT = 48;

  function styleSheet(ws, dataRows) {
    ws['!cols'] = columnWidths(dataRows[0] || [], dataRows);
    var rows = [{ hpt: HEADER_HEIGHT_HPT }];
    for (var r = 1; r < dataRows.length; r++) rows.push({ hpt: DATA_HEIGHT_HPT });
    ws['!rows'] = rows;
  }

  /**
   * SheetJS Community does not write cell styles, but 03 §5.5 requires
   * `wrapText` on the evidence-links column. Post-process the generated zip:
   * append one alignment style to styles.xml and tag the column's cells with
   * it. Returns the original bytes untouched if the structure is unexpected.
   */
  function applyWrapStyle(XLSX, bytes, columnIndex) {
    var CFB = XLSX && XLSX.CFB;
    if (!CFB) return bytes;
    // CFB only accepts a typed array; XLSX.write(type:'array') hands back an
    // ArrayBuffer.
    var input = bytes instanceof ArrayBuffer ? new Uint8Array(bytes) : bytes;
    try {
      var cfb = CFB.read(input, { type: 'buffer' });
      var stylesEntry = CFB.find(cfb, '/xl/styles.xml');
      if (!stylesEntry || !stylesEntry.content) return bytes;
      var styles = Buffer.from(stylesEntry.content).toString('utf8');
      var styled = injectWrapStyle(styles);
      if (!styled) return bytes;
      stylesEntry.content = Buffer.from(styled.xml, 'utf8');

      var col = columnLetter(columnIndex);
      var cellStyleId = styled.styleIndex;
      for (var i = 0; i < cfb.FullPaths.length; i++) {
        var p = cfb.FullPaths[i];
        if (!/\/xl\/worksheets\/sheet\d+\.xml$/.test(p)) continue;
        var entry = CFB.find(cfb, p);
        if (!entry || !entry.content) continue;
        var xml = Buffer.from(entry.content).toString('utf8');
        var next = tagColumnCells(xml, col, cellStyleId);
        if (next !== xml) entry.content = Buffer.from(next, 'utf8');
      }
      return CFB.write(cfb, { fileType: 'zip', type: 'array' });
    } catch (e) {
      return bytes;
    }
  }

  /** Adds a wrap-aligned xf to cellXfs; returns { xml, styleIndex } or null. */
  function injectWrapStyle(styles) {
    var m = /<cellXfs count="(\d+)">([\s\S]*?)<\/cellXfs>/.exec(styles);
    if (!m) return null;
    var count = parseInt(m[1], 10);
    var xf =
      '<xf numFmtId="0" fontId="0" fillId="0" borderId="0" xfId="0" applyAlignment="1">' +
      '<alignment vertical="top" wrapText="1"/></xf>';
    var next =
      styles.slice(0, m.index) +
      '<cellXfs count="' + (count + 1) + '">' +
      m[2] +
      xf +
      '</cellXfs>' +
      styles.slice(m.index + m[0].length);
    return { xml: next, styleIndex: count };
  }

  /** Tags every cell in `col` with s="styleId", preserving other attributes. */
  function tagColumnCells(xml, col, styleId) {
    var re = new RegExp('<c r="' + col + '(\\d+)"(?![^>]*\\bs=")([^>]*)>', 'g');
    return xml.replace(re, function (all, rowNum, attrs) {
      return '<c r="' + col + rowNum + '" s="' + styleId + '"' + attrs + '>';
    });
  }

  function columnLetter(index) {
    var n = index + 1;
    var s = '';
    while (n > 0) {
      var rem = (n - 1) % 26;
      s = String.fromCharCode(65 + rem) + s;
      n = Math.floor((n - 1) / 26);
    }
    return s;
  }

  function pad2(n) {
    return n < 10 ? '0' + n : String(n);
  }

  /** Local timestamp in the `YYYY-MM-DD-HH-mm-ss` form used for file names. */
  function timestamp(date) {
    var d = date || new Date();
    return (
      d.getFullYear() +
      '-' +
      pad2(d.getMonth() + 1) +
      '-' +
      pad2(d.getDate()) +
      '-' +
      pad2(d.getHours()) +
      '-' +
      pad2(d.getMinutes()) +
      '-' +
      pad2(d.getSeconds())
    );
  }

  function defaultFileName(date) {
    return timestamp(date) + '-AFCresult.xlsx';
  }

  /**
   * Split rows into one workbook per `chunkSize` rows (03 §5.5 step 4).
   * Returns [{ name, workbook, rows }] in order.
   */
  function buildExportFiles(rows, XLSX, options) {
    var opts = options || {};
    var chunkSize = opts.chunkSize || DEFAULT_CHUNK_ROWS;
    if (chunkSize < 1) chunkSize = DEFAULT_CHUNK_ROWS;
    var base = opts.fileBase || defaultFileName(opts.now ? opts.now() : new Date());
    base = base.replace(/\.xlsx$/i, '');

    var files = [];
    var part = 0;
    for (var start = 0; start < rows.length; start += chunkSize) {
      part++;
      var chunk = rows.slice(start, start + chunkSize);
      var sheetData = buildSheetData(chunk, opts);
      var name = part === 1 ? base + '.xlsx' : base + '-part' + part + '.xlsx';
      files.push({
        name: name,
        rows: chunk,
        workbook: buildWorkbook(XLSX, sheetData, opts.sheetNames),
      });
    }
    return files;
  }

  function workbookToArray(XLSX, wb) {
    var bytes = XLSX.write(wb, { bookType: 'xlsx', type: 'array' });
    // Column 6 is evidenceLinks (see COLUMN_KEYS).
    return applyWrapStyle(XLSX, bytes, COLUMN_KEYS.indexOf('evidenceLinks'));
  }

  /**
   * Browser save helper: turns the workbook bytes into a download.
   */
  function downloadSaver(XLSX, wb, name) {
    var data = workbookToArray(XLSX, wb);
    var blob = new Blob([data], {
      type: 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet',
    });
    var url = URL.createObjectURL(blob);
    var a = document.createElement('a');
    a.href = url;
    a.download = name || 'export.xlsx';
    a.click();
    setTimeout(function () {
      URL.revokeObjectURL(url);
    }, 0);
  }

  /**
   * End-to-end export: fetch, validate, split, hand each workbook to `save`.
   *
   * `save(name, workbook, bytes)` is injected. In the browser it defaults to a
   * download; tests pass a collector.
   */
  async function exportTask(options) {
    var opts = options || {};
    var XLSX = opts.XLSX;
    if (!XLSX) throw new Error('SheetJS (XLSX) is required');

    var fetched = await fetchExportRows(opts);
    if (fetched.rows.length === 0) {
      return { files: [], total: 0, rows: 0 };
    }

    var files = buildExportFiles(fetched.rows, XLSX, opts);
    var save = opts.save;
    if (typeof save !== 'function') {
      save = function (name, wb) {
        downloadSaver(XLSX, wb, name);
      };
    }
    for (var i = 0; i < files.length; i++) {
      var bytes = opts.includeBytes === false ? null : workbookToArray(XLSX, files[i].workbook);
      await save(files[i].name, files[i].workbook, bytes);
    }
    return {
      files: files.map(function (f) {
        return { name: f.name, rows: f.rows.length };
      }),
      total: fetched.total,
      rows: fetched.rows.length,
    };
  }

  return {
    DEFAULT_PAGE_SIZE: DEFAULT_PAGE_SIZE,
    DEFAULT_CHUNK_ROWS: DEFAULT_CHUNK_ROWS,
    COLUMN_KEYS: COLUMN_KEYS,
    DEFAULT_HEADERS: DEFAULT_HEADERS,
    SHEET_AFTER: SHEET_AFTER,
    SHEET_BEFORE: SHEET_BEFORE,
    Errors: {
      HTTP: E_HTTP,
      BAD_RESPONSE: E_BAD_RESPONSE,
      SEQ_BROKEN: E_SEQ_BROKEN,
      ROW_COUNT: E_ROW_COUNT,
    },
    fetchExportRows: fetchExportRows,
    buildSheetData: buildSheetData,
    buildWorkbook: buildWorkbook,
    buildExportFiles: buildExportFiles,
    applyWrapStyle: applyWrapStyle,
    workbookToArray: workbookToArray,
    defaultFileName: defaultFileName,
    timestamp: timestamp,
    exportTask: exportTask,
  };
});
