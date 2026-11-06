'use strict';

/**
 * 共享请求层测试（ALPHA-PLAN H-1 / H-4）。
 *
 * 这里只测「请求层自己做的决定」：模式切换、路径拼接、幂等键、401 后的
 * refresh 与不 refresh 的边界、scoped 会话隔离。业务语义由 mock 测试与
 * `live.test.js` 覆盖。
 */

const test = require('node:test');
const assert = require('node:assert/strict');

const client = require('../shared/api/client.js');
const S = require('../shared/mock/scenario.js');

/** Minimal in-memory ui.store() stand-in. */
function memStore(initial) {
  const data = Object.assign({}, initial || {});
  return {
    get: (k, fallback) => (k in data ? data[k] : fallback),
    set: (k, v) => { data[k] = v; },
    remove: (k) => { delete data[k]; },
    _data: data,
  };
}

/** A mock handle with the same `route` contract install() produces. */
function fakeMock() {
  const calls = [];
  return {
    calls,
    latency: 0,
    route(method, path, query, headers) {
      calls.push({ method, path, headers });
      if (path === '/boom') {
        return { ok: false, status: 400, body: { code: 'E_VALIDATION', message: 'bad' } };
      }
      return { ok: true, status: 200, body: { path, method, auth: headers.Authorization || null } };
    },
  };
}

/** A fetch stub that records requests and answers from a queue. */
function fakeFetch(responder) {
  const requests = [];
  const impl = (url, init) => {
    const entry = { url, method: init.method, headers: init.headers, body: init.body };
    requests.push(entry);
    const reply = responder(entry);
    const status = reply.status === undefined ? 200 : reply.status;
    const body = reply.body === undefined ? {} : reply.body;
    return Promise.resolve({
      ok: status >= 200 && status < 300,
      status,
      text: () => Promise.resolve(JSON.stringify(body)),
    });
  };
  impl.requests = requests;
  return impl;
}

test('base URL normalisation accepts host or versioned prefix', () => {
  assert.equal(client.normalizeBase('http://127.0.0.1:18080'), 'http://127.0.0.1:18080/api/v1');
  assert.equal(client.normalizeBase('http://127.0.0.1:18080/'), 'http://127.0.0.1:18080/api/v1');
  assert.equal(client.normalizeBase('http://h/api/v1'), 'http://h/api/v1');
  assert.equal(client.normalizeBase('http://h/api/v1/'), 'http://h/api/v1');
});

test('admin paths hang off the origin, not under /api/v1', () => {
  client.configure({ baseUrl: 'http://127.0.0.1:18080' });
  assert.equal(client.resolveUrl('/me'), 'http://127.0.0.1:18080/api/v1/me');
  assert.equal(client.resolveUrl('/admin/v1/stats'), 'http://127.0.0.1:18080/admin/v1/stats');
  assert.equal(client.config().wsUrl, 'ws://127.0.0.1:18080/api/v1/ws');
});

test('Idempotency-Key is added exactly where 06 §1 requires it', () => {
  assert.equal(client.needsIdempotencyKey('POST', '/tasks'), true);
  assert.equal(client.needsIdempotencyKey('POST', '/upload/xlsx'), true);
  assert.equal(client.needsIdempotencyKey('POST', '/feedback'), true);
  assert.equal(client.needsIdempotencyKey('POST', '/items/it_1/retry'), true);
  assert.equal(client.needsIdempotencyKey('POST', '/items/it_1/recheck'), true);
  assert.equal(client.needsIdempotencyKey('POST', '/credits/recharge'), true);
  // Reads and other writes do not need one.
  assert.equal(client.needsIdempotencyKey('GET', '/tasks'), false);
  assert.equal(client.needsIdempotencyKey('POST', '/keys'), false);
  assert.equal(client.needsIdempotencyKey('PATCH', '/items/it_1'), false);
});

test('demo mode answers in-page and never calls fetch', async () => {
  const mock = fakeMock();
  const fetchImpl = fakeFetch(() => ({ body: {} }));
  client.configure({ mode: 'demo', mock });

  const body = await client.request('GET', '/me', undefined, { fetchImpl });
  assert.equal(body.method, 'GET');
  assert.equal(body.path, '/me');
  assert.equal(fetchImpl.requests.length, 0, 'demo mode must not hit the network');

  await assert.rejects(
    () => client.request('POST', '/boom', {}, { fetchImpl }),
    (err) => err.status === 400 && err.code === 'E_VALIDATION'
  );
});

test('live mode hits fetch with the bearer token from its own session', async () => {
  const store = memStore({ session: { access_token: 'tok-a' } });
  const fetchImpl = fakeFetch(() => ({ body: { ok: true } }));
  client.configure({ mode: 'live', baseUrl: 'http://h' });
  const a = client.scoped(store);

  await a.request('GET', '/me', undefined, { fetchImpl });
  assert.equal(fetchImpl.requests.length, 1);
  assert.equal(fetchImpl.requests[0].url, 'http://h/api/v1/me');
  assert.equal(fetchImpl.requests[0].headers.Authorization, 'Bearer tok-a');
});

test('scoped sessions do not leak tokens between clients', async () => {
  const user = memStore({ session: { access_token: 'tok-user' } });
  const admin = memStore({ session: { access_token: 'tok-admin' } });
  const fetchImpl = fakeFetch(() => ({ body: {} }));
  client.configure({ mode: 'live', baseUrl: 'http://h' });

  const u = client.scoped(user);
  const a = client.scoped(admin);
  await u.request('GET', '/me', undefined, { fetchImpl });
  await a.request('GET', '/admin/v1/stats', undefined, { fetchImpl });

  assert.equal(fetchImpl.requests[0].headers.Authorization, 'Bearer tok-user');
  assert.equal(fetchImpl.requests[1].headers.Authorization, 'Bearer tok-admin');
  assert.equal(fetchImpl.requests[1].url, 'http://h/admin/v1/stats');
});

