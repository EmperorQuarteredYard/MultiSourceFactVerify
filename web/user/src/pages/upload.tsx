/** Upload pipeline (03 §5.1–5.4): local parse → column mapping → preview → submit. */
import { useRef, useState, type ChangeEvent } from 'react';
import { useApp, errorText } from '../context';
import { Card, ErrorBanner, PageHead } from '../../../shared/ui/kit';
import { navigate } from '../router';

const COLUMN_KEYS = [
  { key: 'factId', label: 'Fact ID', hint: '事实点主键' },
  { key: 'claim', label: '待改写事实点', hint: '待查证陈述' },
  { key: 'adoptionStatus', label: '采纳情况', hint: '结果回写' },
  { key: 'explanation', label: '查证说明', hint: '结果回写' },
  { key: 'rewrittenClaim', label: '改写后事实点', hint: '结果回写' },
  { key: 'evidenceLinks', label: '证据链接', hint: '结果回写' },
  { key: 'workflow', label: '作业流程', hint: '状态转换' },
];

/** Normalises a header: whitespace removed, full-width parens folded. */
function normalizeHeader(s: string): string {
  const out = String(s || '').replace(/\s+/g, '').replace(/（/g, '(').replace(/）/g, ')');
  const tail = /\(([^()]*)\)$/.exec(out);
  return (tail ? tail[1] : out).toLowerCase();
}

/**
 * Fills all seven mapping keys (06 §2.3). Unmapped columns are empty strings —
 * the server validates key presence, not values. A missing key rejects the whole
 * request.
 */
function completeMapping(mapping: Record<string, string>): Record<string, string> {
  const out: Record<string, string> = {};
  for (const col of COLUMN_KEYS) out[col.key] = mapping[col.key] || '';
  return out;
}

interface Parsed {
  headers: string[];
  rows: Record<string, unknown>[];
  fileName: string;
  sheetName: string;
}

