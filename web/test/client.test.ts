import { describe, expect, it } from 'vitest';
import {
  buildQuery,
  createClient,
  newIdempotencyKey,
  resolveClientConfig,
  type DemoRequest,
  type Envelope,
} from '../shared/api/client';
import { createSessionStore } from '../shared/api/session';
import { ApiError } from '../shared/api/errors';

function jsonResponse(status: number, body: Envelope): Response {
  return { status, json: async () => body } as unknown as Response;
}

function memoryStore() {
  return createSessionStore(null);
}

describe('resolveClientConfig', () => {
  it('缺省进入演示模式，忽略 origin', () => {
    expect(resolveClientConfig('', 'http://127.0.0.1:5173')).toEqual({ mode: 'demo', baseUrl: '' });
  });

  it('?api=demo 显式进入演示，即使默认是 live', () => {
    expect(resolveClientConfig('?api=demo', 'http://localhost:5173', 'live')).toEqual({
      mode: 'demo',
      baseUrl: '',
    });
  });

  it('无参数时使用传入的默认模式', () => {
    expect(resolveClientConfig('', 'http://localhost:5173', 'live')).toEqual({
      mode: 'live',
      baseUrl: 'http://localhost:5173',
    });
  });

  it('?api=live 使用同源，apiBase 覆盖并去掉尾斜杠', () => {
    expect(resolveClientConfig('?api=live', 'http://localhost:5173')).toEqual({
      mode: 'live',
      baseUrl: 'http://localhost:5173',
    });
    expect(resolveClientConfig('?api=live&apiBase=http://127.0.0.1:18080/', 'http://localhost')).toEqual({
      mode: 'live',
      baseUrl: 'http://127.0.0.1:18080',
    });
  });
});

describe('buildQuery', () => {
  it('跳过空值、数组按逗号拼接', () => {
    expect(buildQuery({ a: 1, b: '', c: null, d: undefined, e: ['x', 2] })).toBe('?a=1&e=x%2C2');
    expect(buildQuery()).toBe('');
  });
});

describe('createClient（真实模式）', () => {
  it('成功包络解包 data，并带上 JWT', async () => {
    const calls: Array<{ url: string; init?: RequestInit }> = [];
    const session = memoryStore();
    session.setAuth({ accessToken: 'access-1', refreshToken: 'refresh-1' });
    const client = createClient({
      mode: 'live',
      baseUrl: 'http://api.test',
      session,
      fetchImpl: async (url, init) => {
        calls.push({ url, init });
        return jsonResponse(200, { code: 'OK', message: '成功', data: { user_id: 'u_1' } });
      },
    });

    const data = await client.call('GET /api/v1/me');
    expect(data).toEqual({ user_id: 'u_1' });
    expect(calls[0].url).toBe('http://api.test/api/v1/me');
    expect((calls[0].init?.headers as Record<string, string>).Authorization).toBe('Bearer access-1');
  });

  it('401 时用 refresh 换 token 并重试一次', async () => {
    const flows: string[] = [];
    const session = memoryStore();
    session.setAuth({ accessToken: 'old', refreshToken: 'refresh-1' });
    const client = createClient({
      mode: 'live',
      baseUrl: '',
      session,
      fetchImpl: async (url, init) => {
        const auth = (init?.headers as Record<string, string> | undefined)?.Authorization;
        flows.push(`${init?.method} ${url} ${auth ?? ''}`);
        if (url === '/api/v1/auth/refresh') {
          return jsonResponse(200, {
            code: 'OK',
            message: '成功',
            data: { access_token: 'new', refresh_token: 'refresh-2' },
          });
        }
        if (auth === 'Bearer old') {
          return jsonResponse(401, { code: 'E_UNAUTHORIZED', message: '未认证', data: null });
        }
        return jsonResponse(200, { code: 'OK', message: '成功', data: { ok: true } });
      },
    });

    await expect(client.call('GET /api/v1/me')).resolves.toEqual({ ok: true });
    expect(flows).toEqual(['GET /api/v1/me Bearer old', 'POST /api/v1/auth/refresh ', 'GET /api/v1/me Bearer new']);
    expect(session.get().refreshToken).toBe('refresh-2');
  });

  it('业务错误抛 ApiError，带 code / fields', async () => {
    const client = createClient({
      mode: 'live',
      baseUrl: '',
      session: memoryStore(),
      fetchImpl: async () =>
        jsonResponse(400, {
          code: 'E_VALIDATION',
          message: '参数错误',
          data: { fields: { email: '必填' } },
          trace_id: 'tr_1',
        }),
    });

    await expect(client.call('POST /api/v1/auth/login', { body: { email: '', password: '' }, auth: 'none' })).rejects.toMatchObject({
      code: 'E_VALIDATION',
      status: 400,
      traceId: 'tr_1',
    });

    try {
      await client.call('POST /api/v1/auth/login', { body: {}, auth: 'none' });
    } catch (err) {
      expect(err).toBeInstanceOf(ApiError);
      expect((err as ApiError).fields).toEqual({ email: '必填' });
    }
  });

  it('幂等接口带 Idempotency-Key', async () => {
    let key: string | undefined;
    const client = createClient({
      mode: 'live',
      baseUrl: '',
      session: memoryStore(),
      fetchImpl: async (_url, init) => {
        key = (init?.headers as Record<string, string>)['Idempotency-Key'];
        return jsonResponse(200, { code: 'OK', message: '成功', data: {} });
      },
    });
    await client.call('POST /api/v1/batches', { body: { batch_name: 'x' }, idempotent: true });
    expect(key).toMatch(/[0-9a-z-]{8,}/i);
    expect(newIdempotencyKey()).not.toBe(newIdempotencyKey());
  });

  it('网络异常折叠为 E_NETWORK', async () => {
    const client = createClient({
      mode: 'live',
      baseUrl: '',
      session: memoryStore(),
      fetchImpl: async () => {
        throw new TypeError('failed to fetch');
      },
    });
    await expect(client.call('GET /api/v1/me')).rejects.toMatchObject({ code: 'E_NETWORK', status: 0 });
  });
});

describe('createClient（演示模式）', () => {
  it('交给演示适配器应答，仍然解包包络', async () => {
    const seen: DemoRequest[] = [];
    const client = createClient({
      mode: 'demo',
      baseUrl: '',
      session: memoryStore(),
      demo: (req) => {
        seen.push(req);
        return { status: 200, body: { code: 'OK', message: '成功', data: { demo: true } } };
      },
    });
    await expect(client.call('GET /api/v1/keys', { query: { limit: 1 } })).resolves.toEqual({ demo: true });
    expect(seen[0].query).toEqual({ limit: '1' });
  });

  it('缺少路径参数直接失败（不发请求）', async () => {
    const client = createClient({
      mode: 'demo',
      baseUrl: '',
      session: memoryStore(),
      demo: () => {
        throw new Error('不应调用');
      },
    });
    await expect(client.call('GET /api/v1/tasks/:task')).rejects.toThrow('缺少路径参数');
  });
});
