/** Tool spend (09 §8, 08 §4): search/fetch are metered per call, models per token. */
import { useEffect, useState } from 'react';
import { useAdmin } from '../context';
import { Badge, Card, Empty, ErrorBanner, PageHead, Stat, fmtNum, fmtPct, fmtTime } from '../../../shared/ui/kit';
import { navigate } from '../router';

interface Usage {
  since: string;
  window: string;
  totals: { searches: number; fetches: number; cache_hits: number; cache_hit_rate: number; failures: number; chars_out: number };
  cost: { tool_micros: number; model_micros: number; total_micros: number; currency: string };
  rates: { search_per_call: number; fetch_per_call: number };
  top_domains: Array<{ domain: string; calls: number; cache_hits: number }>;
  per_day: Array<{ day: string; searches: number; fetches: number; cache_hits: number; cache_hit_rate: string }>;
}

interface ToolCall {
  id: number;
  item_id: string;
  fact_id: string;
  kind: string;
  target: string;
  from_cache: boolean;
  result_count: number;
  chars_out: number;
  latency_ms: number;
  error_code?: string;
  created_at: string;
}

const yuan = (micros: number) => `¥${(micros / 1e6).toFixed(4)}`;

function ToolKind({ kind }: { kind: string }) {
  return <Badge tone={kind === 'fetch' ? 'info' : ''}>{kind === 'fetch' ? 'fetch' : 'search'}</Badge>;
}

