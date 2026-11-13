/** Admin item browse and detail (05 §2.9: show as much data as possible). */
import { useEffect, useState } from 'react';
import { useAdmin } from '../context';
import { AdoptionBadge, Badge, Card, Empty, ErrorBanner, PageHead, Stat, fmtNum, fmtTime } from '../../../shared/ui/kit';
import { navigate } from '../router';

interface AdminItem {
  item_id: string;
  task_id: string;
  fact_id: string;
  claim_text: string;
  status: string;
  adoption_status: string;
  rewritten_claim: string;
  explanation: string;
  version: number;
  argument?: string;
  provider?: string;
  prompt_version?: string;
  rigor?: string;
  attempt?: number;
  row_seq?: number;
  workflow?: string;
  search_calls?: number;
  fetch_calls?: number;
  tokens_total?: number;
  budget_exhausted?: boolean;
  retry_count?: number;
  manual_retry_count?: number;
  last_error_code?: string;
  created_at?: string;
  tool_calls?: ToolCall[];
  tool_cost?: ToolCost;
  detail?: Record<string, unknown>;
}

interface ToolCall {
  id: number;
  kind: string;
  target: string;
  from_cache: boolean;
  result_count: number;
  chars_out: number;
  latency_ms: number;
  error_code?: string;
}

interface ToolCost {
  search_calls: number;
  fetch_calls: number;
  tool_cost_micros: number;
  model_cost_micros: number;
  total_cost_micros: number;
  tokens_in: number;
  tokens_out: number;
  has_cost_detail: boolean;
}

const STATUSES = [
  { v: '', l: '全部' },
  { v: 'queued', l: 'queued' },
  { v: 'verifying', l: 'verifying' },
  { v: 'ready', l: 'ready' },
  { v: 'failed', l: 'failed' },
  { v: 'blocked', l: 'blocked' },
  { v: 'submitted', l: 'submitted' },
  { v: 'archived', l: 'archived' },
];

const yuan = (micros: number) => `¥${(micros / 1e6).toFixed(4)}`;

function ToolKind({ kind }: { kind: string }) {
  return <Badge tone={kind === 'fetch' ? 'info' : ''}>{kind === 'fetch' ? 'fetch' : 'search'}</Badge>;
}

