import { afterEach, beforeEach, describe, expect, it } from 'vitest';
import { cleanup, render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { AppContext } from '../shared/ui/context';
import { bootstrapRuntime } from '../shared/api/bootstrap';
import { App } from '../user/App';

function renderApp(hash: string, opts: { loggedIn?: boolean } = {}) {
  window.location.hash = hash;
  const runtime = bootstrapRuntime('?api=demo', 'http://localhost');
  if (opts.loggedIn !== false) runtime.session.setAuth({ accessToken: 'demo', refreshToken: 'demo' });
  return render(
    <AppContext.Provider value={runtime}>
      <App />
    </AppContext.Provider>,
  );
}

beforeEach(() => {
  window.location.hash = '';
  try {
    localStorage.clear();
  } catch {
    /* ignore */
  }
});

afterEach(() => {
  cleanup();
});

describe('用户端页面（演示模式）', () => {
  it('未登录时展示登录页与演示提示', async () => {
    renderApp('', { loggedIn: false });
    expect(await screen.findByText('把一条陈述，变成可复核的结论。')).toBeTruthy();
    expect(screen.getByText(/任意邮箱与密码都能进入/)).toBeTruthy();
  });

  it('登录后进入概览，展示余额与最近批次', async () => {
    const user = userEvent.setup();
    renderApp('', { loggedIn: false });
    await user.click(await screen.findByRole('button', { name: '登录' }));
    expect(await screen.findByText('示例批次 · 新闻核查')).toBeTruthy();
    expect(screen.getByText('积分余额')).toBeTruthy();
  });

  it('Key 页列出掩码 Key 并说明完整 Key 只展示一次', async () => {
    renderApp('#/keys');
    expect(await screen.findByRole('heading', { name: 'API Key' })).toBeTruthy();
    expect((await screen.findAllByText('ak_live_demo****')).length).toBeGreaterThan(0);
    expect(screen.getByText(/完整 Key 只在创建时展示一次/)).toBeTruthy();
  });

  it('批次页可以新建批次并出现在列表里', async () => {
    const user = userEvent.setup();
    renderApp('#/batches');
    const input = await screen.findByPlaceholderText('例如：10 月新闻核查');
    await user.type(input, '验收批次');
    await user.click(screen.getByRole('button', { name: '创建批次' }));
    expect(await screen.findByText('已创建批次「验收批次」')).toBeTruthy();
    expect((await screen.findAllByText('验收批次')).length).toBeGreaterThan(0);
  });

  it('批次详情页展示统计与标注任务，并能按用户态筛选', async () => {
    const user = userEvent.setup();
    renderApp('#/batches/demo1');
    expect(await screen.findByText('批次概况')).toBeTruthy();
    expect(screen.getByText('今日统计')).toBeTruthy();
    await user.click(screen.getByRole('button', { name: '已完成' }));
    expect(await screen.findByText('N0003')).toBeTruthy();
  });

  it('标注任务详情页展示结论、证据与人工编辑', async () => {
    renderApp('#/tasks/at_demo0001');
    expect(await screen.findByRole('heading', { name: /标注任务 N0001/ })).toBeTruthy();
    expect(screen.getByText('证据链接（2）')).toBeTruthy();
    expect(screen.getByText(/请以来源原文为准/)).toBeTruthy();
    expect(screen.getByText('人工编辑')).toBeTruthy();
    expect((await screen.findAllByText(/改写/)).length).toBeGreaterThan(0);
  });

  it('积分页展示流水与充值不可用提示', async () => {
    renderApp('#/credits');
    expect(await screen.findByText('积分流水')).toBeTruthy();
    expect(screen.getByText('消费明细')).toBeTruthy();
    expect(screen.getByText(/充值接口会返回/)).toBeTruthy();
  });

  it('设置页可以注销账号并回到登录页', async () => {
    const user = userEvent.setup();
    renderApp('#/settings');
    await user.click(await screen.findByRole('button', { name: '注销账号' }));
    await user.click(screen.getByRole('button', { name: '确认注销' }));
    expect(await screen.findByText('把一条陈述，变成可复核的结论。')).toBeTruthy();
  });

  it('隐私政策与用户协议在未登录时也可访问', () => {
    renderApp('#/privacy', { loggedIn: false });
    expect(screen.getByRole('heading', { name: '隐私政策' })).toBeTruthy();
    expect(screen.getByText(/30 天/)).toBeTruthy();
    cleanup();

    renderApp('#/terms', { loggedIn: false });
    expect(screen.getByRole('heading', { name: '用户协议' })).toBeTruthy();
    expect(screen.getByText(/辅助工具/)).toBeTruthy();
  });

  it('设置页与手册页可访问', async () => {
    renderApp('#/settings');
    expect(await screen.findByRole('heading', { name: '设置' })).toBeTruthy();
    expect(screen.getByText('邀请码升级')).toBeTruthy();
    cleanup();

    renderApp('#/manual');
    expect(await screen.findByText('权威性只是辅助判断')).toBeTruthy();
    expect(screen.getByText(/不提供「仅权威来源」过滤/)).toBeTruthy();
  });
});
