import { useState } from 'react';
import { useAction, useApiQuery, useApp } from '../../shared/ui/context';
import { Badge, Card, ConfirmButton, DefinitionList, ErrorNote, Field, Loading, Stamp } from '../../shared/ui/components';
import { formatDateTime } from '../../shared/ui/format';
import { adoptionLabel } from '../../shared/domain/labels';

interface RecentBatch {
  batch_id: string;
  batch_name: string;
  stage: string;
  rigor: string;
  total_tasks: number;
  created_at: string;
}

export function UserDetailPage({ userId }: { userId: string }) {
  const app = useApp();
  const user = useApiQuery(() => app.api.admin.user(userId), [userId]);
  const patch = useAction();
  const grant = useAction();
  const [authority, setAuthority] = useState<'basic' | 'cobuilder' | ''>('');
  const [status, setStatus] = useState<'active' | 'suspended' | ''>('');
  const [role, setRole] = useState<'user' | 'admin' | ''>('');
  const [credits, setCredits] = useState(10);
  const [reason, setReason] = useState('');

  const u = user.data;

  const reload = () => user.reload();

  return (
    <div className="stack">
      <div className="page-head">
        <div>
          <a href="#/users" className="muted">
            ← 返回用户列表
          </a>
          <h1>{u?.email ?? userId}</h1>
          <p className="page-sub mono">{u?.user_id ?? userId}</p>
        </div>
        {u && (
          <div className="inline-actions">
            <Badge tone={u.authority === 'cobuilder' ? 'signal' : 'neutral'}>{u.authority}</Badge>
            <Badge tone={u.role === 'admin' ? 'warn' : 'muted'}>{u.role}</Badge>
            <Badge tone={u.status === 'active' ? 'good' : 'bad'}>{u.status}</Badge>
          </div>
        )}
      </div>

      {user.loading && <Loading />}
      {user.error && <ErrorNote>{user.error}</ErrorNote>}
      {patch.error && <ErrorNote>{patch.error}</ErrorNote>}
      {grant.error && <ErrorNote>{grant.error}</ErrorNote>}

      {u && (
        <div className="split">
          <div className="stack">
            <Card title="账号信息">
              <DefinitionList
                items={[
                  { term: '邮箱', value: u.email },
                  { term: '等级', value: u.authority },
                  { term: '角色', value: u.role },
                  { term: '状态', value: u.status },
                  { term: '默认档位', value: u.default_rigor },
                  { term: '余额', value: <strong>{u.credit_balance} 积分</strong> },
                  { term: '近 30 天消费', value: `${u.consume_30d} 积分` },
                  { term: 'Key 数', value: u.keys },
                  { term: '注册方式', value: u.registered_via },
                  { term: '注册时间', value: formatDateTime(u.created_at) },
                  { term: '升级时间', value: u.upgraded_at ? formatDateTime(u.upgraded_at) : '—' },
                  { term: '最近活跃', value: u.last_active_at ? formatDateTime(u.last_active_at) : '—' },
                ]}
              />
            </Card>

            <Card title="治理操作">
              <div className="form-row" style={{ alignItems: 'end' }}>
                <Field label="调整等级">
                  <select value={authority} onChange={(e) => setAuthority(e.target.value as typeof authority)}>
                    <option value="">保持不变</option>
                    <option value="basic">basic</option>
                    <option value="cobuilder">cobuilder</option>
                  </select>
                </Field>
                <div className="field">
                  <button
                    type="button"
                    className="btn"
                    disabled={!authority || patch.pending}
                    onClick={() =>
                      patch.run(async () => {
                        await app.api.admin.patchUser(userId, { authority: authority as 'basic' | 'cobuilder' });
                        setAuthority('');
                        reload();
                      })
                    }
                  >
                    保存等级
                  </button>
                </div>
              </div>

              <div className="sep" />

              <div className="form-row" style={{ alignItems: 'end' }}>
                <Field label="账号状态" hint="封禁会撤销全部 refresh 家族并禁用 Key">
                  <select value={status} onChange={(e) => setStatus(e.target.value as typeof status)}>
                    <option value="">保持不变</option>
                    <option value="active">active</option>
                    <option value="suspended">suspended</option>
                  </select>
                </Field>
                <div className="field">
                  <ConfirmButton
                    confirmLabel={status === 'suspended' ? '确认封禁' : '确认启用'}
                    disabled={!status || patch.pending}
                    onConfirm={async () => {
                      await patch.run(async () => {
                        await app.api.admin.patchUser(userId, { status: status as 'active' | 'suspended' });
                        setStatus('');
                        reload();
                      });
                    }}
                  >
                    应用状态
                  </ConfirmButton>
                </div>
              </div>

              <div className="sep" />

              <div className="form-row" style={{ alignItems: 'end' }}>
                <Field label="角色" hint="授予管理员需二次确认">
                  <select value={role} onChange={(e) => setRole(e.target.value as typeof role)}>
                    <option value="">保持不变</option>
                    <option value="user">user</option>
                    <option value="admin">admin</option>
                  </select>
                </Field>
                <div className="field">
                  <ConfirmButton
                    confirmLabel={role === 'admin' ? '确认授予管理员' : '确认降为普通用户'}
                    disabled={!role || patch.pending}
                    onConfirm={async () => {
                      await patch.run(async () => {
                        await app.api.admin.patchUser(userId, { role: role as 'user' | 'admin' });
                        setRole('');
                        reload();
                      });
                    }}
                  >
                    应用角色
                  </ConfirmButton>
                </div>
              </div>

              <p className="field-hint">所有治理操作写审计（actor / target / 变更内容）。</p>
            </Card>

            <Card title="赠送积分">
              <form
                className="form-row"
                style={{ alignItems: 'end' }}
                onSubmit={(e) => {
                  e.preventDefault();
                  grant.run(async () => {
                    await app.api.admin.grantCredits({ user_id: userId, credits, reason: reason.trim() });
                    setReason('');
                    reload();
                  });
                }}
              >
                <Field label="积分" hint="单次 1–10000">
                  <input type="number" min={1} max={10000} value={credits} onChange={(e) => setCredits(Number(e.target.value))} />
                </Field>
                <Field label="原因">
                  <input type="text" value={reason} onChange={(e) => setReason(e.target.value)} required />
                </Field>
                <div className="field">
                  <button type="submit" className="btn" disabled={grant.pending || !reason.trim() || credits < 1}>
                    赠送
                  </button>
                </div>
              </form>
              <p className="field-hint">写 credit_ledger（type=grant）与审计；不追溯修改已有流水。</p>
            </Card>
          </div>

          <div className="stack">
            <Card title="最近批次">
              {(u.recent_batches as RecentBatch[]).length === 0 && <p className="muted">没有批次。</p>}
              <div className="list">
                {(u.recent_batches as RecentBatch[]).map((b) => (
                  <div key={b.batch_id} className="list-item">
                    <div className="list-item-main">
                      <div className="list-item-title">
                        <span>{b.batch_name}</span>
                        <Stamp tone="muted">{b.stage}</Stamp>
                      </div>
                      <div className="list-item-meta">
                        {b.total_tasks} 条 · {b.rigor} · {formatDateTime(b.created_at)}
                      </div>
                    </div>
                  </div>
                ))}
              </div>
            </Card>

            <Card title="归因入口">
              <p className="muted" style={{ marginTop: 0 }}>
                标注任务详情是最小归因单元；按该用户的批次筛选任务，可以定位高价任务是检索失控还是模型失控。
              </p>
              <a className="btn btn-ghost" href={`#/tasks?batch_id=${encodeURIComponent((u.recent_batches as RecentBatch[])[0]?.batch_id ?? '')}`}>
                按批次查任务
              </a>
            </Card>
          </div>
        </div>
      )}
    </div>
  );
}

// 保留采纳情况映射的引用，避免管理端与用户端的标签漂移。
export const adoptionLabelRef = adoptionLabel;
