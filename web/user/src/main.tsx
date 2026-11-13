/**
 * User site entry (05 §1). Routing is hash-based because the build is served as
 * static files with no rewrite rule.
 */
import { useEffect } from 'react';
import { createRoot } from 'react-dom/client';
import { AppProvider, useApp } from './context';
import { Shell } from './components/Shell';
import { useRoute, matchPath, navigate } from './router';
import { LoginPage, RegisterPage } from './pages/auth';
import { KeysPage } from './pages/keys';
import { CreditsPage } from './pages/credits';
import { ItemPage, TaskDetailPage, TasksPage } from './pages/tasks';
import { UploadPage } from './pages/upload';
import { SettingsPage } from './pages/settings';
import { ManualPage } from './pages/manual';
import { DebugPage } from './pages/debug';
import { ToastHost } from '../../shared/ui/kit';
import '../../shared/ui/base.css';

function Routed() {
  const { app, me, refreshMe, refreshBalance, toasts, setMe } = useApp();
  const route = useRoute();

  const authed = !!app.client.token();

  useEffect(() => {
    if (authed) {
      void refreshMe().then((got) => {
        if (!got) setMe(null);
      });
      void refreshBalance();
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [authed, route.path]);

  useEffect(() => {
    if (!authed && route.path !== '/register' && route.path !== '/login') navigate('#/login');
  }, [authed, route.path]);

  if (!authed) {
    return (
      <>
        {route.path === '/register' ? <RegisterPage /> : <LoginPage />}
        <ToastHost items={toasts} />
      </>
    );
  }

  const active = `#${route.path}`;
  return (
    <>
      <Shell active={active} me={me}>
        {renderPage(route.path, route.query)}
      </Shell>
      <ToastHost items={toasts} />
    </>
  );
}

function renderPage(path: string, query: URLSearchParams) {
  if (path === '/register') {
    navigate('#/tasks');
    return null;
  }
  if (path === '/keys') return <KeysPage />;
  if (path === '/credits') return <CreditsPage />;
  if (path === '/upload') return <UploadPage />;
  if (path === '/settings') return <SettingsPage />;
  if (path === '/manual') return <ManualPage />;
  if (path === '/debug') return <DebugPage />;

  let m = matchPath('/tasks/:id', path);
  if (m) return <TaskDetailPage taskId={m.id} stateFilter={query.get('state') || ''} />;
  m = matchPath('/items/:id', path);
  if (m) return <ItemPage itemId={m.id} />;
  if (path === '/tasks') return <TasksPage stateFilter={query.get('state') || ''} />;
  navigate('#/tasks');
  return null;
}

createRoot(document.getElementById('root')!).render(
  <AppProvider>
    <Routed />
  </AppProvider>,
);
