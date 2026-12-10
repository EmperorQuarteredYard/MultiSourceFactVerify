// 演示适配器与契约样本的一致性：只校验形状（字段是否存在、类型是否对），不比对业务值。
import { describe, expect, it } from 'vitest';
import { DemoWorld } from '../shared/mock/world';
import { samplesByOp } from '../shared/mock/contracts.js';
import type { DemoRequest, DemoResponse } from '../shared/api/client';

const NOW = () => new Date('2026-12-10T08:00:00Z');

type Sample = { id: string; status: number; code: string; data: unknown };

const OP_SAMPLES = samplesByOp as unknown as Record<string, Sample[]>;

function sample(op: string, id?: string): Sample {
  const list = OP_SAMPLES[op];
  expect(list, `契约里没有 ${op}`).toBeTruthy();
  const found = id ? list.find((s) => s.id === id) : list.find((s) => s.code === 'OK');
  expect(found, `契约里没有 ${op} / ${id ?? 'OK'}`).toBeTruthy();
  return found!;
}

/** 递归校验形状：`<number>` 等占位符按类型比对；其余原始值只比类型。 */
function shapeErrors(template: unknown, actual: unknown, path = '$'): string[] {
  // 契约样本只能证明「某个真实值」；可空字段（如 adoption_status）这里按通配处理。
  if (actual === null || template === null) return [];
  if (typeof template === 'string') {
    const placeholder = /^<([a-z_]+)>$/.exec(template);
    if (placeholder) {
      const kind = placeholder[1];
      const ok = kind === 'number' ? typeof actual === 'number' : kind === 'bool' || kind === 'boolean' ? typeof actual === 'boolean' : typeof actual === 'string';
      return ok ? [] : [`${path}: 期望 ${kind}，实际 ${typeof actual}`];
    }
    return typeof actual === 'string' ? [] : [`${path}: 期望 string，实际 ${typeof actual}`];
  }
  if (typeof template === 'number') return typeof actual === 'number' ? [] : [`${path}: 期望 number`];
  if (typeof template === 'boolean') return typeof actual === 'boolean' ? [] : [`${path}: 期望 boolean`];
  if (Array.isArray(template)) {
    if (!Array.isArray(actual)) return [`${path}: 期望数组`];
    if (!template.length) return [];
    return actual.flatMap((item, i) => shapeErrors(template[0], item, `${path}[${i}]`));
  }
  if (typeof template === 'object') {
    if (!actual || typeof actual !== 'object') return [`${path}: 期望对象`];
    return Object.entries(template as Record<string, unknown>).flatMap(([key, value]) =>
      shapeErrors(value, (actual as Record<string, unknown>)[key], `${path}.${key}`),
    );
  }
  return [];
}

function expectShape(op: string, data: unknown, id?: string) {
  const expected = sample(op, id).data;
  expect(expected).not.toBeNull();
  expect(shapeErrors(expected, data), `${op} 形状与契约不一致`).toEqual([]);
}

