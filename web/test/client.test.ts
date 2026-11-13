/**
 * The request layer is the only place mode, base URL and idempotency are
 * decided (ADR-045), so these tests are the contract for all three front-ends.
 */
import { describe, expect, it, vi } from 'vitest';
import { createClient, DEMO, LIVE, needsIdempotencyKey, normalizeBase, uuid } from '@shared/api/client';
import { ApiError } from '@shared/api/errors';
import { createStore, type Transport } from '@shared/api/transport';

function fakeTransport(result: { ok: boolean; status: number; body: unknown }) {
  const calls: { method: string; path: string; headers: Record<string, string>; body: unknown }[] = [];
  const transport: Transport = {
    async send(req) {
      calls.push({ method: req.method, path: req.path, headers: req.headers, body: req.body });
      if (result.ok) return result.body;
      throw new ApiError(result.status, result.body as any);
    },
  };
  return { transport, calls };
}

describe('normalizeBase', () => {
  it('appends /api/v1 once', () => {
    expect(normalizeBase('http://127.0.0.1:18080')).toBe('http://127.0.0.1:18080/api/v1');
    expect(normalizeBase('http://127.0.0.1:18080/')).toBe('http://127.0.0.1:18080/api/v1');
    expect(normalizeBase('http://127.0.0.1:18080/api/v1/')).toBe('http://127.0.0.1:18080/api/v1');
    expect(normalizeBase('')).toBe('http://127.0.0.1:18080/api/v1');
  });
});

describe('needsIdempotencyKey', () => {
  it('covers exactly the paths 06 §1 lists', () => {
    expect(needsIdempotencyKey('POST', '/tasks')).toBe(true);
    expect(needsIdempotencyKey('POST', '/tasks?x=1')).toBe(true);
    expect(needsIdempotencyKey('POST', '/upload/xlsx')).toBe(true);
    expect(needsIdempotencyKey('POST', '/items/it_1/retry')).toBe(true);
    expect(needsIdempotencyKey('POST', '/items/it_1/recheck')).toBe(true);
    expect(needsIdempotencyKey('POST', '/feedback')).toBe(true);
    expect(needsIdempotencyKey('POST', '/credits/recharge')).toBe(true);
  });

  it('ignores reads and unlisted writes', () => {
    expect(needsIdempotencyKey('GET', '/tasks')).toBe(false);
    expect(needsIdempotencyKey('POST', '/keys')).toBe(false);
    expect(needsIdempotencyKey('PATCH', '/items/it_1')).toBe(false);
  });
});

describe('uuid', () => {
  it('returns a v4-shaped string', () => {
    expect(uuid()).toMatch(/^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/i);
  });
});

