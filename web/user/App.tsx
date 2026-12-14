import { useEffect, useState } from 'react';
import { useApiQuery, useApp, useSession } from '../shared/ui/context';
import { navigate, useRoute } from '../shared/ui/router';
import { Banner, Loading } from '../shared/ui/components';
import { errorMessage } from '../shared/api/errors';
import { LoginPage } from './pages/Login';
import { OverviewPage } from './pages/Overview';
import { BatchesPage } from './pages/Batches';
import { BatchDetailPage } from './pages/BatchDetail';
import { TaskDetailPage } from './pages/TaskDetail';
import { KeysPage } from './pages/Keys';
import { CreditsPage } from './pages/Credits';
import { SettingsPage } from './pages/Settings';
import { ManualPage } from './pages/Manual';
import { LegalPage, type LegalKind } from './pages/Legal';

interface NavItem {
  path: string;
  label: string;
}

const NAV: NavItem[] = [
  { path: '/', label: '概览' },
  { path: '/batches', label: '批次与标注任务' },
  { path: '/keys', label: 'API Key' },
  { path: '/credits', label: '积分与流水' },
  { path: '/settings', label: '设置' },
  { path: '/manual', label: '使用手册' },
];

export function App() {
  const app = useApp();
  const session = useSession();
  const route = useRoute();
  const [bootError, setBootError] = useState<string | null>(null);
  const loggedIn = Boolean(session.refreshToken || session.me);

  // 刷新页面后静默拉起 /me；失败说明会话已失效。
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

  const balance = useApiQuery(
    () => (loggedIn ? app.api.credits.balance() : Promise.resolve(null)),
    [loggedIn, session.me?.user_id],
  );

  const segs = route.path.split('/').filter(Boolean);
  const legal = segs[0] === 'privacy' || segs[0] === 'terms' ? (segs[0] as LegalKind) : null;

  if (!loggedIn) {
    return (
      <div className="app app-auth">
        <main className="main">
          <header className="topbar">
            <span className="topbar-item">
              <strong>多源事实核验</strong>
            </span>
            <span className="topbar-spacer" />
            <span className="topbar-item">{app.mode === 'demo' ? '演示模式' : `真实后端 · ${app.baseUrl || '同源'}`}</span>
          </header>
          <div className="content">
            {legal ? <LegalPage kind={legal} /> : <LoginPage onDone={() => navigate('/')} />}
          </div>
        </main>
      </div>
    );
  }

  let page = <OverviewPage balance={balance} />;
  if (segs[0] === 'batches') {
    page = segs[1] ? <BatchDetailPage batchRef={safeDecode(segs[1])} /> : <BatchesPage />;
  } else if (segs[0] === 'tasks' && segs[1]) {
    page = <TaskDetailPage taskId={safeDecode(segs[1])} />;
  } else if (segs[0] === 'keys') {
    page = <KeysPage />;
  } else if (segs[0] === 'credits') {
    page = <CreditsPage balance={balance} />;
  } else if (segs[0] === 'settings') {
    page = <SettingsPage />;
  } else if (segs[0] === 'manual') {
    page = <ManualPage />;
  } else if (legal) {
    page = <LegalPage kind={legal} />;
  }

  const lowLevel = balance.data?.low_level ?? 'none';

  return (
    <div className="app">
      <aside className="rail">
        <div className="rail-brand">
          <strong>多源事实核验</strong>
          <span>账户与标注任务</span>
        </div>
        <nav className="rail-nav">
          {NAV.map((item) => {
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
        </nav>
        <div className="rail-foot">
          {app.mode === 'demo' ? (
            <span>演示模式 · 数据仅存于本页</span>
          ) : (
            <span className="mono">{app.baseUrl || '同源'} · 真实后端</span>
          )}
          <span className="rail-legal">
            <a href="#/privacy">隐私政策</a> · <a href="#/terms">用户协议</a>
          </span>
        </div>
      </aside>

      <main className="main">
        <header className="topbar">
          <span className="topbar-item">
            余额 <strong>{session.me?.credit_balance ?? balance.data?.balance ?? '—'}</strong> 积分
          </span>
          {balance.data && (
            <span className="topbar-item muted">约可完成 {balance.data.estimated_remaining_tasks} 条标注任务</span>
          )}
          <span className="topbar-spacer" />
          <span className="topbar-item">{session.me?.email ?? '—'}</span>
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
            {lowLevel === 'critical' && (
              <Banner kind="critical" action={<a className="btn btn-sm" href="#/credits">查看积分</a>}>
                余额可能不足以完成当前批次的剩余标注任务，批次可能暂停。
              </Banner>
            )}
            {lowLevel === 'warn' && (
              <Banner kind="warn" action={<a className="btn btn-sm btn-ghost" href="#/credits">去充值</a>}>
                积分偏低，建议提前充值以免批次中断。
              </Banner>
            )}
            {balance.loading && !balance.data ? <Loading /> : page}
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
