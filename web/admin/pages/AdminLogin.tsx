import { useState } from 'react';
import { useApp } from '../../shared/ui/context';
import { Banner, Card, ErrorNote, Field } from '../../shared/ui/components';
import { errorMessage } from '../../shared/api/errors';

export function AdminLogin({ onDone }: { onDone: () => void }) {
  const app = useApp();
  const [email, setEmail] = useState('admin@example.com');
  const [password, setPassword] = useState('Passw0rd!');
  const [error, setError] = useState<string | null>(null);
  const [pending, setPending] = useState(false);

  return (
    <div className="auth-wrap">
      <div className="auth-intro">
        <h1>先看计费是否正常，再决定该用哪家模型。</h1>
        <p className="page-sub">
          管理端不设信息边界：`argument`、`provider`、`prompt_version`、成本与额度明细都可查。
          所有治理操作写审计。
        </p>
        <ul className="auth-points">
          <li>驾驶舱：吞吐、流式性能、预算触顶与成本分列</li>
          <li>标注任务详情是最小归因单元，可定位检索失控还是模型失控</li>
          <li>提示词、域名规则、预算与注册策略变更均可追溯</li>
        </ul>
      </div>

      <Card title="管理员登录">
        <form
          onSubmit={(e) => {
            e.preventDefault();
            setPending(true);
            setError(null);
            app.api.auth
              .login({ email, password })
              .then((auth) => {
                app.session.setAuth({ accessToken: auth.access_token, refreshToken: auth.refresh_token });
                onDone();
              })
              .catch((err: unknown) => setError(errorMessage(err)))
              .finally(() => setPending(false));
          }}
        >
          <Field label="邮箱">
            <input type="email" value={email} onChange={(e) => setEmail(e.target.value)} autoComplete="username" required />
          </Field>
          <Field label="密码">
            <input type="password" value={password} onChange={(e) => setPassword(e.target.value)} autoComplete="current-password" required />
          </Field>
          {error && <ErrorNote>{error}</ErrorNote>}
          <button type="submit" className="btn" disabled={pending}>
            {pending ? '登录中…' : '登录管理端'}
          </button>
        </form>
        {app.mode === 'demo' && (
          <Banner kind="info">
            演示模式：邮箱里带 <span className="mono">admin</span> 即视为管理员（默认已填 admin@example.com）。
          </Banner>
        )}
        <p className="field-hint">普通用户即使持有有效 token，访问 /admin/v1 也会返回 403。</p>
      </Card>
    </div>
  );
}