export function ItemsPage({ initialQuery, initialStatus }: { initialQuery: string; initialStatus: string }) {
  const { app } = useAdmin();
  const [q, setQ] = useState(initialQuery);
  const [status, setStatus] = useState(initialStatus);
  const [items, setItems] = useState<AdminItem[] | null>(null);
  const [error, setError] = useState<unknown>(null);

  useEffect(() => {
    let cancelled = false;
    (async () => {
      const params: string[] = [];
      if (q.trim()) params.push(`q=${encodeURIComponent(q.trim())}`);
      if (status) params.push(`status=${encodeURIComponent(status)}`);
      try {
        const data = await app.client.request<{ items: AdminItem[] }>(
          'GET',
          `/admin/v1/items${params.length ? `?${params.join('&')}` : ''}`,
        );
        if (!cancelled) {
          setItems(data.items);
          setError(null);
        }
      } catch (err) {
        if (!cancelled) setError(err);
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [app, q, status]);

  return (
    <>
      <PageHead title="条目查询" sub="管理端可见用户端被剔除的字段" />
      <ErrorBanner error={error} />
      <Card>
        <div className="row">
          <input type="text" value={q} onChange={(e) => setQ(e.target.value)} placeholder="fact_id / item_id" />
          <button className="primary" onClick={() => setStatus(status)}>
            搜索
          </button>
          <div className="segmented">
            {STATUSES.map((opt) => (
              <button key={opt.v} className={status === opt.v ? 'on' : ''} onClick={() => setStatus(opt.v)}>
                {opt.l}
              </button>
            ))}
          </div>
        </div>
        <p className="small faint" style={{ marginTop: 8 }}>
          GET /admin/v1/items 只取当前版本（attempt = 0），按 fact_id / item_id 搜索，可按内部状态、任务、用户与时间筛选。
        </p>
      </Card>
      <Card flush>
        {!items ? (
          <div className="card-body faint small">加载中…</div>
        ) : items.length === 0 ? (
          <Empty>没有匹配的条目</Empty>
        ) : (
          <table>
            <thead>
              <tr>
                <th>Fact ID</th>
                <th>item_id</th>
                <th>陈述</th>
                <th>状态</th>
                <th>采纳</th>
                <th>版本</th>
              </tr>
            </thead>
            <tbody>
              {items.map((it) => (
                <tr key={it.item_id} style={{ cursor: 'pointer' }} onClick={() => navigate(`#/items/${it.item_id}`)}>
                  <td className="mono">{it.fact_id}</td>
                  <td className="mono small">{it.item_id}</td>
                  <td>
                    <div style={{ maxWidth: 380 }}>{it.claim_text || '—'}</div>
                  </td>
                  <td>
                    <Badge>{it.status}</Badge>
                  </td>
                  <td>
                    <AdoptionBadge value={it.adoption_status} />
                  </td>
                  <td className="num">v{it.version}</td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </Card>
    </>
  );
}

// ---- Item detail --------------------------------------------------------

export function ItemDetailPage({ itemId }: { itemId: string }) {
  const { app } = useAdmin();
  const [item, setItem] = useState<AdminItem | null>(null);
  const [error, setError] = useState<unknown>(null);

  useEffect(() => {
    let cancelled = false;
    app.client
      .request<AdminItem>('GET', `/admin/v1/items/${encodeURIComponent(itemId)}`)
      .then((got) => !cancelled && setItem(got))
      .catch((err) => !cancelled && setError(err));
    return () => {
      cancelled = true;
    };
  }, [app, itemId]);

  if (!item) {
    return (
      <>
        <PageHead title="条目" sub={itemId} />
        <ErrorBanner error={error} />
        {!error && <Card>加载中…</Card>}
      </>
    );
  }

  const internal: Array<[string, unknown]> = [
    ['provider（模型通道）', item.provider],
    ['prompt_version', item.prompt_version],
    ['rigor', item.rigor],
    ['attempt', item.attempt],
    ['row_seq', item.row_seq],
    ['workflow', item.workflow],
    ['search_calls', item.search_calls],
    ['fetch_calls', item.fetch_calls],
    ['tokens_total', item.tokens_total],
    ['budget_exhausted', item.budget_exhausted ? 'true' : 'false'],
    ['retry_count', item.retry_count],
    ['manual_retry_count', item.manual_retry_count],
    ['last_error_code', item.last_error_code || '—'],
    ['created_at', item.created_at ? fmtTime(item.created_at) : '—'],
  ];

  return (
    <>
      <PageHead title={`条目 ${item.fact_id}`} sub={`item_id ${item.item_id}`} />
      <ErrorBanner error={error} />
      <div className="row" style={{ marginBottom: 10 }}>
        <button className="small" onClick={() => navigate('#/items')}>
          返回列表
        </button>
        <Badge>{item.status}</Badge>
        <AdoptionBadge value={item.adoption_status} />
      </div>

      <Card title="用户可见部分">
        <p className="claim-text">{item.claim_text}</p>
        {item.rewritten_claim && (
          <p>
            <span className="small muted">改写后：</span>
            {item.rewritten_claim}
          </p>
        )}
        <h3 style={{ margin: '10px 0 4px' }}>查证说明（explanation）</h3>
        <div className="explanation">{item.explanation}</div>
      </Card>

      <Card title="内部字段（仅管理端）">
        <p className="small faint">
          用户端 DTO 不存在这些键；这里同时用两列展示，便于逐项对照契约（errors.detail.user_absent）。
        </p>
        <table>
          <thead>
            <tr>
              <th>字段</th>
              <th>值</th>
            </tr>
          </thead>
          <tbody>
            {internal.map(([k, v]) => (
              <tr key={k}>
                <td className="mono small">{k}</td>
                <td className="mono small">{String(v)}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </Card>

      <Card title="argument（用户端不下发，B5）">
        <p className="small faint">
          这是拼装 explanation 的原始论证文本。用户能看到说明里的论证内容，但看不到「哪条链接对应哪段」。
        </p>
        <div className="explanation">{item.argument || '—'}</div>
      </Card>

      {item.tool_cost && <ToolSpend cost={item.tool_cost} />}

      <Card title={`工具调用明细（${(item.tool_calls || []).length}）`} flush>
        {(item.tool_calls || []).length ? (
          <table>
            <thead>
              <tr>
                <th>类型</th>
                <th>目标</th>
                <th>缓存</th>
                <th className="num">结果数</th>
                <th className="num">字符</th>
                <th className="num">耗时</th>
                <th>错误</th>
              </tr>
            </thead>
            <tbody>
              {(item.tool_calls || []).map((c) => (
                <tr key={c.id}>
                  <td>
                    <ToolKind kind={c.kind} />
                  </td>
                  <td className="mono small">
                    <div style={{ maxWidth: 420, wordBreak: 'break-all' }}>{c.target}</div>
                  </td>
                  <td>{c.from_cache ? <Badge tone="ok">命中</Badge> : <span className="faint">未命中</span>}</td>
                  <td className="num">{c.result_count}</td>
                  <td className="num">{fmtNum(c.chars_out)}</td>
                  <td className="num">{c.latency_ms} ms</td>
                  <td>{c.error_code ? <Badge tone="danger">{c.error_code}</Badge> : <span className="faint">—</span>}</td>
                </tr>
              ))}
            </tbody>
          </table>
        ) : (
          <Empty>这条没有工具调用记录（例如 lite 档且未检索）。</Empty>
        )}
      </Card>

      <Card title="detail">
        <pre className="small" style={{ background: 'var(--surface-2)', padding: 10, borderRadius: 'var(--radius-sm)', overflowX: 'auto' }}>
          {JSON.stringify(item.detail, null, 2)}
        </pre>
      </Card>
    </>
  );
}

function ToolSpend({ cost }: { cost: ToolCost }) {
  const total = cost.tool_cost_micros + cost.model_cost_micros;
  const toolPct = total > 0 ? Math.round((cost.tool_cost_micros / total) * 100) : 0;
  return (
    <Card title="工具成本">
      <p className="small faint">
        search / fetch 按次计价（无峰谷），模型按 token 计价；两者分开记，才能回答「贵在检索还是贵在 token」。
      </p>
      <div className="grid cols-3">
        <Stat
          label={`工具（${cost.search_calls} 检索 + ${cost.fetch_calls} 抓取）`}
          value={yuan(cost.tool_cost_micros)}
          hint={`${toolPct}% of 总成本`}
        />
        <Stat
          label={`模型（${fmtNum(cost.tokens_in)} in / ${fmtNum(cost.tokens_out)} out）`}
          value={yuan(cost.model_cost_micros)}
          hint={`${100 - toolPct}% of 总成本`}
        />
        <Stat label="合计" value={yuan(total)} hint="积分收入按条目单价，与这里无关（09 §2）" />
      </div>
      {!cost.has_cost_detail && <div className="banner warn">这条成本记录早于 migration 0004，没有拆分值。</div>}
    </Card>
  );
}
