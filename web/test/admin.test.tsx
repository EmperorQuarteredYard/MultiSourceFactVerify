import { afterEach, beforeEach, describe, expect, it } from 'vitest';
import { cleanup, render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { AppContext } from '../shared/ui/context';
import { bootstrapRuntime } from '../shared/api/bootstrap';
import { AdminApp } from '../admin/App';

async function renderAdmin(hash = '#/') {
  window.location.hash = hash;
  const runtime = bootstrapRuntime('?api=demo', 'http://localhost');
  const auth = await runtime.api.auth.login({ email: 'admin@example.com', password: 'Passw0rd!' });
  runtime.session.setAuth({ accessToken: auth.access_token, refreshToken: auth.refresh_token, me: null });
  runtime.session.setMe(await runtime.api.me.get());
  return render(
    <AppContext.Provider value={runtime}>
      <AdminApp />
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

describe('管理端页面（演示模式）', () => {
  it('未登录时展示管理员登录；登录后进入仪表盘', async () => {
    const user = userEvent.setup();
    const runtime = bootstrapRuntime('?api=demo', 'http://localhost');
    render(
      <AppContext.Provider value={runtime}>
        <AdminApp />
      </AppContext.Provider>,
    );
    expect(await screen.findByText('先看计费是否正常，再决定该用哪家模型。')).toBeTruthy();
    await user.click(screen.getByRole('button', { name: '登录管理端' }));
    expect(await screen.findByRole('heading', { name: '仪表盘' }, { timeout: 3000 })).toBeTruthy();
    expect(screen.getByText('主通道额度')).toBeTruthy();
  });

  it('仪表盘展示吞吐、流式与成本，并提示指标缺口', async () => {
    await renderAdmin('#/');
    expect(await screen.findByText('任务总数')).toBeTruthy();
    expect(screen.getByText('流式性能')).toBeTruthy();
    expect(screen.getByText('成本与成功率')).toBeTruthy();
    expect(screen.getByText(/指标缺口/)).toBeTruthy();
  });

  it('用户列表与详情可操作', async () => {
    await renderAdmin('#/users');
    expect(await screen.findByRole('heading', { name: '用户' })).toBeTruthy();
    expect((await screen.findAllByText(/u_demo0002|li\*\*\*@example.com/)).length).toBeGreaterThan(0);
    cleanup();

    await renderAdmin('#/users/u_demo0002');
    expect(await screen.findByText('治理操作')).toBeTruthy();
    expect(screen.getByText('赠送积分')).toBeTruthy();
    expect(screen.getByText('最近批次')).toBeTruthy();
  });

  it('标注任务详情展示 argument 与 provider', async () => {
    await renderAdmin('#/tasks/at_demo0001');
    expect(await screen.findByText('证据（含 argument）')).toBeTruthy();
    expect((await screen.findAllByText(/市政府网站/)).length).toBeGreaterThan(0);
    expect(screen.getAllByText(/opencode-go/).length).toBeGreaterThan(0);
    expect(screen.getByText('资源与预算')).toBeTruthy();
  });

  it('工具与成本页可切换标签并查看调用明细', async () => {
    const user = userEvent.setup();
    await renderAdmin('#/tools');
    expect(await screen.findByText('调用总数')).toBeTruthy();
    await user.click(screen.getByRole('button', { name: '调用明细' }));
    expect(await screen.findByText('https://example.gov.cn/about')).toBeTruthy();
    await user.click(screen.getByRole('button', { name: '模型调用' }));
    expect((await screen.findAllByText('首轮')).length).toBeGreaterThan(0);
    await user.click(screen.getByRole('button', { name: '成本归集' }));
    expect(await screen.findByText('成本归集（7 天）')).toBeTruthy();
  });

  it('计费、注册治理、提示词、规则、配置与审计页面可访问', async () => {
    await renderAdmin('#/billing');
    expect(await screen.findByText('对账状态')).toBeTruthy();
    expect(screen.getByText('赠送积分')).toBeTruthy();
    cleanup();

    await renderAdmin('#/signup');
    expect(await screen.findByText('公开注册开关')).toBeTruthy();
    expect(screen.getByText('风控事件')).toBeTruthy();
    cleanup();

    await renderAdmin('#/prompts');
    expect(await screen.findByText('版本列表')).toBeTruthy();
    expect(screen.getByText('预览')).toBeTruthy();
    cleanup();

    await renderAdmin('#/rules');
    expect(await screen.findByText('规则列表')).toBeTruthy();
    expect(screen.getByText('spam.example.net')).toBeTruthy();
    cleanup();

    await renderAdmin('#/config');
    expect(await screen.findByText('单任务资源预算')).toBeTruthy();
    expect(screen.getByText('L1 缓存')).toBeTruthy();
    cleanup();

    await renderAdmin('#/audit');
    expect(await screen.findByText('操作记录')).toBeTruthy();
    expect(screen.getByText('credits_grant')).toBeTruthy();
  });

  it('非管理员看到 403 提示', async () => {
    window.location.hash = '#/';
    const runtime = bootstrapRuntime('?api=demo', 'http://localhost');
    const auth = await runtime.api.auth.login({ email: 'demo@example.com', password: 'Passw0rd!' });
    runtime.session.setAuth({ accessToken: auth.access_token, refreshToken: auth.refresh_token });
    render(
      <AppContext.Provider value={runtime}>
        <AdminApp />
      </AppContext.Provider>,
    );
    expect(await screen.findByText(/不是管理员/)).toBeTruthy();
  });
});
