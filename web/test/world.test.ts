import { beforeEach, describe, expect, it } from 'vitest';
import { DemoWorld } from '../shared/mock/world';
import type { DemoRequest, DemoResponse } from '../shared/api/client';
import type { ApiData } from '../shared/types/contracts';

const NOW = () => new Date('2026-12-10T08:00:00Z');

type TaskView = ApiData['GET /api/v1/tasks/:task'];
type BatchDetail = ApiData['GET /api/v1/batches/:batch'];

let world: DemoWorld;

function call(method: string, path: string, opts: { query?: Record<string, string>; body?: unknown } = {}): DemoResponse {
  const req: DemoRequest = { method, path, query: opts.query ?? {}, headers: {}, body: opts.body ?? null };
  return world.handle(req);
}

function ok<T>(res: DemoResponse): T {
  expect(res.body.code, JSON.stringify(res.body)).toBe('OK');
  return res.body.data as T;
}

function fail(res: DemoResponse, code: string) {
  expect(res.body.code, JSON.stringify(res.body)).toBe(code);
  expect(res.body.data === null || typeof res.body.data === 'object').toBe(true);
}

beforeEach(() => {
  world = new DemoWorld({ now: NOW });
});

describe('演示世界 · 账号', () => {
  it('登录返回双令牌，/me 邮箱已掩码', () => {
    const auth = ok<{ access_token: string; refresh_token: string; rigors: string[] }>(
      call('POST', '/api/v1/auth/login', { body: { email: 'demo@example.com', password: 'Passw0rd!' } }),
    );
    expect(auth.rigors).toEqual(['full', 'norm', 'lite']);
    const me = ok<{ email: string; credit_balance: number }>(call('GET', '/api/v1/me'));
    expect(me.email).toBe('de***@example.com');
    expect(me.credit_balance).toBe(128);
  });

  it('错误密码返回 E_UNAUTHORIZED，不区分原因', () => {
    fail(call('POST', '/api/v1/auth/login', { body: { email: 'demo@example.com', password: 'wrong' } }), 'E_UNAUTHORIZED');
  });

  it('已注册邮箱再注册返回 E_CONFLICT', () => {
    fail(call('POST', '/api/v1/auth/register', { body: { email: 'demo@example.com', password: 'x' } }), 'E_CONFLICT');
  });

  it('公开注册得 basic，填邀请码得 cobuilder', () => {
    const basic = ok<{ authority: string; rigors: string[] }>(
      call('POST', '/api/v1/auth/register', { body: { email: 'new@example.com', password: 'Passw0rd!' } }),
    );
    expect(basic.authority).toBe('basic');
    expect(basic.rigors).toEqual(['full', 'norm']);

    const cobuilder = ok<{ authority: string; rigors: string[] }>(
      call('POST', '/api/v1/auth/register', {
        body: { email: 'invited@example.com', password: 'Passw0rd!', invite_code: 'INV-1' },
      }),
    );
    expect(cobuilder.authority).toBe('cobuilder');
    expect(cobuilder.rigors).toContain('lite');
  });
});

