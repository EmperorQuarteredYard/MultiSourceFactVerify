import { Badge, Card, DataTable, ErrorNote, Loading, Pager } from '../../shared/ui/components';
import { formatDateTime } from '../../shared/ui/format';
import { useApiQuery, useApp } from '../../shared/ui/context';
import { useRoute, useSetQuery } from '../../shared/ui/router';
import type { ApiData } from '../../shared/types/contracts';

type AuditRow = ApiData['GET /admin/v1/audit']['items'][number];
type Draft = { detail?: unknown };

export function AuditPage() {
  const app = useApp();
  const route = useRoute();
  const setQuery = useSetQuery();
  const action = route.query.get('action') ?? '';
  const actorId = route.query.get('actor_id') ?? '';
  const cursor = Number(route.query.get('cursor')) || undefined;
  const audits = useApiQuery(
    () => app.api.admin.audit({ action: action || undefined, actor_id: actorId || undefined, cursor }),
    [action, actorId, cursor],
  );

  return (
    <div className="stack">
      <div className="page-head">
        <div>
          <h1>审计</h1>
          <p className="page-sub">全部治理操作入 audit_logs：操作人、动作、对象、变更前后、时间与来源 IP 哈希。</p>
        </div>
      </div>

      <Card title="筛选">
        <div className="form-row">
          <label className="field">
            <span className="field-label">动作</span>
            <input
              type="text"
              defaultValue={action}
              placeholder="如 credits_grant，回车筛选"
              onKeyDown={(e) => {
                if (e.key === 'Enter') setQuery({ action: (e.target as HTMLInputElement).value, cursor: null });
              }}
            />
          </label>
          <label className="field">
            <span className="field-label">操作人 actor_id</span>
            <input
              type="text"
              defaultValue={actorId}
              placeholder="u_…，回车筛选"
              onKeyDown={(e) => {
                if (e.key === 'Enter') setQuery({ actor_id: (e.target as HTMLInputElement).value, cursor: null });
              }}
            />
          </label>
        </div>
      </Card>

      <Card title="操作记录">
        {audits.loading && <Loading />}
        {audits.error && <ErrorNote>{audits.error}</ErrorNote>}
        {audits.data && (
          <>
            <DataTable<AuditRow>
              rows={audits.data.items}
              getKey={(row) => String(row.id)}
              empty="没有审计记录。"
              columns={[
                { key: 'id', title: '#', numeric: true, render: (row) => row.id },
                { key: 'actor', title: '操作人', render: (row) => <span className="mono">{row.actor_type}:{row.actor_id}</span> },
                { key: 'action', title: '动作', render: (row) => <Badge tone="signal">{row.action}</Badge> },
                { key: 'target', title: '对象', render: (row) => <span className="mono">{row.target}</span> },
                { key: 'ip', title: 'IP 哈希', render: (row) => <span className="mono">{row.ip_hash ?? '—'}</span> },
                { key: 'time', title: '时间', render: (row) => <span className="nowrap">{formatDateTime(row.created_at)}</span> },
                {
                  key: 'detail',
                  title: '变更内容',
                  render: (row) => {
                    const detail = (row as AuditRow & Draft).detail;
                    return <span className="mono" style={{ fontSize: 12 }}>{detail ? JSON.stringify(detail) : '—'}</span>;
                  },
                },
              ]}
            />
            <Pager
              hasMore={Boolean(audits.data.next_cursor)}
              busy={audits.loading}
              onMore={() => setQuery({ cursor: audits.data?.next_cursor ?? undefined })}
              onReset={() => setQuery({ cursor: null })}
            />
          </>
        )}
      </Card>
    </div>
  );
}
