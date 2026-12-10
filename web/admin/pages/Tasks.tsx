import { Badge, Card, DataTable, ErrorNote, Loading, Pager, Stamp } from '../../shared/ui/components';
import { formatDateTime } from '../../shared/ui/format';
import { adoptionLabel, statusLabel } from '../../shared/domain/labels';
import { useApiQuery, useApp } from '../../shared/ui/context';
import { useRoute, useSetQuery } from '../../shared/ui/router';
import type { ApiData } from '../../shared/types/contracts';

type TaskRow = ApiData['GET /admin/v1/tasks']['items'][number];

const STATUSES = [
  '', 'verify_queued', 'verify_processing', 'verify_ready', 'verify_failed', 'verify_blocked',
  'confirm_queued', 'confirm_processing', 'confirm_retry', 'finish', 'ignore',
];
const ADOPTIONS = ['', 'adopt', 'rewrite', 'undetermined', 'no_need', 'ambiguous'];

export function TasksPage() {
  const app = useApp();
  const route = useRoute();
  const setQuery = useSetQuery();
  const batchId = route.query.get('batch_id') ?? '';
  const status = route.query.get('status') ?? '';
  const adoption = route.query.get('adoption_status') ?? '';
  const exhausted = route.query.get('budget_exhausted') ?? '';
  const domain = route.query.get('domain') ?? '';
  const cursor = Number(route.query.get('cursor')) || undefined;

  const tasks = useApiQuery(
    () =>
      app.api.admin.tasks({
        batch_id: batchId || undefined,
        status: status || undefined,
        adoption_status: adoption || undefined,
        domain: domain || undefined,
        budget_exhausted: exhausted === '' ? undefined : exhausted === 'true',
        cursor,
      }),
    [batchId, status, adoption, exhausted, domain, cursor],
  );

  return (
    <div className="stack">
      <div className="page-head">
        <div>
          <h1>标注任务</h1>
          <p className="page-sub">跨用户全量视图，可按批次、状态、采纳情况、域名与是否预算触顶筛选；任务详情是最小归因单元。</p>
        </div>
      </div>

      <Card title="筛选">
        <div className="form-row">
          <label className="field">
            <span className="field-label">批次 id</span>
            <input
              type="text"
              defaultValue={batchId}
              placeholder="输入后回车"
              onKeyDown={(e) => {
                if (e.key === 'Enter') setQuery({ batch_id: (e.target as HTMLInputElement).value, cursor: null });
              }}
            />
          </label>
          <label className="field">
            <span className="field-label">内部状态</span>
            <select value={status} onChange={(e) => setQuery({ status: e.target.value, cursor: null })}>
              {STATUSES.map((v) => (
                <option key={v || 'all'} value={v}>
                  {v ? statusLabel(v) : '全部'}
                </option>
              ))}
            </select>
          </label>
          <label className="field">
            <span className="field-label">采纳情况</span>
            <select value={adoption} onChange={(e) => setQuery({ adoption_status: e.target.value, cursor: null })}>
              {ADOPTIONS.map((v) => (
                <option key={v || 'all'} value={v}>
                  {v ? adoptionLabel(v) : '全部'}
                </option>
              ))}
            </select>
          </label>
          <label className="field">
            <span className="field-label">预算触顶</span>
            <select value={exhausted} onChange={(e) => setQuery({ budget_exhausted: e.target.value, cursor: null })}>
              <option value="">全部</option>
              <option value="true">是</option>
              <option value="false">否</option>
            </select>
          </label>
          <label className="field">
            <span className="field-label">域名</span>
            <input
              type="text"
              defaultValue={domain}
              placeholder="example.gov.cn"
              onKeyDown={(e) => {
                if (e.key === 'Enter') setQuery({ domain: (e.target as HTMLInputElement).value, cursor: null });
              }}
            />
          </label>
        </div>
      </Card>

      <Card title="任务列表">
        {tasks.loading && <Loading />}
        {tasks.error && <ErrorNote>{tasks.error}</ErrorNote>}
        {tasks.data && (
          <>
            <DataTable<TaskRow>
              rows={tasks.data.items}
              getKey={(row) => row.task_id}
              empty="没有匹配的标注任务。"
              columns={[
                { key: 'fact', title: '任务', render: (row) => <a href={`#/tasks/${encodeURIComponent(row.task_id)}`} className="mono">{row.fact_id}</a> },
                { key: 'batch', title: '批次', render: (row) => row.batch_id },
                { key: 'owner', title: '用户', render: (row) => <span className="mono">{row.owner_id}</span> },
                { key: 'status', title: '状态', render: (row) => <Badge tone={row.status === 'finish' ? 'good' : row.status === 'verify_failed' ? 'bad' : 'neutral'}>{statusLabel(row.status)}</Badge> },
                { key: 'adoption', title: '结论', render: (row) => <Stamp tone={row.adoption_status === 'adopt' ? 'good' : row.adoption_status === 'rewrite' ? 'warn' : 'muted'}>{adoptionLabel(row.adoption_status)}</Stamp> },
                { key: 'budget', title: '触顶', render: (row) => (row.budget_exhausted ? <Badge tone="bad">是</Badge> : '否') },
                { key: 'updated', title: '更新时间', render: (row) => <span className="nowrap">{formatDateTime(row.updated_at)}</span> },
              ]}
            />
            <Pager
              hasMore={Boolean(tasks.data.next_cursor)}
              busy={tasks.loading}
              onMore={() => setQuery({ cursor: tasks.data?.next_cursor ?? undefined })}
              onReset={() => setQuery({ cursor: null })}
            />
          </>
        )}
      </Card>
    </div>
  );
}
