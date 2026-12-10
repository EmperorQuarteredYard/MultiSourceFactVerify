import { useState } from 'react';
import { useAction, useApiQuery, useApp } from '../../shared/ui/context';
import { Badge, Banner, Card, ConfirmButton, DataTable, ErrorNote, Field, Loading } from '../../shared/ui/components';
import { formatDateTime } from '../../shared/ui/format';
import { useRoute, useSetQuery } from '../../shared/ui/router';
import type { ApiData } from '../../shared/types/contracts';

type InviteRow = ApiData['GET /admin/v1/invite-codes']['items'][number];
type RiskRow = ApiData['GET /admin/v1/signup-risk-events']['items'][number];

export function SignupPage() {
  const app = useApp();
  const route = useRoute();
  const setQuery = useSetQuery();
  const inviteStatus = route.query.get('status') ?? '';
  const riskResult = route.query.get('result') ?? '';

  const policy = useApiQuery(() => app.api.admin.signupPolicy(), []);
  const invites = useApiQuery(() => app.api.admin.inviteCodes({ status: inviteStatus || undefined }), [inviteStatus]);
  const risks = useApiQuery(() => app.api.admin.riskEvents({ result: riskResult || undefined }), [riskResult]);

  const [count, setCount] = useState(5);
  const [maxUses, setMaxUses] = useState(1);
  const [note, setNote] = useState('');
  const [created, setCreated] = useState<string[]>([]);
  const [reason, setReason] = useState('');
  const create = useAction();
  const disable = useAction();
  const toggle = useAction();

  return (
    <div className="stack">
      <div className="page-head">
        <div>
          <h1>注册治理</h1>
          <p className="page-sub">邀请码与公开注册开关；切换开关需二次确认并写审计。被拒的风控记录不物理删除。</p>
        </div>
      </div>

      <Card title="公开注册开关">
        {policy.loading && <Loading />}
        {policy.error && <ErrorNote>{policy.error}</ErrorNote>}
        {policy.data && (
          <>
            <Banner kind={policy.data.public_signup_enabled ? 'info' : 'warn'}>
              当前：{policy.data.public_signup_enabled ? '公开注册已开启（邀请码可选）' : '仅邀请码注册'}
            </Banner>
            <div className="form-row" style={{ marginTop: 12, alignItems: 'end' }}>
              <Field label="变更理由" hint="写审计，必填">
                <input type="text" value={reason} onChange={(e) => setReason(e.target.value)} placeholder="例如：冷启动结束" />
              </Field>
              <div className="field">
                <ConfirmButton
                  confirmLabel={policy.data.public_signup_enabled ? '确认关闭公开注册' : '确认开启公开注册'}
                  disabled={toggle.pending || !reason.trim()}
                  onConfirm={async () => {
                    await toggle.run(async () => {
                      await app.api.admin.patchSignupPolicy({
                        public_signup_enabled: !policy.data!.public_signup_enabled,
                        reason: reason.trim(),
                      });
                      setReason('');
                      policy.reload();
                    });
                  }}
                >
                  {policy.data.public_signup_enabled ? '关闭公开注册' : '开启公开注册'}
                </ConfirmButton>
              </div>
            </div>
            {toggle.error && <ErrorNote>{toggle.error}</ErrorNote>}
            <p className="field-hint">当前实现未返回切换前后 7 天的注册量与拦截率。</p>
          </>
        )}
      </Card>

      <Card title="创建邀请码">
        <form
          className="form-row"
          style={{ alignItems: 'end' }}
          onSubmit={(e) => {
            e.preventDefault();
            create.run(async () => {
              const out = await app.api.admin.createInvites({ count, max_uses: maxUses, note: note.trim() });
              setCreated(out.codes);
              setNote('');
              invites.reload();
            });
          }}
        >
          <Field label="数量" hint="1–100">
            <input type="number" min={1} max={100} value={count} onChange={(e) => setCount(Number(e.target.value))} />
          </Field>
          <Field label="每次可用次数">
            <input type="number" min={1} value={maxUses} onChange={(e) => setMaxUses(Number(e.target.value))} />
          </Field>
          <Field label="备注">
            <input type="text" value={note} onChange={(e) => setNote(e.target.value)} />
          </Field>
          <div className="field">
            <button type="submit" className="btn" disabled={create.pending}>
              生成
            </button>
          </div>
        </form>
        {create.error && <ErrorNote>{create.error}</ErrorNote>}
        {created.length > 0 && (
          <Banner kind="info">
            新生成的邀请码：<span className="mono">{created.join('、')}</span>
          </Banner>
        )}
      </Card>

      <Card
        title="邀请码"
        actions={
          <select value={inviteStatus} onChange={(e) => setQuery({ status: e.target.value })} style={{ width: 130 }}>
            <option value="">全部状态</option>
            <option value="active">active</option>
            <option value="disabled">disabled</option>
          </select>
        }
      >
        {invites.loading && <Loading />}
        {invites.error && <ErrorNote>{invites.error}</ErrorNote>}
        {disable.error && <ErrorNote>{disable.error}</ErrorNote>}
        {invites.data && (
          <DataTable<InviteRow>
            rows={invites.data.items}
            getKey={(row) => String(row.id)}
            empty="没有邀请码。"
            columns={[
              { key: 'code', title: '邀请码', render: (row) => <span className="mono">{row.code}</span> },
              { key: 'status', title: '状态', render: (row) => <Badge tone={row.status === 'active' ? 'good' : 'muted'}>{row.status}</Badge> },
              { key: 'uses', title: '已用 / 上限', numeric: true, render: (row) => `${row.used_count} / ${row.max_uses}` },
              { key: 'expires', title: '过期', render: (row) => (row.expires_at ? formatDateTime(row.expires_at) : '—') },
              { key: 'note', title: '备注', render: (row) => row.note || '—' },
              { key: 'created', title: '创建', render: (row) => <span className="nowrap">{formatDateTime(row.created_at)}</span> },
              {
                key: 'action',
                title: '操作',
                render: (row) =>
                  row.status === 'active' ? (
                    <ConfirmButton
                      confirmLabel="确认禁用"
                      disabled={disable.pending}
                      onConfirm={async () => {
                        await disable.run(async () => {
                          await app.api.admin.disableInvite(row.id);
                          invites.reload();
                        });
                      }}
                    >
                      禁用
                    </ConfirmButton>
                  ) : (
                    '—'
                  ),
              },
            ]}
          />
        )}
      </Card>

      <Card
        title="风控事件"
        actions={
          <select value={riskResult} onChange={(e) => setQuery({ result: e.target.value })} style={{ width: 130 }}>
            <option value="">全部结果</option>
            <option value="pass">pass</option>
            <option value="challenge">challenge</option>
            <option value="reject">reject</option>
          </select>
        }
      >
        {risks.loading && <Loading />}
        {risks.error && <ErrorNote>{risks.error}</ErrorNote>}
        {risks.data && (
          <DataTable<RiskRow>
            rows={risks.data.items}
            getKey={(row) => String(row.id)}
            empty="没有风控事件。"
            columns={[
              { key: 'domain', title: '邮箱域名', render: (row) => row.email_domain },
              { key: 'result', title: '结果', render: (row) => <Badge tone={row.result === 'reject' ? 'bad' : row.result === 'challenge' ? 'warn' : 'good'}>{row.result}</Badge> },
              { key: 'reason', title: '原因', render: (row) => row.reason || '—' },
              { key: 'ip', title: 'IP 哈希', render: (row) => <span className="mono">{row.ip_hash ?? '—'}</span> },
              { key: 'time', title: '时间', render: (row) => <span className="nowrap">{formatDateTime(row.created_at)}</span> },
            ]}
          />
        )}
      </Card>
    </div>
  );
}
