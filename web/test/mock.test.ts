/**
 * Router behaviour of the demo adapter: the paths the three pages actually call
 * must answer in the shape 06 §2 documents.
 */
import { beforeEach, describe, expect, it } from 'vitest';
import { createMockWorld } from '@shared/mock/router';
import { route } from '@shared/mock/router';
import type { DemoWorld } from '@shared/mock/world';

const USER = { Authorization: 'Bearer user' };
const ADMIN = { Authorization: 'Bearer admin' };
const KEY = { 'X-Api-Key': 'ak_live_demo' };

let world: DemoWorld;
beforeEach(() => {
  world = createMockWorld();
});

function call(method: string, path: string, opts: { headers?: Record<string, string>; query?: string; body?: unknown } = {}) {
  const url = new URL(path, 'http://demo.local');
  return route(world, method, url.pathname, new URLSearchParams(opts.query || ''), opts.headers || {}, opts.body);
}

describe('auth', () => {
  it('answers the signup policy without auth', () => {
    const res = call('GET', '/auth/signup-policy');
    expect(res.ok).toBe(true);
    expect(res.body).toHaveProperty('require_invite_code');
  });

  it('never says which credential was wrong', () => {
    const res = call('POST', '/auth/login', { body: { email: 'nobody@example.com', password: 'x' } });
    expect(res.status).toBe(401);
    expect((res.body as any).code).toBe('E_UNAUTHORIZED');
  });

  it('logs the seeded cobuilder in', () => {
    const res = call('POST', '/auth/login', { body: { email: 'invitee@example.com', password: 'Passw0rd!2026' } });
    expect(res.status).toBe(200);
    expect((res.body as any).rigors).toContain('lite');
  });
});

describe('tasks', () => {
  it('creates a page task idempotently', () => {
    const first = call('POST', '/tasks', { headers: KEY, body: { source: 'page', external_task_id: 'T-1' } });
    expect((first.body as any).created).toBe(true);
    const second = call('POST', '/tasks', { headers: KEY, body: { source: 'page', external_task_id: 'T-1' } });
    expect((second.body as any).created).toBe(false);
  });

  it('filters items by user state on the server side', () => {
    const res = call('GET', '/tasks/t_DEMO208272/items', { headers: KEY, query: 'state=pending' });
    const items = (res.body as any).items as any[];
    expect(items.length).toBeGreaterThan(0);
    for (const it of items) expect(it.state).toBe('pending');
  });

  it('reports the four user states only', () => {
    const res = call('GET', '/tasks/t_DEMO208272/items', { headers: KEY });
    const states = new Set(((res.body as any).items as any[]).map((it) => it.state));
    for (const s of states) expect(['processing', 'pending', 'done', 'archived']).toContain(s);
  });
});

describe('items', () => {
  it('hides argument/provider from the user projection', () => {
    const res = call('GET', '/items/it_u_DEMO0001_208272_N0021', { headers: KEY });
    const body = res.body as any;
    expect(body).not.toHaveProperty('argument');
    expect(body).not.toHaveProperty('provider');
    expect(body).not.toHaveProperty('prompt_version');
  });

  it('answers unknown items with E_NOT_FOUND, not 403', () => {
    const res = call('GET', '/items/it_missing_000', { headers: KEY });
    expect(res.status).toBe(404);
    expect((res.body as any).code).toBe('E_NOT_FOUND');
  });

  it('rejects an invalid adoption status', () => {
    const res = call('PATCH', '/items/it_u_DEMO0001_208272_N0021', {
      headers: KEY,
      body: { adoption_status: 'not-a-state' },
    });
    expect(res.status).toBe(400);
    expect((res.body as any).code).toBe('E_VALIDATION');
  });
});

describe('admin', () => {
  it('forbids a non-admin session with E_FORBIDDEN', () => {
    const res = call('GET', '/admin/v1/stats', { headers: USER });
    expect(res.status).toBe(403);
    expect((res.body as any).code).toBe('E_FORBIDDEN');
  });

  it('serves the dashboard to an admin', () => {
    const res = call('GET', '/admin/v1/stats', { headers: ADMIN });
    expect(res.status).toBe(200);
    expect((res.body as any).counts).toBeDefined();
  });

  it('exposes argument on the admin item view (05 §2.9)', () => {
    const res = call('GET', '/admin/v1/items/it_u_DEMO0001_208272_N0021', { headers: ADMIN });
    expect(res.body as any).toHaveProperty('argument');
  });
});

describe('budget and quota', () => {
  it('refuses a recheck below the critical threshold', () => {
    world.user.balance = 0;
    const res = call('POST', '/items/it_u_DEMO0001_208272_N0021/recheck', { headers: KEY });
    expect(res.status).toBe(402);
    expect((res.body as any).code).toBe('E_QUOTA_EXCEEDED');
  });
});
