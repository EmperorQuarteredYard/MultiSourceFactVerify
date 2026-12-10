import { useState } from 'react';
import { useAction, useApiQuery, useApp } from '../../shared/ui/context';
import { Badge, Banner, Card, ConfirmButton, DefinitionList, ErrorNote, Field, Loading, Stat } from '../../shared/ui/components';
import { formatMicros, formatPercent } from '../../shared/ui/format';
import { useRoute, useSetQuery } from '../../shared/ui/router';

const WINDOWS = ['1h', '24h', '7d', '30d'] as const;
type Window = (typeof WINDOWS)[number];

export function DashboardPage() {
  const app = useApp();
  const route = useRoute();
  const setQuery = useSetQuery();
  const rawWindow = route.query.get('window');
  const window: Window = WINDOWS.includes(rawWindow as Window) ? (rawWindow as Window) : '24h';

  const metrics = useApiQuery(() => app.api.admin.metrics(window), [window]);
  const quota = useApiQuery(() => app.api.admin.providerQuota(), []);
  const [fallbackReason, setFallbackReason] = useState('');
  const fallback = useAction();

  const m = metrics.data;
  const q = quota.data;

  return (
    <div className="stack">
      <div className="page-head">
        <div>
          <h1>仪表盘</h1>
          <p className="page-sub">窗口内指标；`since` 是窗口起点，不代表全量累计。所有比率是 0–1 小数。</p>
        </div>
        <label className="inline-actions">
          <span className="muted">窗口</span>
          <select value={window} onChange={(e) => setQuery({ window: e.target.value })} style={{ width: 110 }}>
            {WINDOWS.map((w) => (
              <option key={w} value={w}>
                {w}
              </option>
            ))}
          </select>
        </label>
      </div>

      {metrics.loading && <Loading />}
      {metrics.error && <ErrorNote>{metrics.error}</ErrorNote>}
      {m && (
        <>
          <div className="stat-row">
            <Stat label="任务总数" value={m.throughput.tasks_total} hint={`已完成 ${m.throughput.tasks_finished}`} />
            <Stat label="失败 / 阻塞" value={`${m.throughput.tasks_failed} / ${m.throughput.tasks_blocked}`} />
            <Stat label="人工 / 自动重试" value={`${m.throughput.retry_manual} / ${m.throughput.retry_auto}`} />
            <Stat label="预算触顶率" value={formatPercent(m.budget.exhausted_ratio)} />
          </div>

          <div className="grid-2">
            <Card title="流式性能">
              <DefinitionList
                items={[
                  { term: 'TTFT P50 / P95', value: `${m.streaming.ttft_ms.p50 ?? '—'} / ${m.streaming.ttft_ms.p95 ?? '—'} ms` },
                  { term: 'TTAFT P50 / P95', value: `${m.streaming.ttaft_ms.p50 ?? '—'} / ${m.streaming.ttaft_ms.p95 ?? '—'} ms` },
                  { term: 'TTAFT 样本', value: m.streaming.ttaft_ms.samples },
                  { term: 'token/s P50 / P95', value: `${m.streaming.tokens_per_sec.p50 ?? '—'} / ${m.streaming.tokens_per_sec.p95 ?? '—'}` },
                  { term: '埋点覆盖率', value: formatPercent(m.streaming.sample_ratio) },
                ]}
              />
              <p className="field-hint">TTFT 只统计首轮，TTAFT 只统计工具调用后的轮次；覆盖率低于 100% 说明有调用没采到首字时间。</p>
            </Card>

            <Card title="成本与成功率">
              <DefinitionList
                items={[
                  { term: '工具成本', value: formatMicros(m.cost.tool_micros) },
                  { term: '模型成本', value: formatMicros(m.cost.model_micros) },
                  { term: '模型响应率', value: formatPercent(m.success.model_response_rate) },
                  { term: '解析成功率', value: formatPercent(m.success.parse_rate) },
                  { term: '窗口起点', value: new Date(m.since).toLocaleString('zh-CN') },
                ]}
              />
              <p className="field-hint">工具按调用次数、模型按 token 计价，两条曲线分开记，不合并成一个数。</p>
            </Card>
          </div>

          <Banner kind="warn">
            指标缺口（与 06/06 §2 的差异）：当前实现未返回 `latency`（提交→下发、核查 P95）、`alerts` 告警列表与
            `group_by` 拆分；`success` 两项目前都按「完成/(完成+失败)」计算，不是真实的上游响应率与解析率。
          </Banner>
        </>
      )}

      <Card
        title="主通道额度"
        actions={q?.stale ? <Badge tone="warn">数据过期</Badge> : q ? <Badge tone="good">实测</Badge> : null}
      >
        {quota.loading && <Loading />}
        {quota.error && <ErrorNote>{quota.error}</ErrorNote>}
        {q && (
          <div className="split">
            <div>
              <DefinitionList
                items={[
                  { term: '提供商 / 模型', value: `${q.provider} · ${q.model}` },
                  { term: '最紧窗口水位', value: formatPercent(q.worst_percent) },
                  { term: '并发策略', value: q.concurrency_policy },
                  { term: '备用通道', value: q.fallback.active ? <Badge tone="warn">已启用</Badge> : <Badge tone="good">未启用</Badge> },
                ]}
              />
              <div style={{ marginTop: 12 }}>
                {(['rolling', 'weekly', 'monthly'] as const).map((kind) => {
                  const w = q.windows[kind];
                  return (
                    <div key={kind} style={{ marginBottom: 10 }}>
                      <div className="list-item-meta">
                        {kind === 'rolling' ? '5 小时窗口' : kind === 'weekly' ? '周窗口' : '月窗口'} · {w ? formatPercent(w.percent) : '无快照'}
                        {w ? ` · 重置 ${new Date(w.resets_at).toLocaleString('zh-CN')}` : ''}
                      </div>
                      <div className="progress">
                        <span style={{ width: `${Math.min((w?.percent ?? 0) * 100, 100)}%` }} />
                      </div>
                    </div>
                  );
                })}
              </div>
              <p className="field-hint">
                剩余金额与可支撑任务数由「百分比 × 月度额度 ÷ P50 单条成本」换算；当前实现未返回 `estimated` 字段。
              </p>
            </div>
            <div>
              <Field label="切换理由" hint="切换写审计；熔断触发的切换由 LLM 层自动完成">
                <input type="text" value={fallbackReason} onChange={(e) => setFallbackReason(e.target.value)} placeholder="例如：主通道 502 持续 5 分钟" />
              </Field>
              <ConfirmButton
                confirmLabel={q.fallback.active ? '确认切回主通道' : '确认切备用通道'}
                disabled={fallback.pending || !fallbackReason.trim()}
                onConfirm={async () => {
                  const okRun = await fallback.run(async () => {
                    await app.api.admin.setFallback({ enable: !q.fallback.active, reason: fallbackReason.trim() });
                    quota.reload();
                  });
                  if (okRun) setFallbackReason('');
                }}
              >
                {q.fallback.active ? '切回主通道' : '手动切备用通道'}
              </ConfirmButton>
              {fallback.error && <ErrorNote>{fallback.error}</ErrorNote>}
            </div>
          </div>
        )}
      </Card>
    </div>
  );
}
