import { useState } from 'react';
import { useApiQuery, useApp } from '../../shared/ui/context';
import { Banner, Card, ErrorNote, Field } from '../../shared/ui/components';
import { errorMessage } from '../../shared/api/errors';

export function LoginPage({ onDone }: { onDone: () => void }) {
  const app = useApp();
  const policy = useApiQuery(() => app.api.auth.signupPolicy(), []);
  const [tab, setTab] = useState<'login' | 'register'>('login');
  const [email, setEmail] = useState('demo@example.com');
  const [password, setPassword] = useState('Passw0rd!');
  const [inviteCode, setInviteCode] = useState('');
  const [error, setError] = useState<string | null>(null);
  const [pending, setPending] = useState(false);

  const submit = async (event: React.FormEvent) => {
    event.preventDefault();
    setPending(true);
    setError(null);
    try {
      const auth =
        tab === 'login'
          ? await app.api.auth.login({ email, password })
          : await app.api.auth.register({ email, password, invite_code: inviteCode || undefined });
      app.session.setAuth({ accessToken: auth.access_token, refreshToken: auth.refresh_token });
      onDone();
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setPending(false);
    }
  };

  const requireInvite = policy.data?.require_invite_code ?? false;

  return (
    <div className="auth-wrap">
      <div className="auth-intro">
        <h1>把一条陈述，变成可复核的结论。</h1>
        <p className="page-sub">
          提交待查证陈述、接入检索与模型取证，按标注任务拿到采纳情况、改写与证据链接。
          账户、Key、积分与标注任务都在这里管理；作业流程在浏览器拓展端完成。
        </p>
        <ul className="auth-points">
          <li>证据链接与查证说明一并留档，可人工编辑与回退</li>
          <li>失败不计费，重试不计费，重新核查按新任务计费</li>
          <li>同一份 Key 可用于 REST 与 MCP 客户端</li>
        </ul>
      </div>

      <Card title={tab === 'login' ? '登录' : '注册'}>
        <div className="tabs" role="tablist">
          <button type="button" role="tab" aria-selected={tab === 'login'} className={tab === 'login' ? 'tab active' : 'tab'} onClick={() => setTab('login')}>
            登录
          </button>
          <button type="button" role="tab" aria-selected={tab === 'register'} className={tab === 'register' ? 'tab active' : 'tab'} onClick={() => setTab('register')}>
            注册
          </button>
        </div>

        <form onSubmit={submit} noValidate>
          <Field label="邮箱">
            <input type="email" autoComplete="email" value={email} onChange={(e) => setEmail(e.target.value)} required />
          </Field>
          <Field label="密码">
            <input
              type="password"
              autoComplete={tab === 'login' ? 'current-password' : 'new-password'}
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              required
            />
          </Field>
          {tab === 'register' && (
            <Field
              label={requireInvite ? '邀请码（必填）' : '邀请码（可选）'}
              hint={requireInvite ? '冷启动期必须持邀请码注册' : '填写有效邀请码可提升为共建者等级'}
            >
              <input type="text" value={inviteCode} onChange={(e) => setInviteCode(e.target.value)} required={requireInvite} />
            </Field>
          )}
          {error && <ErrorNote>{error}</ErrorNote>}
          <button type="submit" className="btn" disabled={pending}>
            {pending ? '提交中…' : tab === 'login' ? '登录' : '创建账号'}
          </button>
        </form>

        {policy.data && (
          <p className="field-hint" style={{ marginTop: 12 }}>
            {policy.data.public_signup_enabled
              ? '公开注册已开启：不填邀请码也能注册，等级为 basic（不含简洁档）。'
              : '当前仅限邀请码注册。'}
          </p>
        )}
        {app.mode === 'demo' && (
          <Banner kind="info">
            演示模式：任意邮箱与密码都能进入；密码填 <span className="mono">wrong</span> 可查看错误提示。
          </Banner>
        )}
      </Card>
    </div>
  );
}
