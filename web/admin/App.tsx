import { useEffect, useState } from 'react';
import { useApp, useSession } from '../shared/ui/context';
import { navigate, useRoute } from '../shared/ui/router';
import { Banner, Loading } from '../shared/ui/components';
import { errorMessage } from '../shared/api/errors';
import { AdminLogin } from './pages/AdminLogin';
import { DashboardPage } from './pages/Dashboard';
import { UsersPage } from './pages/Users';
import { UserDetailPage } from './pages/UserDetail';
import { TasksPage } from './pages/Tasks';
import { AdminTaskDetailPage } from './pages/TaskDetail';
import { BatchesPage } from './pages/Batches';
import { ToolsPage } from './pages/Tools';
import { BillingPage } from './pages/Billing';
import { SignupPage } from './pages/Signup';
import { PromptsPage } from './pages/Prompts';
import { RulesPage } from './pages/Rules';
import { ConfigPage } from './pages/Config';
import { AuditPage } from './pages/Audit';

const NAV: Array<{ group: string; items: Array<{ path: string; label: string }> }> = [
  { group: '驾驶舱', items: [{ path: '/', label: '仪表盘' }] },
  {
    group: '用户与任务',
    items: [
      { path: '/users', label: '用户' },
      { path: '/tasks', label: '标注任务' },
      { path: '/batches', label: '批次' },
    ],
  },
  {
    group: '运营治理',
    items: [
      { path: '/tools', label: '工具与成本' },
      { path: '/billing', label: '计费与对账' },
      { path: '/signup', label: '注册治理' },
      { path: '/prompts', label: '提示词' },
      { path: '/rules', label: '域名规则' },
      { path: '/config', label: '预算与缓存' },
      { path: '/audit', label: '审计' },
    ],
  },
];

export function AdminApp() {
  const app = useApp();
  const session = useSession();
  const route = useRoute();
  const [bootError, setBootError] = useState<string | null>(null);
  const loggedIn = Boolean(session.refreshToken || session.me);

  useEffect(() => {
    if (!loggedIn || session.me) return;
    let alive = true;
    app.api.me.get().then(
      (me) => {
        if (alive) app.session.setMe(me);
      },
      (err: unknown) => {
        if (!alive) return;
        app.session.clear();
        setBootError(errorMessage(err));
      },
    );
    return () => {
      alive = false;
    };
  }, [app, loggedIn, session.me]);

  if (!loggedIn) {
    return (
      <div className="app app-auth">
        <main className="main">
          <header className="topbar">
            <span className="topbar-item">
              <strong>多源事实核验 · 管理端</strong>
            </span>
            <span className="topbar-spacer" />
            <span className="topbar-item">{app.mode === 'demo' ? '演示模式' : `真实后端 · ${app.baseUrl || '同源'}`}</span>
          </header>
          <div className="content">
            <AdminLogin onDone={() => navigate('/')} />
          </div>
        </main>
      </div>
    );
  }

  if (!session.me) return <Loading label="正在校验管理员身份…" />;

  if (session.me.role !== 'admin') {
    return (
      <div className="app app-auth">
        <main className="main">
          <div className="content">
            <Banner kind="error">当前账号不是管理员（role = {session.me.role}），无法访问管理端。</Banner>
            <p style={{ marginTop: 12 }}>
              <button
                type="button"
                className="btn btn-ghost"
                onClick={() => {
                  app.session.clear();
                  navigate('/');
                }}
              >
                退出并重新登录
              </button>
            </p>
          </div>
        </main>
      </div>
    );
  }

  const segs = route.path.split('/').filter(Boolean);
  let page = <DashboardPage />;
  if (segs[0] === 'users') page = segs[1] ? <UserDetailPage userId={safeDecode(segs[1])} /> : <UsersPage />;
  else if (segs[0] === 'tasks') page = segs[1] ? <AdminTaskDetailPage taskId={safeDecode(segs[1])} /> : <TasksPage />;
  else if (segs[0] === 'batches') page = <BatchesPage />;
  else if (segs[0] === 'tools') page = <ToolsPage />;
  else if (segs[0] === 'billing') page = <BillingPage />;
  else if (segs[0] === 'signup') page = <SignupPage />;
  else if (segs[0] === 'prompts') page = <PromptsPage />;
  else if (segs[0] === 'rules') page = <RulesPage />;
  else if (segs[0] === 'config') page = <ConfigPage />;
  else if (segs[0] === 'audit') page = <AuditPage />;

  return (
    <div className="app">
      <aside className="rail">
        <div className="rail-brand">
          <strong>多源事实核验</strong>
          <span>数据驾驶舱与运营治理</span>
        </div>
        <nav className="rail-nav">
          {NAV.map((group) => (
            <div key={group.group}>
              <div className="rail-group">{group.group}</div>
              {group.items.map((item) => {
                const active = item.path === '/' ? route.path === '/' : route.path.startsWith(item.path);
                return (
                  <a
                    key={item.path}
                    className={`rail-link${active ? ' active' : ''}`}
                    href={`#${item.path}`}
                    aria-current={active ? 'page' : undefined}
                  >
                    {item.label}
                  </a>
                );
              })}
            </div>
          ))}
        </nav>
        <div className="rail-foot">
          {app.mode === 'demo' ? '演示模式 · 数据仅存于本页' : <span className="mono">{app.baseUrl || '同源'}</span>}
        </div>
      </aside>

      <main className="main">
        <header className="topbar">
          <span className="topbar-item">管理员</span>
          <span className="topbar-item muted">{session.me.email}</span>
          <span className="topbar-spacer" />
          <button
            type="button"
            className="btn btn-ghost btn-sm"
            onClick={async () => {
              try {
                await app.api.auth.logout();
              } catch {
                /* 登出失败也清本地会话 */
              }
              app.session.clear();
              navigate('/');
            }}
          >
            退出登录
          </button>
        </header>
        <div className="content">
          <div className="stack">
            {bootError && <Banner kind="error">{bootError}</Banner>}
            {page}
          </div>
        </div>
      </main>
    </div>
  );
}

function safeDecode(raw: string): string {
  try {
    return decodeURIComponent(raw);
  } catch {
    return raw;
  }
}
