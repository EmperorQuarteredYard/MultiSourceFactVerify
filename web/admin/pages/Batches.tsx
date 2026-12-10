import { Badge, Card, DataTable, ErrorNote, Loading, Pager } from '../../shared/ui/components';
import { formatDateTime } from '../../shared/ui/format';
import { stageLabel } from '../../shared/domain/labels';
import { useApiQuery, useApp } from '../../shared/ui/context';
import { useRoute, useSetQuery } from '../../shared/ui/router';
import type { ApiData } from '../../shared/types/contracts';

type BatchRow = ApiData['GET /admin/v1/batches']['items'][number];

const STAGES = ['', 'running', 'paused', 'cancelling', 'finished', 'cancelled'];

export function BatchesPage() {
  const app = useApp();
  const route = useRoute();
  const setQuery = useSetQuery();
  const stage = route.query.get('stage') ?? '';
  const cursor = Number(route.query.get('cursor')) || undefined;
  const batches = useApiQuery(() => app.api.admin.batches({ stage: stage || undefined, cursor }), [stage, cursor]);

  return (
    <div className="stack">
      <div className="page-head">
        <div>
          <h1>批次</h1>
          <p className="page-sub">跨用户批次列表；按用户筛选可按 owner_id 查（当前实现只支持内部 user_id）。</p>
        </div>
        <label className="inline-actions">
          <span className="muted">阶段</span>
          <select value={stage} onChange={(e) => setQuery({ stage: e.target.value, cursor: null })} style={{ width: 140 }}>
            {STAGES.map((v) => (
              <option key={v || 'all'} value={v}>
                {v ? stageLabel(v) : '全部'}
              </option>
            ))}
          </select>
        </label>
      </div>

      <Card title="批次列表">
        {batches.loading && <Loading />}
        {batches.error && <ErrorNote>{batches.error}</ErrorNote>}
        {batches.data && (
          <>
            <DataTable<BatchRow>
              rows={batches.data.items}
              getKey={(row) => row.batch_id}
              empty="没有批次。"
              columns={[
                { key: 'name', title: '批次', render: (row) => <div><span>{row.batch_name}</span><div className="list-item-meta mono">{row.batch_id}</div></div> },
                { key: 'stage', title: '阶段', render: (row) => <Badge tone={row.stage === 'running' ? 'signal' : row.stage === 'paused' ? 'warn' : 'neutral'}>{stageLabel(row.stage)}</Badge> },
                { key: 'rigor', title: '档位', render: (row) => row.rigor },
                { key: 'owner', title: '用户', render: (row) => <span className="mono">{row.owner_id}</span> },
                { key: 'tasks', title: '任务数', numeric: true, render: (row) => row.total_tasks },
                { key: 'created', title: '创建时间', render: (row) => <span className="nowrap">{formatDateTime(row.created_at)}</span> },
              ]}
            />
            <Pager
              hasMore={Boolean((batches.data as { next_cursor?: number | null }).next_cursor)}
              busy={batches.loading}
              onMore={() => setQuery({ cursor: (batches.data as { next_cursor?: number | null }).next_cursor ?? undefined })}
              onReset={() => setQuery({ cursor: null })}
            />
          </>
        )}
      </Card>
    </div>
  );
}