export function ToolsPage({ kind }: { kind: string }) {
  const { app } = useAdmin();
  const [usage, setUsage] = useState<Usage | null>(null);
  const [calls, setCalls] = useState<ToolCall[] | null>(null);
  const [error, setError] = useState<unknown>(null);

  useEffect(() => {
    let cancelled = false;
    (async () => {
      try {
        const [u, c] = await Promise.all([
          app.client.request<Usage>('GET', '/admin/v1/tool-usage'),
          app.client.request<{ calls: ToolCall[] }>(
            'GET',
            `/admin/v1/tool-calls?limit=200${kind ? `&kind=${encodeURIComponent(kind)}` : ''}`,
          ),
        ]);
        if (cancelled) return;
        setUsage(u);
        setCalls(c.calls);
        setError(null);
      } catch (err) {
        if (!cancelled) setError(err);
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [app, kind]);

  return (
    <>
      <PageHead title="工具与成本" sub="search / fetch 按次计价，与模型 token 分开统计（09 §8）" />
      <ErrorBanner error={error} />
      {usage && <ToolSummary usage={usage} />}

      <Card
        title="调用明细"
        flush
        actions={
          <div className="segmented">
            {[
              { v: '', l: '全部' },
              { v: 'search', l: 'search' },
              { v: 'fetch', l: 'fetch' },
            ].map((opt) => (
              <button
                key={opt.v}
                className={kind === opt.v ? 'on' : ''}
                onClick={() => navigate(`#/tools${opt.v ? `?kind=${opt.v}` : ''}`)}
              >
                {opt.l}
              </button>
            ))}
          </div>
        }
      >
        {!calls ? (
          <div className="card-body faint small">加载中…</div>
        ) : calls.length === 0 ? (
          <Empty>该筛选下没有工具调用。</Empty>
        ) : (
          <table>
            <thead>
              <tr>
                <th>时间</th>
                <th>类型</th>
                <th>条目</th>
                <th>目标</th>
                <th>缓存</th>
                <th className="num">结果</th>
                <th className="num">字符</th>
                <th className="num">耗时</th>
                <th>错误</th>
              </tr>
            </thead>
            <tbody>
              {calls.map((c) => (
                <tr key={c.id}>
                  <td className="small nowrap">{fmtTime(c.created_at)}</td>
                  <td>
                    <ToolKind kind={c.kind} />
                  </td>
                  <td className="mono small">
                    <a href={`#/items/${c.item_id}`}>{c.fact_id}</a>
                  </td>
                  <td className="mono small">
                    <div style={{ maxWidth: 380, wordBreak: 'break-all' }}>{c.target}</div>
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
        )}
      </Card>

      <Card title="口径">
        <ul className="small muted">
          <li>search / fetch 都是上游按调用次数计费，没有峰谷区分；模型按 token 计费，缓存命中与未命中单价差 50 倍。</li>
          <li>缓存命中同样记一行：否则无法证明缓存生效，也测不出它省了多少。</li>
          <li>成本是观测值，不影响用户扣费——扣费按条目单价（09 §2）。</li>
          <li>成本列从 migration 0004 起才有值；更早的条目拆分为 0。</li>
        </ul>
      </Card>
    </>
  );
}

function ToolSummary({ usage: u }: { usage: Usage }) {
  const c = u.cost;
  const total = c.total_micros || 1;
  const toolPct = Math.round((c.tool_micros / total) * 100);
  const modelPct = 100 - toolPct;
  const calls = u.totals.searches + u.totals.fetches;

  return (
    <>
      <div className="grid cols-4" style={{ marginBottom: 14 }}>
        <Stat label="调用次数" value={fmtNum(calls)} hint={`${u.totals.searches} 检索 · ${u.totals.fetches} 抓取`} />
        <Stat label="缓存命中率" value={fmtPct(u.totals.cache_hit_rate, 1)} hint={`${u.totals.cache_hits} 次命中`} />
        <Stat label="工具成本" value={yuan(c.tool_micros)} hint={`¥${u.rates.search_per_call}/次 · ¥${u.rates.fetch_per_call}/次`} />
        <Stat label="模型成本" value={yuan(c.model_micros)} hint="tokens" />
      </div>

      <Card title="成本构成">
        <p className="small faint">
          窗口 {fmtTime(u.since)} 起（{u.window}）。工具与模型分开计价，比例决定该优化哪一侧。
        </p>
        <div style={{ display: 'flex', height: 18, borderRadius: 999, overflow: 'hidden', border: '1px solid var(--border)' }}>
          <div style={{ width: `${toolPct}%`, background: 'var(--warn)' }} title={`工具 ¥${(c.tool_micros / 1e6).toFixed(4)}`} />
          <div style={{ width: `${modelPct}%`, background: 'var(--accent)' }} title={`模型 ¥${(c.model_micros / 1e6).toFixed(4)}`} />
        </div>
        <div className="row small" style={{ marginTop: 8 }}>
          <span>
            <Badge tone="warn">工具</Badge> {toolPct}% · {yuan(c.tool_micros)}
          </span>
          <span>
            <Badge tone="info">模型</Badge> {modelPct}% · {yuan(c.model_micros)}
          </span>
          <span className="spacer" />
          <span className="muted">合计 {yuan(c.total_micros)}</span>
        </div>
        {toolPct >= 50 && (
          <div className="banner warn" style={{ marginTop: 12 }}>
            <strong>工具成本占大头</strong>
            <span>优先压 fetch 次数与抓取正文长度，而不是调档位。</span>
          </div>
        )}
      </Card>

      <div className="grid cols-2">
        <Card title="缓存命中率趋势">
          <p className="small faint">按天。改缓存策略后看这条，而不是只看今天的数字。</p>
          {u.per_day.length ? (
            <table>
              <thead>
                <tr>
                  <th>日期</th>
                  <th className="num">search</th>
                  <th className="num">fetch</th>
                  <th className="num">命中</th>
                  <th className="num">命中率</th>
                </tr>
              </thead>
              <tbody>
                {u.per_day.map((d) => (
                  <tr key={d.day}>
                    <td className="mono small">{d.day}</td>
                    <td className="num">{d.searches}</td>
                    <td className="num">{d.fetches}</td>
                    <td className="num">{d.cache_hits}</td>
                    <td className="num">{d.cache_hit_rate}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          ) : (
            <p className="faint small">该窗口没有数据。</p>
          )}
        </Card>

        <Card title="抓取最多的域名">
          <p className="small faint">同一域名反复抓取是最直接的缓存与预算优化点。</p>
          {u.top_domains.length ? (
            <table>
              <thead>
                <tr>
                  <th>域名</th>
                  <th className="num">抓取</th>
                  <th className="num">缓存命中</th>
                </tr>
              </thead>
              <tbody>
                {u.top_domains.slice(0, 10).map((d) => (
                  <tr key={d.domain}>
                    <td className="mono small">{d.domain}</td>
                    <td className="num">{d.calls}</td>
                    <td className="num">{d.cache_hits}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          ) : (
            <p className="faint small">该窗口没有 fetch 调用。</p>
          )}
        </Card>
      </div>
    </>
  );
}