export function UploadPage() {
  const { app, toast } = useApp();
  const [parsed, setParsed] = useState<Parsed | null>(null);
  const [mapping, setMapping] = useState<Record<string, string>>({});
  const [source, setSource] = useState('');
  const [error, setError] = useState<unknown>(null);
  const fileRef = useRef<HTMLInputElement | null>(null);

  function applyParsed(headers: string[], rows: Record<string, unknown>[], src: string, fileName = '', sheetName = '') {
    const next: Record<string, string> = {};
    for (const col of COLUMN_KEYS) {
      const hit = headers.find(
        (hd) =>
          normalizeHeader(hd).includes(normalizeHeader(col.label)) || normalizeHeader(hd) === normalizeHeader(col.key),
      );
      if (hit) next[col.key] = hit;
    }
    setParsed({ headers, rows, fileName, sheetName });
    setMapping(next);
    setSource(src);
    setError(null);
  }

  async function onFile(e: ChangeEvent<HTMLInputElement>) {
    const file = e.target.files?.[0];
    if (!file) return;
    // SheetJS is loaded lazily: the browser build only ships it when the user
    // actually picks a spreadsheet.
    // SheetJS is loaded lazily: the browser build only ships it when the user
    // actually picks a spreadsheet. It is optional, so a missing module degrades
    // to the sample table instead of failing the page.
    const XLSX = await import('xlsx').catch(() => null);
    if (!XLSX) {
      toast('未加载 SheetJS，改用示例表', 'error');
      loadSample();
      return;
    }
    try {
      const buf = await file.arrayBuffer();
      const wb = XLSX.read(buf, { type: 'array' });
      const sheetName = wb.SheetNames[0];
      const sheet = wb.Sheets[sheetName];
      const json = XLSX.utils.sheet_to_json(sheet, { defval: '' }) as Record<string, unknown>[];
      const headers = json.length ? Object.keys(json[0]) : [];
      applyParsed(headers, json, file.name, file.name, sheetName);
    } catch (err) {
      toast(`解析失败：${(err as Error).message}`, 'error');
    }
  }

  function loadSample() {
    const headers = COLUMN_KEYS.map((c) => c.label);
    const rows = [
      { 'Fact ID': 'N0001', '待改写事实点': '公司成立于 1999 年', '作业流程': 'pending' },
      { 'Fact ID': 'N0002', '待改写事实点': '总部位于深圳', '作业流程': 'pending' },
      { 'Fact ID': 'N0003', '待改写事实点': '', '作业流程': 'pending' },
    ];
    applyParsed(headers, rows, '示例表（3 行，含 1 行空陈述）');
  }

  async function submit() {
    if (!parsed) return;
    if (!mapping.claim || !mapping.factId) {
      toast('至少需要映射 Fact ID 与待改写事实点', 'error');
      return;
    }
    const rows = parsed.rows.map((row, i) => ({
      row_seq: i + 1,
      fact_id: String(row[mapping.factId] || ''),
      claim: String(row[mapping.claim] || ''),
      workflow_raw: mapping.workflow ? String(row[mapping.workflow] || '') : '',
    }));
    try {
      const res = await app.client.request<{ accepted_rows: number; skipped_rows: number }>('POST', '/upload/xlsx', {
        query_id: `Q-${new Date().toISOString().slice(0, 10)}`,
        // The file name, sheet and headers land in xlsx_uploads (02 §4, 06 §2.3);
        // the file body never leaves the browser (B4).
        file_name: parsed.fileName,
        sheet_name: parsed.sheetName,
        headers_json: JSON.stringify(parsed.headers),
        column_mapping: completeMapping(mapping),
        rows,
        rigor: 'full',
      });
      toast(`已接受 ${res.accepted_rows} 行，跳过 ${res.skipped_rows} 行`, 'ok');
      navigate('#/tasks');
    } catch (err) {
      setError(err);
      toast(errorText(err), 'error');
    }
  }

  return (
    <>
      <PageHead title="上传 xlsx" sub="本地筛选、列映射、预览后再上传；导出也在客户端生成（B4）" />
      <ErrorBanner error={error} />
      <Card title="1. 选择文件">
        <div className="row">
          <input ref={fileRef} type="file" accept=".xlsx,.xls,.csv" onChange={onFile} />
          <button className="small" onClick={loadSample}>
            载入示例表
          </button>
        </div>
        <p className="small faint" style={{ marginTop: 8 }}>
          只会把映射后的列与原始行号上传；整张表不会离开浏览器。
        </p>
      </Card>

      <Card title="2. 列映射与预览">
        {!parsed ? (
          <p className="faint small">选择文件后在这里预览。没有真实文件时可用「载入示例表」。</p>
        ) : (
          <>
            <div className="banner info">
              来源：{source} · 表头 {parsed.headers.length} 列 · 数据 {parsed.rows.length} 行
            </div>
            <div className="grid cols-2">
              {COLUMN_KEYS.map((col) => (
                <label key={col.key} className="field">
                  <span>
                    {col.label} — {col.hint}
                  </span>
                  <select
                    value={mapping[col.key] || ''}
                    onChange={(e) => setMapping({ ...mapping, [col.key]: e.target.value })}
                  >
                    <option value="">（未映射）</option>
                    {parsed.headers.map((hd) => (
                      <option key={hd} value={hd}>
                        {hd}
                      </option>
                    ))}
                  </select>
                </label>
              ))}
            </div>
            <h3 style={{ margin: '12px 0 6px' }}>本地预览（前 5 行）</h3>
            <div style={{ overflowX: 'auto' }}>
              <table>
                <thead>
                  <tr>
                    {parsed.headers.map((hd) => (
                      <th key={hd}>{hd}</th>
                    ))}
                  </tr>
                </thead>
                <tbody>
                  {parsed.rows.slice(0, 5).map((row, i) => (
                    <tr key={i}>
                      {parsed.headers.map((hd) => (
                        <td key={hd} className="small">
                          {String(row[hd] ?? '')}
                        </td>
                      ))}
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
            <div className="row" style={{ marginTop: 12 }}>
              <button className="primary" onClick={submit}>
                确认导入并提交核查
              </button>
              <span className="small faint">只上传映射列与 row_seq；行数上限 5000（03 §5.2）</span>
            </div>
          </>
        )}
      </Card>

      <Card title="导出规则（03 §5.5）">
        <ul className="small muted">
          <li>导出前客户端校验 row_seq 连续、行数一致；不满足则拒绝生成。</li>
          <li>「证据链接」列在单元格内用换行分隔，只写 URL 本身。</li>
          <li>workflow = ignore 的行保留占位，不删除。</li>
        </ul>
      </Card>
    </>
  );
}