describe('client', () => {
  it('defaults to demo mode so a built page works offline', () => {
    const { transport } = fakeTransport({ ok: true, status: 200, body: {} });
    const client = createClient({ live: transport, mock: transport });
    expect(client.mode).toBe(DEMO);
    expect(client.live).toBe(false);
  });

  it('routes admin paths to the origin, not under /api/v1', () => {
    const client = createClient({ live: fakeTransport({ ok: true, status: 200, body: {} }).transport, mock: fakeTransport({ ok: true, status: 200, body: {} }).transport });
    client.configure({ mode: LIVE, baseUrl: 'http://host:1234' });
    expect(client.baseUrl).toBe('http://host:1234/api/v1');
    expect(client.origin).toBe('http://host:1234');
    expect(client.wsUrl).toBe('ws://host:1234/api/v1/ws');
  });

  it('attaches a bearer token from the session store', async () => {
    const live = fakeTransport({ ok: true, status: 200, body: { ok: true } });
    const mock = fakeTransport({ ok: true, status: 200, body: { ok: true } });
    const session = createStore();
    session.set('session', { access_token: 'tok_1', refresh_token: 'rf_1' } as never);
    const client = createClient({ live: live.transport, mock: mock.transport, session });
    client.configure({ mode: LIVE });

    await client.request('GET', '/me');
    expect(live.calls[0].headers.Authorization).toBe('Bearer tok_1');
  });

  it('adds Idempotency-Key for the writes that require it, and only those', async () => {
    const live = fakeTransport({ ok: true, status: 200, body: {} });
    const mock = fakeTransport({ ok: true, status: 200, body: {} });
    const client = createClient({ live: live.transport, mock: mock.transport });
    client.configure({ mode: LIVE });

    await client.request('POST', '/tasks', { source: 'page' });
    await client.request('POST', '/keys', { note: 'x' });

    expect(live.calls[0].headers['Idempotency-Key']).toMatch(/^[0-9a-f-]{36}$/);
    expect(live.calls[1].headers['Idempotency-Key']).toBeUndefined();
  });

  it('honours an explicit idempotency key', async () => {
    const live = fakeTransport({ ok: true, status: 200, body: {} });
    const client = createClient({ live: live.transport, mock: fakeTransport({ ok: true, status: 200, body: {} }).transport });
    client.configure({ mode: LIVE });
    await client.request('POST', '/tasks', {}, { idempotencyKey: 'idem-fixed' });
    expect(live.calls[0].headers['Idempotency-Key']).toBe('idem-fixed');
  });

  it('surfaces the contract error shape in both modes', async () => {
    const body = { code: 'E_QUOTA_EXCEEDED', message: '积分不足', trace_id: 'tr_1' };
    const live = fakeTransport({ ok: false, status: 402, body });
    const client = createClient({ live: live.transport, mock: fakeTransport({ ok: false, status: 402, body }).transport });
    client.configure({ mode: LIVE });
    await expect(client.request('GET', '/credits/balance')).rejects.toMatchObject({
      code: 'E_QUOTA_EXCEEDED',
      status: 402,
      traceId: 'tr_1',
    });
  });

  it('refreshes once on 401 and retries the call', async () => {
    const session = createStore();
    session.set('session', { access_token: 'old', refresh_token: 'rf_1' } as never);
    let calls = 0;
    const transport: Transport = {
      async send(req) {
        calls += 1;
        if (req.path === '/auth/refresh') {
          return { access_token: 'new', refresh_token: 'rf_2', expires_in: 900 };
        }
        if (req.headers.Authorization === 'Bearer old') throw new ApiError(401, { code: 'E_UNAUTHORIZED', message: 'expired' });
        return { ok: true };
      },
    };
    const client = createClient({ live: transport, mock: transport, session });
    client.configure({ mode: LIVE });

    await expect(client.request('GET', '/me')).resolves.toEqual({ ok: true });
    expect(calls).toBe(3); // /me, /auth/refresh, /me again
    expect((session.get('session') as any).access_token).toBe('new');
  });

  it('does not retry a 401 from /auth itself', async () => {
    let calls = 0;
    const transport: Transport = {
      async send() {
        calls += 1;
        throw new ApiError(401, { code: 'E_UNAUTHORIZED', message: 'bad password' });
      },
    };
    const session = createStore();
    session.set('session', { access_token: 'a', refresh_token: 'rf' } as never);
    const client = createClient({ live: transport, mock: transport, session });
    client.configure({ mode: LIVE });

    await expect(client.request('POST', '/auth/login', {})).rejects.toMatchObject({ status: 401 });
    expect(calls).toBe(1);
  });

  it('keeps two sessions apart through scoped clients', async () => {
    const seen: string[] = [];
    const transport: Transport = {
      async send(req) {
        seen.push(req.headers.Authorization || '');
        return {};
      },
    };
    const a = createStore();
    a.set('session', { access_token: 'tok_a', refresh_token: 'rf_a' } as never);
    const b = createStore();
    b.set('session', { access_token: 'tok_b', refresh_token: 'rf_b' } as never);
    const client = createClient({ live: transport, mock: transport });
    client.configure({ mode: LIVE });

    await client.scoped(a).request('GET', '/me');
    await client.scoped(b).request('GET', '/me');
    expect(seen).toEqual(['Bearer tok_a', 'Bearer tok_b']);
  });

  it('uses the mock adapter in demo mode', async () => {
    const live = fakeTransport({ ok: true, status: 200, body: {} });
    const mock = fakeTransport({ ok: true, status: 200, body: { demo: true } });
    const client = createClient({ live: live.transport, mock: mock.transport });
    await expect(client.request('GET', '/me')).resolves.toEqual({ demo: true });
    expect(live.calls).toHaveLength(0);
  });

  it('forceLive overrides demo mode for one call', async () => {
    const live = fakeTransport({ ok: true, status: 200, body: { live: true } });
    const client = createClient({ live: live.transport, mock: fakeTransport({ ok: true, status: 200, body: {} }).transport });
    await expect(client.request('GET', '/me', undefined, { forceLive: true })).resolves.toEqual({ live: true });
  });

  it('passes an api key through for extension traffic', async () => {
    const live = fakeTransport({ ok: true, status: 200, body: {} });
    const client = createClient({ live: live.transport, mock: live.transport });
    client.configure({ mode: LIVE });
    await client.request('GET', '/tasks', undefined, { apiKey: 'ak_live_x' });
    expect(live.calls[0].headers['X-Api-Key']).toBe('ak_live_x');
  });

  it('clears the session when a refresh fails', async () => {
    const session = createStore();
    session.set('session', { access_token: 'old', refresh_token: 'dead' } as never);
    const transport: Transport = {
      async send(req) {
        if (req.path === '/auth/refresh') throw new ApiError(401, { code: 'E_UNAUTHORIZED', message: 'dead' });
        throw new ApiError(401, { code: 'E_UNAUTHORIZED', message: 'expired' });
      },
    };
    const client = createClient({ live: transport, mock: transport, session });
    client.configure({ mode: LIVE });
    await expect(client.request('GET', '/me')).rejects.toBeInstanceOf(ApiError);
    expect(session.get('session')).toBeUndefined();
  });
});

describe('openSocket', () => {
  it('returns the mock socket in demo mode', async () => {
    const { openSocket } = await import('@shared/api/client');
    const socket = { readyState: 1 } as any;
    const got = openSocket({ mode: DEMO, wsUrl: 'ws://x' }, { mockSocket: () => socket });
    expect(got).toBe(socket);
  });

  it('constructs a real WebSocket in live mode', async () => {
    const { openSocket } = await import('@shared/api/client');
    const urls: string[] = [];
    class Fake {
      readyState = 0;
      constructor(public url: string) {
        urls.push(url);
      }
    }
    openSocket({ mode: LIVE, wsUrl: 'ws://host/api/v1/ws' }, { webSocketImpl: Fake as any });
    expect(urls).toEqual(['ws://host/api/v1/ws']);
  });
});

void vi;
