import { useEffect, useState, type FormEvent } from 'react';
import { useApp, errorText } from '../context';
import { navigate } from '../router';
import type { Session } from '../../../shared/api/transport';

export function LoginPage() {
  const { app, refreshMe, setMe, toast } = useApp();
  const [email, setEmail] = useState('invitee@example.com');
  const [password, setPassword] = useState('Passw0rd!2026');
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const [mode, setMode] = useState(app.client.mode);

  async function submit(e: FormEvent) {
    e.preventDefault();
    setError('');
    setBusy(true);
    try {
      const res = await app.client.request<Session>('POST', '/auth/login', { email, password });
      app.session.set('session', res as never);
      await refreshMe();
      toast('登录成功', 'ok');
      navigate('#/tasks');
    } catch (err) {
      setError(errorText(err));
      setMe(null);
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="login-shell">
      <div className="card login-card">
        <h1 style={{ marginBottom: 6 }}>登录</h1>
        <p className="lead">
          静态演示：账号已预置，直接登录即可。当前模式 <code>{mode}</code>。
        </p>
        {error && <div className="form-error">{error}</div>}
        <form onSubmit={submit}>
          <label className="field">
            <span>邮箱</span>
            <input
              type="email"
              autoComplete="username"
              value={email}
              onChange={(e) => setEmail(e.target.value)}
            />
          </label>
          <label className="field">
            <span>密码</span>
            <input
              type="password"
              autoComplete="current-password"
              value={password}
              onChange={(e) => setPassword(e.target.value)}
            />
          </label>
          <button className="primary" type="submit" style={{ width: '100%' }} disabled={busy}>
            {busy ? '登录中…' : '登录'}
          </button>
        </form>
        <hr className="hr" />
        <div className="row small muted">
          <span>还没有账号？</span>
          <a href="#/register">注册</a>
          <span>（公开注册关闭时须填邀请码，演示码 <code>INV-DEMO</code>）</span>
        </div>
        <div className="row" style={{ marginTop: 12 }}>
          <button
            className="small ghost"
            onClick={() => {
              const next = mode === 'demo' ? 'live' : 'demo';
              app.client.configure({ mode: next });
              setMode(next);
            }}
          >
            切换到{ mode === 'demo' ? '真实后端' : '演示模式' }
          </button>
        </div>
      </div>
    </div>
  );
}

/** Sign-up reads the policy first (05 §1.2): invite-only vs public. */
export function RegisterPage() {
  const { app, refreshMe, toast } = useApp();
  const [policy, setPolicy] = useState<{ public_signup_enabled: boolean; require_invite_code: boolean } | null>(null);
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [invite, setInvite] = useState('');
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    app.client
      .request<{ public_signup_enabled: boolean; require_invite_code: boolean }>('GET', '/auth/signup-policy')
      .then(setPolicy)
      .catch((err) => setError(errorText(err)));
  }, [app]);

  async function submit(e: FormEvent) {
    e.preventDefault();
    setError('');
    setBusy(true);
    try {
      const res = await app.client.request<Session>('POST', '/auth/register', {
        email,
        password,
        invite_code: invite.trim(),
      });
      app.session.set('session', res as never);
      await refreshMe();
      toast('注册成功', 'ok');
      navigate('#/tasks');
    } catch (err) {
      setError(errorText(err));
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="login-shell">
      <div className="card login-card">
        <h1 style={{ marginBottom: 6 }}>注册</h1>
        <p className="lead">注册页先调用 GET /auth/signup-policy 决定是否要求邀请码（05 §1.2）。</p>
        {error && <div className="form-error">{error}</div>}
        {!policy ? (
          <p className="faint small">正在读取注册策略…</p>
        ) : (
          <form onSubmit={submit}>
            <div className={`banner ${policy.public_signup_enabled ? 'info' : 'warn'}`}>
              {policy.public_signup_enabled
                ? '当前为公开注册：不填邀请码得到基础账号（不可用简洁档）。'
                : '当前为冷启动：必须填写有效邀请码，注册后即为共建者。'}
            </div>
            <label className="field">
              <span>邮箱</span>
              <input type="email" value={email} onChange={(e) => setEmail(e.target.value)} placeholder="you@example.com" />
            </label>
            <label className="field">
              <span>密码</span>
              <input
                type="password"
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                placeholder="至少 8 位"
              />
            </label>
            <label className="field">
              <span>邀请码</span>
              <input
                type="text"
                value={invite}
                onChange={(e) => setInvite(e.target.value)}
                placeholder={policy.require_invite_code ? '必填' : '可选，填写后升级为共建者'}
              />
            </label>
            <button className="primary" type="submit" style={{ width: '100%' }} disabled={busy}>
              {busy ? '注册中…' : '注册'}
            </button>
            <p className="small faint" style={{ marginTop: 10 }}>
              演示邀请码：INV-DEMO
            </p>
          </form>
        )}
        <hr className="hr" />
        <div className="row small muted">
          <span>已有账号？</span>
          <a href="#/login">去登录</a>
        </div>
      </div>
    </div>
  );
}
