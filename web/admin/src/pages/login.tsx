/** Admin login and 403 (ADR-039: same login, gated by `role`). */
import { useState, type FormEvent } from 'react';
import { useAdmin, adminErrorText, type AdminMe } from '../context';
import { navigate } from '../router';
import type { Session } from '../../../shared/api/transport';

export function AdminLoginPage() {
  const { app, setMe, toast } = useAdmin();
  const [email, setEmail] = useState('admin@example.com');
  const [password, setPassword] = useState('Passw0rd!2026');
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);

  async function submit(e: FormEvent) {
    e.preventDefault();
    setError('');
    setBusy(true);
    try {
      const res = await app.client.request<Session>('POST', '/auth/login', { email, password });
      app.session.set('session', res as never);
      const me = await app.client.request<AdminMe>('GET', '/me');
      if (me.role !== 'admin') {
        app.client.clearSession();
        throw { code: 'E_FORBIDDEN', message: '该账号不是管理员', status: 403 };
      }
      setMe(me);
      toast('登录成功', 'ok');
      navigate('#/dashboard');
    } catch (err) {
      setError(adminErrorText(err));
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="login-shell">
      <div className="card login-card">
        <h1>管理端登录</h1>
        <p className="lead">与用户站共用登录接口；登录后以 GET /me 的 role 判定是否为管理员（ADR-039）。</p>
        {error && <div className="form-error">{error}</div>}
        <form onSubmit={submit}>
          <label className="field">
            <span>邮箱</span>
            <input type="email" value={email} onChange={(e) => setEmail(e.target.value)} />
          </label>
          <label className="field">
            <span>密码</span>
            <input type="password" value={password} onChange={(e) => setPassword(e.target.value)} />
          </label>
          <button className="primary" type="submit" style={{ width: '100%' }} disabled={busy}>
            {busy ? '登录中…' : '登录'}
          </button>
          <p className="small faint" style={{ marginTop: 10 }}>
            演示：admin@example.com（管理员）/ invitee@example.com（普通用户，将看到 403）
          </p>
        </form>
      </div>
    </div>
  );
}