describe('演示世界 · 批次与入库', () => {
  it('建批次第一次 created=true，同名第二次复用', () => {
    const first = ok<{ created: boolean }>(call('POST', '/api/v1/batches', { body: { batch_name: '新批次', rigor: 'norm' } }));
    expect(first.created).toBe(true);
    const second = ok<{ created: boolean }>(call('POST', '/api/v1/batches', { body: { batch_name: '新批次' } }));
    expect(second.created).toBe(false);
  });

  it('改名冲突返回 E_CONFLICT', () => {
    fail(call('PATCH', '/api/v1/batches/demo2', { body: { batch_name: '示例批次 · 新闻核查' } }), 'E_CONFLICT');
  });

  it('入库整请求全有或全无：空陈述拒绝整批', () => {
    const res = call('POST', '/api/v1/batches/demo1/tasks', {
      body: { tasks: [
        { row_seq: 1, fact_id: 'N0100', task_text: '合法陈述' },
        { row_seq: 2, fact_id: 'N0101', task_text: '   ' },
      ] },
    });
    expect(res.status).toBe(400);
    expect(res.body.code).toBe('E_VALIDATION');
    expect((res.body.data as { rejected_rows: Array<{ index: number; fact_id: string }> }).rejected_rows).toEqual([
      { index: 1, fact_id: 'N0101', reason: 'task_text 必须为 1–2000 字符' },
    ]);

    // 整批未入库：批次内没有 N0100
    const list = ok<{ items: TaskView[] }>(call('GET', '/api/v1/batches/demo1/tasks', { query: { limit: '50' } }));
    expect(list.items.some((t) => t.fact_id === 'N0100')).toBe(false);
  });

  it('row_seq 不连续返回 E_VALIDATION', () => {
    const res = call('POST', '/api/v1/batches/demo1/tasks', {
      body: { tasks: [
        { row_seq: 1, fact_id: 'N0102', task_text: '一' },
        { row_seq: 3, fact_id: 'N0103', task_text: '二' },
      ] },
    });
    expect(res.body.code).toBe('E_VALIDATION');
  });

  it('入库成功后进入处理中，duplicate fact_id 拒绝', () => {
    const res = call('POST', '/api/v1/batches/demo1/tasks', {
      body: { tasks: [
        { row_seq: 1, fact_id: 'N0200', task_text: '一' },
        { row_seq: 2, fact_id: 'N0201', task_text: '二' },
      ] },
    });
    expect(res.status).toBe(202);
    const created = ok<{ accepted_rows: number }>(res);
    expect(created.accepted_rows).toBe(2);

    const processing = ok<{ items: TaskView[] }>(
      call('GET', '/api/v1/batches/demo1/tasks', { query: { state: 'processing' } }),
    );
    expect(processing.items.map((t) => t.fact_id)).toEqual(expect.arrayContaining(['N0002', 'N0200', 'N0201']));

    fail(call('POST', '/api/v1/batches/demo1/tasks', { body: { tasks: [{ row_seq: 1, fact_id: 'N0200', task_text: '重复' }] } }), 'E_VALIDATION');
  });

  it('游标分页每页只返回匹配行', () => {
    const p1 = ok<{ items: TaskView[]; next_cursor: string | null }>(
      call('GET', '/api/v1/batches/demo1/tasks', { query: { limit: '1' } }),
    );
    expect(p1.items).toHaveLength(1);
    expect(p1.next_cursor).toBe('1');

    const p2 = ok<{ items: TaskView[] }>(call('GET', '/api/v1/batches/demo1/tasks', { query: { limit: '1', cursor: '1' } }));
    expect(p2.items).toHaveLength(1);
    expect(p2.items[0].task_id).not.toBe(p1.items[0].task_id);
  });

  it('未知用户态返回 E_VALIDATION，而不是静默忽略', () => {
    fail(call('GET', '/api/v1/batches/demo1/tasks', { query: { state: 'wat' } }), 'E_VALIDATION');
  });

  it('阶段操作：暂停后可恢复，停止进入 cancelling', () => {
    const paused = ok<{ stage: string }>(call('POST', '/api/v1/batches/demo1/pause'));
    expect(paused.stage).toBe('paused');
    fail(call('POST', '/api/v1/batches/demo1/pause'), 'E_CONFLICT');

    const resumed = ok<{ stage: string }>(call('POST', '/api/v1/batches/demo1/resume'));
    expect(resumed.stage).toBe('running');

    const stopped = ok<{ stage: string }>(call('POST', '/api/v1/batches/demo1/stop'));
    expect(stopped.stage).toBe('cancelling');
  });

  it('批次详情带计数与进度', () => {
    const detail = ok<BatchDetail>(call('GET', '/api/v1/batches/demo1'));
    expect(detail.counts.total).toBe(4);
    expect(detail.rigor).toBe('full');
    expect(detail.progress).toBeCloseTo(1 / 4);
  });
});