describe('演示适配器与契约形状一致', () => {
  const world = new DemoWorld({ now: NOW });
  const call = (method: string, path: string, body: unknown = null): DemoResponse =>
    world.handle({ method, path, query: {}, headers: {}, body } satisfies DemoRequest);
  const dataOf = (res: DemoResponse) => {
    expect(res.body.code).toBe('OK');
    return res.body.data;
  };

  it('登录 / me / 偏好', () => {
    expectShape('POST /api/v1/auth/login', dataOf(call('POST', '/api/v1/auth/login', { email: 'demo@example.com', password: 'Passw0rd!' })));
    expectShape('GET /api/v1/me', dataOf(call('GET', '/api/v1/me')));
    expectShape('GET /api/v1/auth/signup-policy', dataOf(call('GET', '/api/v1/auth/signup-policy')));
  });

  it('批次列表 / 详情 / 创建 / 入库', () => {
    expectShape('GET /api/v1/batches', dataOf(call('GET', '/api/v1/batches')));
    expectShape('GET /api/v1/batches/:batch', dataOf(call('GET', '/api/v1/batches/demo1')));
    expectShape('POST /api/v1/batches', dataOf(call('POST', '/api/v1/batches', { batch_name: '形状校验' })));
    expectShape(
      'POST /api/v1/batches/:batch/tasks',
      dataOf(call('POST', '/api/v1/batches/demo1/tasks', { tasks: [{ row_seq: 1, fact_id: 'N9001', task_text: '陈述' }] })),
    );
    expectShape('POST /api/v1/batches/:batch/stop', dataOf(call('POST', '/api/v1/batches/demo1/stop')));
  });

  it('标注任务列表 / 详情 / 编辑 / 版本', () => {
    expectShape('GET /api/v1/batches/:batch/tasks', dataOf(call('GET', '/api/v1/batches/demo1/tasks')));
    expectShape('GET /api/v1/tasks/:task', dataOf(call('GET', '/api/v1/tasks/at_demo0001')));
    expectShape(
      'PATCH /api/v1/tasks/:task',
      dataOf(call('PATCH', '/api/v1/tasks/at_demo0001', { adoption_status: 'adopt', explanation: '人工' })),
    );
    expectShape('GET /api/v1/tasks/:task/versions', dataOf(call('GET', '/api/v1/tasks/at_demo0001/versions')));
    expectShape('POST /api/v1/tasks/:task/retry', dataOf(call('POST', '/api/v1/tasks/at_demo0004/retry', {})));
    expectShape('DELETE /api/v1/tasks/:task', dataOf(call('DELETE', '/api/v1/tasks/at_demo0003')));
  });

  it('积分 / 流水 / 消费 / 导出', () => {
    expectShape('GET /api/v1/credits/balance', dataOf(call('GET', '/api/v1/credits/balance')));
    expectShape('GET /api/v1/credits/ledger', dataOf(call('GET', '/api/v1/credits/ledger')));
    expectShape('GET /api/v1/credits/consume', dataOf(call('GET', '/api/v1/credits/consume')));
    expectShape('GET /api/v1/batches/:batch/export-data', dataOf(call('GET', '/api/v1/batches/demo1/export-data')));
    expectShape('GET /api/v1/batches/:batch/stats', dataOf(call('GET', '/api/v1/batches/demo1/stats')));
  });

  it('Key 列表 / 创建', () => {
    expectShape('GET /api/v1/keys', dataOf(call('GET', '/api/v1/keys')));
    expectShape('POST /api/v1/keys', dataOf(call('POST', '/api/v1/keys', { note: '形状校验' })));
  });

  it('管理端接口与契约形状一致', () => {
    const adminWorld = new DemoWorld({ now: NOW });
    const callAdmin = (method: string, rawPath: string, body: unknown = null): DemoResponse => {
      const [path, qs] = rawPath.split('?');
      const query = Object.fromEntries(new URLSearchParams(qs ?? ''));
      return adminWorld.handle({ method, path, query, headers: {}, body });
    };
    const adminData = (res: DemoResponse) => {
      expect(res.body.code, JSON.stringify(res.body)).toBe('OK');
      return res.body.data;
    };
    adminData(callAdmin('POST', '/api/v1/auth/login', { email: 'admin@example.com', password: 'Passw0rd!' }));
    expectShape('GET /admin/v1/metrics', adminData(callAdmin('GET', '/admin/v1/metrics?window=24h')));
    expectShape('GET /admin/v1/provider-quota', adminData(callAdmin('GET', '/admin/v1/provider-quota')));
    expectShape('POST /admin/v1/provider-quota/fallback', adminData(callAdmin('POST', '/admin/v1/provider-quota/fallback', { enable: true, reason: '测试' })));
    expectShape('GET /admin/v1/tool-usage', adminData(callAdmin('GET', '/admin/v1/tool-usage')));
    expectShape('GET /admin/v1/tool-calls', adminData(callAdmin('GET', '/admin/v1/tool-calls?limit=10')));
    expectShape('GET /admin/v1/model-calls', adminData(callAdmin('GET', '/admin/v1/model-calls?limit=10')));
    expectShape('GET /admin/v1/cost-summary', adminData(callAdmin('GET', '/admin/v1/cost-summary?window=7d')));
    expectShape('GET /admin/v1/reconcile', adminData(callAdmin('GET', '/admin/v1/reconcile')));
    expectShape('GET /admin/v1/users', adminData(callAdmin('GET', '/admin/v1/users')));
    expectShape('GET /admin/v1/batches', adminData(callAdmin('GET', '/admin/v1/batches')));
    expectShape('GET /admin/v1/tasks', adminData(callAdmin('GET', '/admin/v1/tasks')));
    expectShape('GET /admin/v1/invite-codes', adminData(callAdmin('GET', '/admin/v1/invite-codes')));
    expectShape('GET /admin/v1/signup-policy', adminData(callAdmin('GET', '/admin/v1/signup-policy')));
    expectShape('GET /admin/v1/signup-risk-events', adminData(callAdmin('GET', '/admin/v1/signup-risk-events')));
    expectShape('GET /admin/v1/prompt-versions', adminData(callAdmin('GET', '/admin/v1/prompt-versions')));
    expectShape('GET /admin/v1/domain-rules', adminData(callAdmin('GET', '/admin/v1/domain-rules')));
    expectShape('GET /admin/v1/fetch-cache', adminData(callAdmin('GET', '/admin/v1/fetch-cache')));
    expectShape('GET /admin/v1/task-budget', adminData(callAdmin('GET', '/admin/v1/task-budget')));
    expectShape('GET /admin/v1/audit', adminData(callAdmin('GET', '/admin/v1/audit')));
    expectShape('GET /admin/v1/tasks/:task_id', adminData(callAdmin('GET', '/admin/v1/tasks/at_demo0001')));
    expectShape('GET /admin/v1/users/:user_id', adminData(callAdmin('GET', '/admin/v1/users/u_demo0002')));
    expectShape('POST /admin/v1/credits/grant', adminData(callAdmin('POST', '/admin/v1/credits/grant', { user_id: 'u_demo0002', credits: 10, reason: '测试' })));
  });

  it('错误包络与契约一致（code + data=null + trace_id）', () => {
    const res = call('GET', '/api/v1/tasks/at_nope');
    expect(res.body.code).toBe('E_NOT_FOUND');
    expect(res.body.data).toBeNull();
    expect(res.body.trace_id).toBeTruthy();
  });
});
