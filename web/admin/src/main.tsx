/**
 * Admin console entry (ADR-039). Same login as the user site; `role = admin` is
 * required, and a non-admin token lands on the 403 page with E_FORBIDDEN.
 */
import { useEffect, useState } from 'react';
import { createRoot } from 'react-dom/client';
import { AdminProvider, useAdmin, type AdminMe } from './context';
import { Shell } from './components/Shell';
import { ForbiddenPage } from './components/Shell';
import { useRoute, matchPath, navigate } from './router';
import { AdminLoginPage } from './pages/login';
import { DashboardPage } from './pages/dashboard';
import { ToolsPage } from './pages/tools';
import { ItemDetailPage, ItemsPage } from './pages/items';
import { UserDetailPage, UsersPage } from './pages/users';
import { AuditPage, PromptsPage } from './pages/audit';
import { GapsPage } from './pages/gaps';
import '../../shared/ui/base.css';

function Routed() {
  const { app, me, setMe } = useAdmin();
  const route = useRoute();
  const [checking, setChecking] = useState(false);

  const authed = !!app.client.token();

  useEffect(() => {
    if (!authed) return;
    setChecking(true);
    app.client
      .request<AdminMe>('GET', '/me')
      .then(setMe)
      .catch(() => setMe(null))
      .finally(() => setChecking(false));
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [authed]);

  useEffect(() => {
    if (!authed && route.path !== '/forbidden') navigate('#/login');
  }, [authed, route.path]);

  if (!authed) {
    if (route.path === '/forbidden') return <ForbiddenPage />;
    return <AdminLoginPage />;
  }
  if (checking) return <div className="login-shell"><div className="card login-card">校验权限…</div></div>;
  if (!me || me.role !== 'admin') return <ForbiddenPage />;

  return <Shell active={`#${route.path}`}>{renderPage(route.path, route.query)}</Shell>;
}

function renderPage(path: string, query: URLSearchParams) {
  if (path === '/tools') return <ToolsPage kind={query.get('kind') || ''} />;
  if (path === '/users') return <UsersPage initialQuery={query.get('q') || ''} />;
  let m = matchPath('/users/:id', path);
  if (m) return <UserDetailPage userId={m.id} />;
  if (path === '/items') return <ItemsPage initialQuery={query.get('q') || ''} initialStatus={query.get('status') || ''} />;
  m = matchPath('/items/:id', path);
  if (m) return <ItemDetailPage itemId={m.id} />;
  if (path === '/audit') return <AuditPage />;
  if (path === '/prompts') return <PromptsPage />;
  if (path === '/gaps') return <GapsPage />;
  if (path === '/dashboard') return <DashboardPage />;
  navigate('#/dashboard');
  return null;
}

createRoot(document.getElementById('root')!).render(
  <AdminProvider>
    <Routed />
  </AdminProvider>,
);