describe('演示世界 · 标注任务', () => {
  function findTask(factId: string): TaskView {
    return ok<TaskView>(call('GET', '/api/v1/tasks', { query: { batch_id: 'demo1', fact_id: factId } }));
  }

  it('编辑新建人工版本，状态回到待人工确认', () => {
    const task = findTask('N0004'); // verify_failed，无结果
    const before = task.version;
    const patched = ok<TaskView>(
      call('PATCH', `/api/v1/tasks/${task.task_id}`, {
        body: { adoption_status: 'adopt', explanation: '人工确认' },
      }),
    );
    expect(patched.status).toBe('confirm_queued');
    expect(patched.version).toBe(before + 1);
    expect(patched.explanation).toBe('人工确认');
  });

  it('改写但改写内容为空返回 E_VALIDATION', () => {
    const task = findTask('N0001');
    const res = call('PATCH', `/api/v1/tasks/${task.task_id}`, {
      body: { adoption_status: 'rewrite', rewritten_claim: '  ' },
    });
    expect(res.body.code).toBe('E_VALIDATION');
  });

  it('删除回退到上一版本；再次删除才移除任务', () => {
    const task = findTask('N0003'); // finish
    ok<TaskView>(call('PATCH', `/api/v1/tasks/${task.task_id}`, { body: { explanation: '改一版', confirm: true } }));
    const restored = ok<{ restored: boolean; deleted: boolean; status: string | null }>(
      call('DELETE', `/api/v1/tasks/${task.task_id}`),
    );
    expect(restored).toEqual({ task_id: task.task_id, deleted: true, restored: true, status: 'finish' });

    const gone = ok<{ restored: boolean }>(call('DELETE', `/api/v1/tasks/${task.task_id}`));
    expect(gone.restored).toBe(false);
    fail(call('GET', `/api/v1/tasks/${task.task_id}`), 'E_NOT_FOUND');
  });

  it('重试不改档、扣额度；处理中的任务不可重试', () => {
    const failed = findTask('N0004');
    const retried = ok<{ status: string; quota: { task_remaining: number } }>(
      call('POST', `/api/v1/tasks/${failed.task_id}/retry`, { body: {} }),
    );
    expect(retried.status).toBe('verify_queued');
    expect(retried.quota.task_remaining).toBeLessThan(3);

    const processing = findTask('N0002');
    fail(call('POST', `/api/v1/tasks/${processing.task_id}/retry`, { body: {} }), 'E_CONFLICT');
  });

  it('重新核查新建版本并扣费，处理中冲突', () => {
    const task = findTask('N0003');
    const balanceBefore = ok<{ balance: number }>(call('GET', '/api/v1/credits/balance')).balance;
    const out = ok<{ attempt: number; previous_attempt: number; charged_units_estimate: number }>(
      call('POST', `/api/v1/tasks/${task.task_id}/recheck`, { body: { rigor: 'norm' } }),
    );
    expect(out.attempt).toBe(0);
    expect(out.charged_units_estimate).toBe(4);
    expect(ok<{ balance: number }>(call('GET', '/api/v1/credits/balance')).balance).toBe(balanceBefore - 4);

    const ledger = ok<{ items: Array<{ type: string; delta: number }> }>(call('GET', '/api/v1/credits/ledger'));
    expect(ledger.items[0]).toMatchObject({ type: 'consume', delta: -4 });

    const processing = findTask('N0002');
    fail(call('POST', `/api/v1/tasks/${processing.task_id}/recheck`, { body: {} }), 'E_CONFLICT');
  });

  it('反馈不被助手来源覆盖人工结论', () => {
    const task = findTask('N0001');
    const ev = task.evidence_links[0];
    const human = ok<{ updated: number }>(
      call('POST', '/api/v1/feedback', {
        body: { items: [{ task_id: task.task_id, content_id: ev.content_id, feedback: 'related', source: 'human' }] },
      }),
    );
    expect(human.updated).toBe(1);

    const copilot = ok<{ updated: number; skipped: number; results: Array<{ code?: string }> }>(
      call('POST', '/api/v1/feedback', {
        body: { items: [{ task_id: task.task_id, content_id: ev.content_id, feedback: 'unrelated', source: 'copilot' }] },
      }),
    );
    expect(copilot.updated).toBe(0);
    expect(copilot.skipped).toBe(1);
    expect(copilot.results[0].code).toBe('E_CONFLICT');
  });

  it('导出按 row_seq 排序并标记 seq_ok', () => {
    const out = ok<{ total: number; seq_ok: boolean; rows: Array<{ fact_id: string; row_seq: number }> }>(
      call('GET', '/api/v1/batches/demo1/export-data'),
    );
    expect(out.total).toBe(4);
    expect(out.seq_ok).toBe(true);
    expect(out.rows.map((r) => r.fact_id)).toEqual(['N0001', 'N0002', 'N0003', 'N0004']);
  });

  it('未知资源返回 E_NOT_FOUND', () => {
    fail(call('GET', '/api/v1/tasks/at_nope'), 'E_NOT_FOUND');
    fail(call('GET', '/api/v1/batches/nope'), 'E_NOT_FOUND');
  });
});
