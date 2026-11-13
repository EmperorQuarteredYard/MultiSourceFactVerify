/**
 * App shell: demo bar, top bar with the live balance, side navigation.
 *
 * The demo bar exists because the same build serves both the demo and the real
 * backend (ALPHA-PLAN §H); it never appears in live mode.
 */
import type { ReactNode } from 'react';
import { useApp } from '../context';
import { navigate } from '../router';
import { Badge } from '../../../shared/ui/kit';
import type { Me } from '../context';
import type { Mode } from '../../../shared/api/client';

const NAV = [
  {
    group: '核查',
    items: [
      { href: '#/tasks', label: '任务与条目' },
      { href: '#/upload', label: '上传 xlsx' },
    ],
  },
  {
    group: '账号',
    items: [
      { href: '#/keys', label: '应用 Key' },
      { href: '#/credits', label: '积分与流水' },
      { href: '#/settings', label: '设置' },
    ],
  },
  {
    group: '帮助',
    items: [
      { href: '#/manual', label: '用户手册' },
    ],
  },
];

function DemoBar({ mode, baseUrl }: { mode: Mode; baseUrl: string }) {
  const { app, toast } = useApp();
  if (mode !== 'demo') {
    return (
      <div className="demo-bar live">
        <strong>已连接后端</strong>
        <span className="hint">{baseUrl}</span>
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
      <span className="hint">请求由页面内 mock 应答，不连接后端；数据来自 server/testdata/contracts。</span>
      <span className="spacer" />
      <button
        className="small"
        onClick={() => {
          // Rebuild the demo world without a reload so the log panel stays put.
          app.mock.world.tasks = app.mock.world.tasks;
          toast('演示数据已重置');
          navigate('#/tasks');
          location.reload();
        }}
      >
        重置数据
      </button>
    </div>
  );
}

export function Shell({ active, me, children }: { active: string; me: Me | null; children: ReactNode }) {
  const { app, balance, logout } = useApp();
  const cfg = app.client.configure({});
  return (
    <div className="app">
      <DemoBar mode={app.client.mode} baseUrl={cfg.baseUrl ?? ''} />
      <header className="topbar">
        <span className="brand">多源事实核验</span>
        <span className="faint small">用户站</span>
        <span className="spacer" />
        {balance && (
          <span
            className="chip"
            title={`提醒阈值 ${balance.thresholds.warn} · 严重阈值 < ${balance.thresholds.critical_estimated}`}
          >
            余额 {balance.balance}
            {balance.low_level !== 'none' && (
              <>
                {' '}
                <Badge tone={balance.low_level === 'critical' ? 'danger' : 'warn'}>
                  {balance.low_level === 'critical' ? '严重' : '偏低'}
                </Badge>
              </>
            )}
          </span>
        )}
        <span className="chip" title={me?.user_id}>
          {me?.authority === 'cobuilder' ? '共建者' : '基础账号'}
        </span>
        <button className="small ghost" onClick={logout}>
          登出
        </button>
      </header>
      <div className="layout">
        <aside className="sidebar">
          {NAV.map((group) => (
            <div key={group.group}>
              <div className="group-label">{group.group}</div>
              {group.items.map((it) => (
                <a key={it.href} href={it.href} className={active.startsWith(it.href) ? 'active' : ''}>
                  {it.label}
                </a>
              ))}
            </div>
          ))}
          <div className="group-label">调试</div>
          <a href="#/debug" className={active.startsWith('#/debug') ? 'active' : ''}>
            契约覆盖
          </a>
        </aside>
        <main className="main">{children}</main>
      </div>
    </div>
  );
}
