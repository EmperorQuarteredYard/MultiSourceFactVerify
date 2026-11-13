/** Account settings (05 §1.2 upgrade, §1.5 low-balance preferences). */
import { useState } from 'react';
import { useApp, errorText } from '../context';
import { Card, ErrorBanner, PageHead, RIGOR_LABEL } from '../../../shared/ui/kit';

interface Prefs {
  low_credit_notify?: boolean;
  low_credit_warn?: number | null;
  default_rigor?: string;
}

export function SettingsPage() {
  const { app, me, refreshMe, toast } = useApp();
  const prefs = (me?.preferences || {}) as Prefs;
  const [code, setCode] = useState('');
  const [notify, setNotify] = useState(prefs.low_credit_notify !== false);
  const [warn, setWarn] = useState(prefs.low_credit_warn == null ? '' : String(prefs.low_credit_warn));
  const [rigor, setRigor] = useState(prefs.default_rigor || 'full');
  const [error, setError] = useState<unknown>(null);

  async function upgrade() {
    try {
      const res = await app.client.request<{ rigors: string[] }>('POST', '/me/invite-upgrade', {
        invite_code: code.trim(),
      });
      toast(`已升级，可用档位：${res.rigors.map((r) => RIGOR_LABEL[r] || r).join(' / ')}`, 'ok');
      await refreshMe();
    } catch (err) {
      setError(err);
      toast(errorText(err), 'error');
    }
  }

  async function savePrefs() {
    // Field names follow the server DTO; unknown keys are rejected (decodeJSON
    // disallows them), so only changed fields are sent.
    const body: Record<string, unknown> = { low_credit_notify: notify, default_rigor: rigor };
    if (warn !== '') body.low_credit_warn = Number(warn);
    try {
      const merged = await app.client.request<Prefs>('PATCH', '/me/preferences', body);
      toast(`已保存：提醒阈值 ${merged.low_credit_warn}，默认档位 ${RIGOR_LABEL[merged.default_rigor || ''] || merged.default_rigor}`, 'ok');
      await refreshMe();
    } catch (err) {
      setError(err);
      toast(errorText(err), 'error');
    }
  }

  return (
    <>
      <PageHead title="账号设置" sub="邀请码升级与低额度预警" />
      <ErrorBanner error={error} />
      <Card title="账号">
        <div className="grid cols-2">
          <div>
            <div className="small muted">User ID</div>
            <div className="mono">{me?.user_id || '—'}</div>
          </div>
          <div>
            <div className="small muted">等级</div>
            <div>{me?.authority === 'cobuilder' ? '共建者（可用简洁档）' : '基础账号（不可用简洁档）'}</div>
          </div>
          <div>
            <div className="small muted">注册方式</div>
            <div>{me?.registered_via === 'invite' ? '邀请码' : '公开注册'}</div>
          </div>
          <div>
            <div className="small muted">可用档位</div>
            <div>{(me?.rigors || []).map((r) => RIGOR_LABEL[r] || r).join(' / ') || '—'}</div>
          </div>
        </div>
      </Card>

      <Card title="邀请码升级">
        <p className="small muted">基础账号填入有效邀请码后升级为共建者，已有的 key 不需要重建（05 §1.2）。</p>
        <div className="row">
          <input type="text" value={code} onChange={(e) => setCode(e.target.value)} placeholder="INV-DEMO" />
          <button className="primary" onClick={upgrade}>
            升级
          </button>
        </div>
      </Card>

      <Card title="低额度预警">
        <p className="small faint">
          保存调用 PATCH /me/preferences，只提交被改动的项；返回的是合并默认值后的生效值（D-1）。
        </p>
        <label className="check" style={{ marginBottom: 10 }}>
          <input type="checkbox" checked={notify} onChange={(e) => setNotify(e.target.checked)} /> 启用提醒
        </label>
        <label className="field">
          <span>按积分绝对值覆写提醒阈值</span>
          <input type="number" value={warn} onChange={(e) => setWarn(e.target.value)} placeholder="留空跟随系统" />
        </label>
        <label className="field">
          <span>新任务默认档位</span>
          <select value={rigor} onChange={(e) => setRigor(e.target.value)}>
            {(me?.rigors || ['full', 'norm']).map((r) => (
              <option key={r} value={r}>
                {RIGOR_LABEL[r] || r}
              </option>
            ))}
          </select>
        </label>
        <button onClick={savePrefs}>保存</button>
      </Card>
    </>
  );
}
