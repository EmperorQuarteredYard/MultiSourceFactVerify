/** Admin shell: login gate, 403 page, and the operating console navigation. */
import type { ReactNode } from 'react';
import { useAdmin } from '../context';
import { navigate } from '../router';
import { Badge } from '../../../shared/ui/kit';

const NAV = [
  { href: '#/dashboard', label: '仪表盘' },
  { href: '#/tools', label: '工具与成本' },
  { href: '#/items', label: '条目查询' },
  { href: '#/users', label: '用户' },
  { href: '#/audit', label: '审计日志' },
  { href: '#/prompts', label: '提示词（只读）' },
];

function ModeBar() {
  const { app } = useAdmin();
  if (app.client.mode !== 'demo') {
    return (
      <div className="demo-bar live">
        <strong>已连接后端</strong>
        <span className="hint">{app.client.baseUrl}</span>
        <span className="spacer" />
        <button className="small" onClick={() => navigate('?api=demo')}>
          切回演示
        </button>
      </div>
    );
  }
  return (
    <div className="demo-bar">
      <strong>演示模式</strong>
      <span className="hint">数据来自页面内 mock；管理端可见 argument / provider / prompt_version / detail（05 §2.9）。</span>
      <span className="spacer" />
      <button className="small" onClick={() => location.reload()}>
        重置数据
      </button>
    </div>
  );
}

export function Shell({ active, children }: { active: string; children: ReactNode }) {
  const { me, logout } = useAdmin();
  return (
    <div className="app">
      <ModeBar />
      <header className="topbar">
        <span className="brand">多源事实核验</span>
        <Badge tone="danger">管理端</Badge>
        <span className="spacer" />
        <span className="faint small">{me?.email || ''}</span>
        <button className="small ghost" onClick={logout}>
          登出
        </button>
      </header>
      <div className="layout">
        <aside className="sidebar">
          <div className="group-label">运营</div>
          {NAV.map((n) => (
            <a key={n.href} href={n.href} className={active.startsWith(n.href) ? 'active' : ''}>
              {n.label}
            </a>
          ))}
          <div className="group-label">缺口对照</div>
          <a href="#/gaps" className={active.startsWith('#/gaps') ? 'active' : ''}>
            接口清单
          </a>
        </aside>
        <main className="main">{children}</main>
      </div>
    </div>
  );
}

export function ForbiddenPage() {
  const { app, logout } = useAdmin();
  return (
    <div className="login-shell">
      <div className="card login-card">
        <h1>403 无权限</h1>
        <p className="lead">当前账号不是管理员。普通账号访问 /admin/v1/* 会得到 E_FORBIDDEN（05 §2.8）。</p>
        <pre className="small" style={{ background: 'var(--surface-2)', padding: 10, borderRadius: 'var(--radius-sm)' }}>
          {JSON.stringify({ code: 'E_FORBIDDEN', message: '需要管理员权限' }, null, 2)}
        </pre>
        <button
          className="primary"
          onClick={() => {
            app.client.clearSession();
            logout();
          }}
        >
          换一个账号登录
        </button>
      </div>
    </div>
  );
}