test('a write gets an Idempotency-Key; a read does not', async () => {
  const store = memStore({ session: { access_token: 't' } });
  const fetchImpl = fakeFetch(() => ({ body: {} }));
  client.configure({ mode: 'live', baseUrl: 'http://h' });
  const c = client.scoped(store);

  await c.request('POST', '/tasks', { source: 'page' }, { fetchImpl });
  await c.request('GET', '/tasks', undefined, { fetchImpl });

  assert.ok(fetchImpl.requests[0].headers['Idempotency-Key'], 'write must carry the key');
  assert.match(fetchImpl.requests[0].headers['Idempotency-Key'], /^[0-9a-f-]{36}$|^idem-/);
  assert.equal(fetchImpl.requests[1].headers['Idempotency-Key'], undefined);
});

test('an explicit idempotencyKey is used verbatim', async () => {
  const store = memStore({ session: { access_token: 't' } });
  const fetchImpl = fakeFetch(() => ({ body: {} }));
  client.configure({ mode: 'live', baseUrl: 'http://h' });
  const c = client.scoped(store);

  await c.request('POST', '/feedback', { items: [] }, { fetchImpl, idempotencyKey: 'idem-fixed' });
  assert.equal(fetchImpl.requests[0].headers['Idempotency-Key'], 'idem-fixed');
});

test('401 on a normal call refreshes once and retries with the new token', async () => {
  const store = memStore({ session: { access_token: 'old', refresh_token: 'rt-1' } });
  let calls = 0;
  const fetchImpl = fakeFetch((req) => {
    calls += 1;
    if (req.url.endsWith('/auth/refresh')) {
      return { body: { access_token: 'new', refresh_token: 'rt-2' } };
    }
    if (req.headers.Authorization === 'Bearer old') return { status: 401, body: { code: 'E_UNAUTHORIZED' } };
    return { body: { ok: true } };
  });
  client.configure({ mode: 'live', baseUrl: 'http://h' });
  client._setTransport({ fetch: fetchImpl });
  const c = client.scoped(store);

  const body = await c.request('GET', '/me');
  assert.deepEqual(body, { ok: true });
  assert.equal(calls, 3, 'original, refresh, retry');
  assert.equal(store.get('session').access_token, 'new', 'the rotated pair is stored');
  assert.equal(store.get('session').refresh_token, 'rt-2');
});

test('401 from /auth/* never triggers a refresh', async () => {
  const store = memStore({ session: { access_token: 'old', refresh_token: 'rt-1' } });
  const fetchImpl = fakeFetch(() => ({ status: 401, body: { code: 'E_UNAUTHORIZED', message: 'bad login' } }));
  client.configure({ mode: 'live', baseUrl: 'http://h' });
  const c = client.scoped(store);

  await assert.rejects(
    () => c.request('POST', '/auth/login', { email: 'a', password: 'b' }, { fetchImpl }),
    (err) => err.status === 401
  );
  // Exactly one call: no refresh attempt, and the existing session is kept.
  assert.equal(fetchImpl.requests.length, 1);
  assert.equal(store.get('session').access_token, 'old', 'a failed login must not log the page out');
});

test('a failed refresh clears the session so the page can route to login', async () => {
  const store = memStore({ session: { access_token: 'old', refresh_token: 'rt-1' } });
  const fetchImpl = fakeFetch((req) => {
    if (req.url.endsWith('/auth/refresh')) return { status: 401, body: { code: 'E_UNAUTHORIZED' } };
    return { status: 401, body: { code: 'E_UNAUTHORIZED' } };
  });
  client.configure({ mode: 'live', baseUrl: 'http://h' });
  client._setTransport({ fetch: fetchImpl });
  const c = client.scoped(store);

  await assert.rejects(() => c.request('GET', '/me'));
  assert.equal(store.get('session'), undefined, 'session is cleared');
});

test('refresh() exchanges the token in the body and rotates the pair', async () => {
  const store = memStore({ session: { access_token: 'a', refresh_token: 'rt-1' } });
  const fetchImpl = fakeFetch(() => ({ body: { access_token: 'b', refresh_token: 'rt-2' } }));
  client.configure({ mode: 'live', baseUrl: 'http://h' });
  client._setTransport({ fetch: fetchImpl });
  const c = client.scoped(store);

  const res = await c.request('POST', '/auth/refresh', { refresh_token: 'rt-1' });
  assert.equal(res.access_token, 'b');
  const sent = JSON.parse(fetchImpl.requests[0].body);
  assert.equal(sent.refresh_token, 'rt-1', 'the refresh token travels in the body, not a header');
});

test('mock route() is the same surface install() returns', () => {
  // Guards against the mock drifting away from the handle client.js consumes.
  const world = S.buildWorld();
  const install = require('../shared/mock/api.js').install;
  const handle = install({ world, latency: 0 });
  assert.equal(typeof handle.route, 'function');
  const res = handle.route('GET', '/me', new URLSearchParams(''), { Authorization: 'Bearer user' }, null);
  assert.equal(res.status, 200);
  assert.equal(res.body.user_id, world.user.user_id);
  handle.uninstall();
});
