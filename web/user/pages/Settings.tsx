import { useState } from 'react';
import { useAction, useApiQuery, useApp, useSession } from '../../shared/ui/context';
import { Badge, Banner, Card, ConfirmButton, DefinitionList, ErrorNote, Field } from '../../shared/ui/components';
import { formatDateTime } from '../../shared/ui/format';
import { RIGOR_LABELS, rigorsFor, type Rigor } from '../../shared/domain/labels';
import { navigate } from '../../shared/ui/router';

export function SettingsPage() {
  const app = useApp();
  const session = useSession();
  const me = session.me;

  const [rigor, setRigor] = useState<Rigor>((me?.default_rigor as Rigor) ?? 'full');
  const [warn, setWarn] = useState('');
  const [alert, setAlert] = useState(true);
  const [invite, setInvite] = useState('');
  const [upgradeNote, setUpgradeNote] = useState<string | null>(null);
  const [oldPassword, setOldPassword] = useState('');
  const [newPassword, setNewPassword] = useState('');

  const prefs = useAction();
  const upgrade = useAction();
  const password = useAction();
  const remove = useAction();
  const rigors = rigorsFor(me?.authority, me?.rigors);

  return (
    <div className="stack">
      <div className="page-head">
        <div>
          <h1>设置</h1>
          <p className="page-sub">默认档位、低额度提醒、邀请码升级与密码。阈值计算与级别判定都在服务端完成。</p>
        </div>
      </div>

      <div className="split">
        <div className="stack">
          <Card title="偏好">
            <form
              onSubmit={(e) => {
                e.preventDefault();
                prefs.run(async () => {
                  const out = await app.api.me.preferences({
                    default_rigor: rigor,
                    low_credit_warn_absolute: warn === '' ? null : Number(warn),
                    low_credit_alert_enabled: alert,
                  });
                  if (me) app.session.setMe({ ...me, default_rigor: out.default_rigor });
                  setAlert(out.low_credit_alert_enabled);
                });
              }}
            >
              <Field label="默认严谨档" hint={rigors.includes('lite') ? '' : '简洁档仅共建者可用'}>
                <select value={rigor} onChange={(e) => setRigor(e.target.value as Rigor)}>
                  {rigors.map((r) => (
                    <option key={r} value={r}>
                      {RIGOR_LABELS[r]}（{r}）
                    </option>
                  ))}
                </select>
              </Field>
              <Field label="低额度提醒阈值" hint="留空表示跟随系统计算（近 30 天日均消费 × 3 与 50 取大者）">
                <input type="number" min={0} step={1} value={warn} onChange={(e) => setWarn(e.target.value)} placeholder="例如 80" />
              </Field>
              <label className="checkbox" style={{ marginBottom: 12 }}>
                <input type="checkbox" checked={alert} onChange={(e) => setAlert(e.target.checked)} />
                开启低额度提醒（预警不阻断批次运行）
              </label>
              {prefs.error && <ErrorNote>{prefs.error}</ErrorNote>}
              <button type="submit" className="btn" disabled={prefs.pending}>
                {prefs.pending ? '保存中…' : '保存偏好'}
              </button>
            </form>
          </Card>

          <Card title="邀请码升级">
            {me?.authority === 'cobuilder' ? (
              <p className="muted" style={{ marginTop: 0 }}>
                你已是共建者，包含简洁档在内的全部档位都可用。
              </p>
            ) : (
              <form
                className="form-row"
                style={{ alignItems: 'end' }}
                onSubmit={(e) => {
                  e.preventDefault();
                  upgrade.run(async () => {
                    const out = await app.api.me.inviteUpgrade(invite.trim());
                    setUpgradeNote(`升级成功：等级 ${out.authority}，可用档位 ${out.rigors.join(' / ')}`);
                    setInvite('');
                    const fresh = await app.api.me.get();
                    app.session.setMe(fresh);
                  });
                }}
              >
                <Field label="邀请码" hint="升级后已有 Key 无需重建，立即生效">
                  <input type="text" value={invite} onChange={(e) => setInvite(e.target.value)} required />
                </Field>
                <div className="field">
                  <button className="btn" type="submit" disabled={upgrade.pending || !invite.trim()}>
                    升级为共建者
                  </button>
                </div>
              </form>
            )}
            {upgrade.error && <ErrorNote>{upgrade.error}</ErrorNote>}
            {upgradeNote && <Banner kind="info">{upgradeNote}</Banner>}
          </Card>

          <Card title="修改密码">
            <form
              onSubmit={(e) => {
                e.preventDefault();
                password.run(async () => {
                  await app.api.auth.changePassword(oldPassword, newPassword);
                  app.session.clear();
                  navigate('/');
                });
              }}
            >
              <div className="form-row">
                <Field label="旧密码">
                  <input type="password" autoComplete="current-password" value={oldPassword} onChange={(e) => setOldPassword(e.target.value)} required />
                </Field>
                <Field label="新密码" hint="修改后所有登录会话失效，需要重新登录">
                  <input type="password" autoComplete="new-password" value={newPassword} onChange={(e) => setNewPassword(e.target.value)} required />
                </Field>
              </div>
              {password.error && <ErrorNote>{password.error}</ErrorNote>}
              <button type="submit" className="btn" disabled={password.pending || !oldPassword || !newPassword}>
                {password.pending ? '修改中…' : '修改密码'}
              </button>
            </form>
          </Card>
        </div>

        <div className="stack">
          <Card title="账号信息">
            <DefinitionList
              items={[
                { term: '邮箱', value: me?.email ?? '—' },
                { term: '等级', value: <Badge tone={me?.authority === 'cobuilder' ? 'signal' : 'neutral'}>{me?.authority ?? '—'}</Badge> },
                { term: '注册方式', value: me?.registered_via === 'invite' ? '邀请码' : me?.registered_via === 'public' ? '公开注册' : '—' },
                { term: '默认档位', value: RIGOR_LABELS[(me?.default_rigor as Rigor) ?? 'full'] ?? '—' },
                { term: '注册时间', value: formatDateTime(me?.created_at) },
                { term: '升级时间', value: me?.upgraded_at ? formatDateTime(me.upgraded_at) : '—' },
              ]}
            />
          </Card>

          <Card title="运行模式">
            <p className="muted" style={{ marginTop: 0 }}>
              {app.mode === 'demo'
                ? '当前是演示模式：数据保存在页面内存，刷新后重置。'
                : `当前连真实后端：${app.baseUrl || '同源'}。`}
            </p>
            <p className="field-hint">
              生产构建默认连接真实后端；需要演示时在地址后加 <span className="mono">?api=demo</span>。
              开发环境可用 <span className="mono">?api=live&amp;apiBase=http://127.0.0.1:18080</span>。
            </p>
          </Card>

          <Card title="注销账号">
            <p className="muted" style={{ marginTop: 0 }}>
              注销后账号立即不可登录，全部令牌与 API Key 立即失效；业务数据在 30 天后清理。
              已结算的积分流水与审计记录按对账需要保留。
            </p>
            <ConfirmButton
              confirmLabel="确认注销"
              disabled={remove.pending}
              onConfirm={async () => {
                await remove.run(async () => {
                  await app.api.me.deleteAccount();
                  app.session.clear();
                  navigate('/');
                });
              }}
            >
              注销账号
            </ConfirmButton>
            {remove.error && <ErrorNote>{remove.error}</ErrorNote>}
          </Card>
        </div>
      </div>
    </div>
  );
}

// 供测试与其他页面复用的读取入口，避免直接依赖 useApiQuery 的泛型。
export function useMe() {
  const app = useApp();
  return useApiQuery(() => app.api.me.get(), []);
}
