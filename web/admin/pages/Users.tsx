import { DataTable, Card, ErrorNote, Loading, Pager, Badge } from '../../shared/ui/components';
import { formatDateTime } from '../../shared/ui/format';
import { useApiQuery, useApp } from '../../shared/ui/context';
import { useRoute, useSetQuery } from '../../shared/ui/router';
import type { ApiData } from '../../shared/types/contracts';

type UserRow = ApiData['GET /admin/v1/users']['items'][number];

const AUTHORITIES = ['', 'basic', 'cobuilder'];
const ROLES = ['', 'user', 'admin'];
const STATUSES = ['', 'active', 'suspended'];

export function UsersPage() {
  const app = useApp();
  const route = useRoute();
  const setQuery = useSetQuery();
  const q = route.query.get('q') ?? '';
  const authority = route.query.get('authority') ?? '';
  const role = route.query.get('role') ?? '';
  const status = route.query.get('status') ?? '';
  const cursor = Number(route.query.get('cursor')) || undefined;

  const users = useApiQuery(
    () => app.api.admin.users({ q: q || undefined, authority: authority || undefined, role: role || undefined, status: status || undefined, cursor }),
    [q, authority, role, status, cursor],
  );

  return (
    <div className="stack">
      <div className="page-head">
        <div>
          <h1>用户</h1>
          <p className="page-sub">邮箱按服务端掩码展示；封禁会撤销全部 refresh 家族并禁用 Key，授予管理员需二次确认。</p>
        </div>
      </div>

      <Card title="筛选">
        <div className="form-row">
          <label className="field">
            <span className="field-label">邮箱或 user_id</span>
            <input
              type="text"
              defaultValue={q}
              placeholder="输入后回车"
              onKeyDown={(e) => {
                if (e.key === 'Enter') setQuery({ q: (e.target as HTMLInputElement).value, cursor: null });
              }}
            />
          </label>
          <label className="field">
            <span className="field-label">等级</span>
            <select value={authority} onChange={(e) => setQuery({ authority: e.target.value, cursor: null })}>
              {AUTHORITIES.map((v) => (
                <option key={v || 'all'} value={v}>
                  {v || '全部'}
                </option>
              ))}
            </select>
          </label>
          <label className="field">
            <span className="field-label">角色</span>
            <select value={role} onChange={(e) => setQuery({ role: e.target.value, cursor: null })}>
              {ROLES.map((v) => (
                <option key={v || 'all'} value={v}>
                  {v || '全部'}
                </option>
              ))}
            </select>
          </label>
          <label className="field">
            <span className="field-label">状态</span>
            <select value={status} onChange={(e) => setQuery({ status: e.target.value, cursor: null })}>
              {STATUSES.map((v) => (
                <option key={v || 'all'} value={v}>
                  {v || '全部'}
                </option>
              ))}
            </select>
          </label>
        </div>
      </Card>

      <Card title="用户列表">
        {users.loading && <Loading />}
        {users.error && <ErrorNote>{users.error}</ErrorNote>}
        {users.data && (
          <>
            <DataTable<UserRow>
              rows={users.data.items}
              getKey={(row) => row.user_id}
              empty="没有匹配的用户。"
              columns={[
                {
                  key: 'email',
                  title: '邮箱',
                  render: (row) => <a href={`#/users/${encodeURIComponent(row.user_id)}`}>{row.email}</a>,
                },
                { key: 'authority', title: '等级', render: (row) => <Badge tone={row.authority === 'cobuilder' ? 'signal' : 'neutral'}>{row.authority}</Badge> },
                { key: 'role', title: '角色', render: (row) => (row.role === 'admin' ? <Badge tone="warn">admin</Badge> : row.role) },
                {
                  key: 'status',
                  title: '状态',
                  render: (row) => <Badge tone={row.status === 'active' ? 'good' : 'bad'}>{row.status}</Badge>,
                },
                { key: 'balance', title: '余额', numeric: true, render: (row) => row.credit_balance },
                { key: 'keys', title: 'Key', numeric: true, render: (row) => row.keys },
                { key: 'created', title: '注册时间', render: (row) => <span className="nowrap">{formatDateTime(row.created_at)}</span> },
              ]}
            />
            <Pager
              hasMore={Boolean(users.data.next_cursor)}
              busy={users.loading}
              onMore={() => setQuery({ cursor: users.data?.next_cursor ?? undefined })}
              onReset={() => setQuery({ cursor: null })}
            />
          </>
        )}
      </Card>
    </div>
  );
}
