/**
 * Dashboard (05 §2.2 / §2.3 / §2.9): one screen that answers three questions —
 * is billing healthy, which model are we using, what needs action.
 */
import { useEffect, useState } from 'react';
import { useAdmin } from '../context';
import { Card, ErrorBanner, PageHead, Stat, fmtNum, fmtPct, fmtTime } from '../../../shared/ui/kit';

interface Stats {
  counts: { users: number; tasks: number; items: number; failed: number; ready: number; budget_exhausted: number };
  providers: Array<{ provider: string; calls: number; failures: number }>;
}

interface Billing {
  balance_buckets: Array<{ label: string; count: number }>;
  today: { consumed: number; granted: number; refunded: number; failed_unbilled: number };
  window_30d: { consumed: number; items: number };
}

interface ProviderGroup {
  provider: string;
  model: string;
  prompt_version: string;
  calls: number;
  failures: number;
  success_rate: number;
  tokens: number;
  p50_latency_ms: number;
}

interface QuotaSnapshot {
  provider: string;
  model: string;
  window_kind: string;
  percent: number;
  resets_at: string;
  source: string;
  stale: boolean;
}

const WINDOW_LABEL: Record<string, string> = { rolling: '5 小时', weekly: '本周', monthly: '本月' };

export function DashboardPage() {
  const { app } = useAdmin();
  const [data, setData] = useState<{ stats: Stats; billing: Billing; providers: { groups: ProviderGroup[] }; quota: { snapshots: QuotaSnapshot[]; tightest: string } } | null>(null);
  const [error, setError] = useState<unknown>(null);

  useEffect(() => {
    let cancelled = false;
    (async () => {
      try {
        const [stats, billing, providers, quota] = await Promise.all([
          app.client.request<Stats>('GET', '/admin/v1/stats'),
          app.client.request<Billing>('GET', '/admin/v1/billing'),
          app.client.request<{ groups: ProviderGroup[] }>('GET', '/admin/v1/providers'),
          app.client.request<{ snapshots: QuotaSnapshot[]; tightest: string }>('GET', '/admin/v1/quota'),
        ]);
        if (!cancelled) setData({ stats, billing, providers, quota });
      } catch (err) {
        if (!cancelled) setError(err);
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [app]);

  if (!data) {
    return (
      <>
        <PageHead title="仪表盘" sub="计费是否正常、该用哪家模型、下一步做什么" />
        <ErrorBanner error={error} />
        {!error && <Card>加载中…</Card>}
      </>
    );
  }

  const { stats, billing, providers, quota } = data;
  const c = stats.counts;
  const tightest = quota.snapshots.find((s) => s.window_kind === quota.tightest);

  return (
    <>
      <PageHead title="仪表盘" sub="计费是否正常、该用哪家模型、下一步做什么" />
      <ErrorBanner error={error} />
      <div className="grid cols-4" style={{ marginBottom: 14 }}>
        <Stat label="用户" value={c.users} />
        <Stat label="任务" value={c.tasks} />
        <Stat label="条目" value={fmtNum(c.items)} />
        <Stat label="失败条目" value={c.failed} hint={`failed / 总数 = ${fmtPct(c.failed / Math.max(c.items, 1), 1)}`} />
      </div>
      <div className="grid cols-4" style={{ marginBottom: 14 }}>
        <Stat label="待人工确认" value={c.ready} hint="ready 不推进进度" />
        <Stat label="预算触顶" value={c.budget_exhausted} hint="budget_exhausted 条目" />
        <Stat label="当日消费" value={billing.today.consumed} hint="积分" />
        <Stat label="失败不计费" value={billing.today.failed_unbilled} hint="今日 failed" />
      </div>

      <div className="grid cols-2">
        <Card title="按通道的调用与失败">
          <table>
            <thead>
              <tr>
                <th>provider</th>
                <th className="num">调用</th>
                <th className="num">失败</th>
                <th className="num">失败率</th>
              </tr>
            </thead>
            <tbody>
              {stats.providers.map((p) => (
                <tr key={p.provider}>
                  <td className="mono">{p.provider}</td>
                  <td className="num">{fmtNum(p.calls)}</td>
                  <td className="num">{fmtNum(p.failures)}</td>
                  <td className="num">{fmtPct(p.failures / Math.max(p.calls, 1), 1)}</td>
                </tr>
              ))}
            </tbody>
          </table>
          <p className="small faint" style={{ marginTop: 8 }}>
            备用通道占比超过 15% 持续一天应排查（05 §2.2）。
          </p>
        </Card>

        <Card title="余额分布">
          <table>
            <thead>
              <tr>
                <th>余额区间</th>
                <th className="num">用户数</th>
              </tr>
            </thead>
            <tbody>
              {billing.balance_buckets.map((b) => (
                <tr key={b.label}>
                  <td>{b.label}</td>
                  <td className="num">{b.count}</td>
                </tr>
              ))}
            </tbody>
          </table>
          <div className="row small muted" style={{ marginTop: 8 }}>
            <span>近 30 天消费 {fmtNum(billing.window_30d.consumed)} 积分</span>
            <span>·</span>
            <span>条目 {fmtNum(billing.window_30d.items)}</span>
            <span>·</span>
            <span>
              赠送 {billing.today.granted} / 退款 {billing.today.refunded}
            </span>
          </div>
        </Card>
      </div>

      <Card title="通道额度水位（B9）">
        <p className="small faint">
          百分比来自上游 /v1/usage（实测），金额与条目数是换算值；水位取最紧的窗口 max(rolling, weekly, monthly)。
        </p>
        {tightest && (
          <div className={`banner ${tightest.percent >= 85 ? 'danger' : tightest.percent >= 70 ? 'warn' : 'info'}`}>
            <strong>最紧窗口：{WINDOW_LABEL[tightest.window_kind] || tightest.window_kind}</strong>
            <span>
              {tightest.percent}% · 重置于 {fmtTime(tightest.resets_at)}
            </span>
            {tightest.stale && <span className="badge warn">数据过期</span>}
          </div>
        )}
        <table>
          <thead>
            <tr>
              <th>窗口</th>
              <th className="num">已用</th>
              <th>水位</th>
              <th>重置</th>
              <th>来源</th>
            </tr>
          </thead>
          <tbody>
            {quota.snapshots.map((snap) => (
              <tr key={`${snap.window_kind}-${snap.model}`}>
                <td>{WINDOW_LABEL[snap.window_kind] || snap.window_kind}</td>
                <td className="num">{snap.percent}%</td>
                <td style={{ minWidth: 120 }}>
                  <div className="progress">
                    <i
                      style={{
                        width: `${Math.min(snap.percent, 100)}%`,
                        background: snap.percent >= 85 ? 'var(--danger)' : snap.percent >= 70 ? 'var(--warn)' : 'var(--accent)',
                      }}
                    />
                  </div>
                </td>
                <td className="small">{fmtTime(snap.resets_at)}</td>
                <td>
                  <span className="chip">{snap.source === 'api' ? '实测' : '估算'}</span>
                  {snap.stale && <span className="badge warn">过期</span>}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </Card>

      <Card title="模型与成本（按 provider + model + prompt_version 聚合）">
        <table>
          <thead>
            <tr>
              <th>provider</th>
              <th>model</th>
              <th>prompt_version</th>
              <th className="num">调用</th>
              <th className="num">成功率</th>
              <th className="num">token</th>
              <th className="num">P50 延迟</th>
            </tr>
          </thead>
          <tbody>
            {providers.groups.map((g) => (
              <tr key={`${g.provider}-${g.model}-${g.prompt_version}`}>
                <td className="mono">{g.provider}</td>
                <td className="mono small">{g.model}</td>
                <td className="mono small">{g.prompt_version}</td>
                <td className="num">{fmtNum(g.calls)}</td>
                <td className="num">{fmtPct(g.success_rate, 1)}</td>
                <td className="num">{fmtNum(g.tokens)}</td>
                <td className="num">{(g.p50_latency_ms / 1000).toFixed(1)}s</td>
              </tr>
            ))}
          </tbody>
        </table>
        <p className="small faint" style={{ marginTop: 8 }}>
          响应成功率、解析成功率与重试率都以 (prompt_version, server_version) 为键，用于区分提示词退化与服务端退化。
        </p>
      </Card>
    </>
  );
}
