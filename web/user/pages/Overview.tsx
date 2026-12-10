import type { QueryResult } from '../../shared/ui/context';
import { useApp, useApiQuery, useSession } from '../../shared/ui/context';
import { Badge, Card, ErrorNote, Loading, Stat } from '../../shared/ui/components';
import { formatDateTime, formatPercent } from '../../shared/ui/format';
import { LOW_LEVEL_LABELS, RIGOR_LABELS, stageLabel, type Rigor } from '../../shared/domain/labels';
import type { ApiData } from '../../shared/types/contracts';

type Balance = ApiData['GET /api/v1/credits/balance'];

export function OverviewPage({ balance }: { balance: QueryResult<Balance | null> }) {
  const app = useApp();
  const session = useSession();
  const batches = useApiQuery(() => app.api.batches.list({ limit: 5 }), []);

  return (
    <div className="stack">
      <div className="page-head">
        <div>
          <h1>概览</h1>
          <p className="page-sub">余额、额度级别与最近批次进度。作业流程在拓展端，这里只做账户与资源管理。</p>
        </div>
        <div className="inline-actions">
          <a className="btn" href="#/batches">
            新建批次
          </a>
          <a className="btn btn-ghost" href="#/keys">
            创建 Key
          </a>
        </div>
      </div>

      <div className="stat-row">
        <Stat label="积分余额" value={balance.data?.balance ?? session.me?.credit_balance ?? '—'} hint="1 元 = 10 积分" />
        <Stat
          label="可完成标注任务"
          value={balance.data?.estimated_remaining_tasks ?? '—'}
          hint={`按 ${RIGOR_LABELS[(session.me?.default_rigor ?? 'full') as Rigor] ?? '严谨'} 档单价折算`}
        />
        <Stat
          label="额度级别"
          value={LOW_LEVEL_LABELS[balance.data?.low_level ?? 'none'] ?? '正常'}
          hint={balance.data?.thresholds.warn ? `提醒阈值 ${balance.data.thresholds.warn} 积分` : '未启用提醒'}
        />
      </div>

      <Card title="最近批次" actions={<a href="#/batches">全部批次</a>}>
        {batches.loading && <Loading />}
        {batches.error && <ErrorNote>{batches.error}</ErrorNote>}
        {batches.data && batches.data.items.length === 0 && (
          <p className="muted">还没有批次。创建一个批次并批量入库陈述后，就会在这里看到进度。</p>
        )}
        {batches.data && batches.data.items.length > 0 && (
          <div className="list">
            {batches.data.items.map((batch) => (
              <div className="list-item" key={batch.batch_id}>
                <div className="list-item-main">
                  <div className="list-item-title">
                    <a href={`#/batches/${encodeURIComponent(batch.batch_id)}`}>{batch.batch_name}</a>
                    <Badge tone={batch.stage === 'running' ? 'signal' : batch.stage === 'paused' ? 'warn' : 'neutral'}>
                      {stageLabel(batch.stage)}
                    </Badge>
                    <Badge tone="muted">{RIGOR_LABELS[batch.rigor as Rigor] ?? batch.rigor}</Badge>
                  </div>
                  <div className="list-item-meta">
                    {batch.counts.total} 条 · 待处理 {batch.counts.confirm} · 已完成 {batch.counts.finish} · 失败 {batch.counts.failed} · 创建于{' '}
                    {formatDateTime(batch.created_at)}
                  </div>
                  <div className="progress" aria-label={`完成 ${formatPercent(batch.progress)}`}>
                    <span style={{ width: formatPercent(Math.min(batch.progress, 1), 0) }} />
                  </div>
                </div>
                <span className="muted nowrap">{formatPercent(batch.progress)}</span>
              </div>
            ))}
          </div>
        )}
      </Card>

      <div className="grid-2">
        <Card title="下一步可以做什么">
          <ol className="prose-list">
            <li>在「API Key」创建一把 Key，填入浏览器拓展端（完整 Key 只展示一次）。</li>
            <li>在「批次与标注任务」建批次，把陈述批量入库。</li>
            <li>批次跑完后逐条确认，编辑结果，或删除回退到上一版本。</li>
          </ol>
        </Card>
        <Card title="计费口径">
          <p className="muted" style={{ marginTop: 0 }}>
            按标注任务计费：成功才扣费，失败不计费，重试不计费（有次数上限），重新核查按新任务计费。
            工具与模型成本只用于平台观测，不参与你的扣费。
          </p>
          <a href="#/manual">查看使用手册</a>
        </Card>
      </div>
    </div>
  );
}
