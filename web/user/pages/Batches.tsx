import { useState } from 'react';
import { useAction, useApiQuery, useApp, useSession } from '../../shared/ui/context';
import { Badge, Card, DataTable, ErrorNote, Field, Loading, Pager } from '../../shared/ui/components';
import { formatDateTime, formatPercent } from '../../shared/ui/format';
import { RIGOR_LABELS, rigorsFor, stageLabel, type Rigor } from '../../shared/domain/labels';
import { useRoute, useSetQuery } from '../../shared/ui/router';
import type { ApiData } from '../../shared/types/contracts';

type BatchView = ApiData['GET /api/v1/batches']['items'][number];

const STAGES = ['', 'running', 'paused', 'cancelling', 'finished', 'cancelled'];

export function BatchesPage() {
  const app = useApp();
  const session = useSession();
  const route = useRoute();
  const setQuery = useSetQuery();
  const stage = route.query.get('stage') ?? '';
  const cursor = route.query.get('cursor') ?? undefined;

  const [name, setName] = useState('');
  const [rigor, setRigor] = useState<Rigor>((session.me?.default_rigor as Rigor) ?? 'full');
  const [created, setCreated] = useState<string | null>(null);
  const create = useAction();

  const batches = useApiQuery(() => app.api.batches.list({ stage: stage || undefined, cursor }), [stage, cursor]);
  const rigors = rigorsFor(session.me?.authority, session.me?.rigors);

  const submit = async (event: React.FormEvent) => {
    event.preventDefault();
    const ok = await create.run(async () => {
      const out = await app.api.batches.create({ batch_name: name.trim(), rigor });
      setCreated(out.created ? `已创建批次「${out.batch_name}」` : `批次「${out.batch_name}」已存在，已复用`);
      setName('');
      batches.reload();
    });
    if (!ok) setCreated(null);
  };

  return (
    <div className="stack">
      <div className="page-head">
        <div>
          <h1>批次与标注任务</h1>
          <p className="page-sub">一个批次对应一次作业或一份表格；批次内的每条陈述是一个标注任务。</p>
        </div>
      </div>

      <Card title="新建批次">
        <form onSubmit={submit} className="form-row" style={{ alignItems: 'end' }}>
          <Field label="批次名称">
            <input type="text" value={name} onChange={(e) => setName(e.target.value)} placeholder="例如：10 月新闻核查" required />
          </Field>
          <Field label="严谨档" hint={rigors.includes('lite') ? '简洁档仅共建者可用' : undefined}>
            <select value={rigor} onChange={(e) => setRigor(e.target.value as Rigor)}>
              {rigors.map((r) => (
                <option key={r} value={r}>
                  {RIGOR_LABELS[r]}（{r}）
                </option>
              ))}
            </select>
          </Field>
          <div className="field">
            <button className="btn" type="submit" disabled={create.pending || !name.trim()}>
              {create.pending ? '创建中…' : '创建批次'}
            </button>
          </div>
        </form>
        {created && <p className="muted">{created}</p>}
        {create.error && <ErrorNote>{create.error}</ErrorNote>}
      </Card>

      <Card
        title="批次列表"
        actions={
          <label className="inline-actions">
            <span className="muted">阶段</span>
            <select value={stage} onChange={(e) => setQuery({ stage: e.target.value, cursor: null })} style={{ width: 140 }}>
              {STAGES.map((s) => (
                <option key={s || 'all'} value={s}>
                  {s ? stageLabel(s) : '全部'}
                </option>
              ))}
            </select>
          </label>
        }
      >
        {batches.loading && <Loading />}
        {batches.error && <ErrorNote>{batches.error}</ErrorNote>}
        {batches.data && (
          <>
            <DataTable<BatchView>
              rows={batches.data.items}
              getKey={(row) => row.batch_id}
              empty="还没有批次，先创建一个。"
              columns={[
                {
                  key: 'name',
                  title: '批次',
                  render: (row) => (
                    <div>
                      <a href={`#/batches/${encodeURIComponent(row.batch_id)}`}>{row.batch_name}</a>
                      <div className="list-item-meta mono">{row.batch_id}</div>
                    </div>
                  ),
                },
                { key: 'stage', title: '阶段', render: (row) => <Badge tone={row.stage === 'running' ? 'signal' : row.stage === 'paused' ? 'warn' : 'neutral'}>{stageLabel(row.stage)}</Badge> },
                { key: 'rigor', title: '档位', render: (row) => RIGOR_LABELS[row.rigor as Rigor] ?? row.rigor },
                { key: 'progress', title: '进度', numeric: true, render: (row) => formatPercent(row.progress) },
                { key: 'counts', title: '待处理 / 已完成 / 失败', numeric: true, render: (row) => `${row.counts.confirm} / ${row.counts.finish} / ${row.counts.failed}` },
                { key: 'today', title: '今日提交', numeric: true, render: (row) => row.submitted_today },
                { key: 'created', title: '创建时间', render: (row) => <span className="nowrap">{formatDateTime(row.created_at)}</span> },
              ]}
            />
            <Pager
              hasMore={Boolean(batches.data.next_cursor)}
              busy={batches.loading}
              onMore={() => setQuery({ cursor: batches.data?.next_cursor })}
              onReset={() => setQuery({ cursor: null })}
            />
          </>
        )}
      </Card>
    </div>
  );
}
