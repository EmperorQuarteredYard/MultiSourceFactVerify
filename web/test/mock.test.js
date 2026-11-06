'use strict';

/**
 * Static front-end mock tests.
 *
 * Run with:  node --test web/test
 *
 * What is covered here: the derivation from contract samples, the B2/B5/B8
 * boundaries the pages rely on, and the user-state mapping from 05 §1.6.
 * What is NOT covered: anything that needs real layout or a browser — open
 * `web/user/index.html` for that.
 */

const test = require('node:test');
const assert = require('node:assert/strict');
const path = require('node:path');
const { execFileSync } = require('node:child_process');

const ROOT = path.resolve(__dirname, '..', '..');
const dom = require('../../tools/dom-stub.js');

const S = require('../shared/mock/scenario.js');
const API = require('../shared/mock/api.js');
const WS = require('../shared/mock/ws.js');

// ---- Generation is reproducible -----------------------------------------

test('generated assets match the contract samples', () => {
  // Fails when contracts/ changed but `node tools/build-web-assets.js` was not
  // re-run, or when someone hand-edited a generated file.
  const out = execFileSync(process.execPath, [path.join(ROOT, 'tools', 'build-web-assets.js'), '--check'], {
    encoding: 'utf8',
  });
  assert.match(out, /up to date/);
});

test('every contract id the demo consumes exists', () => {
  const needed = [
    'rest.auth.register.public', 'rest.keys.list', 'rest.items.get',
    'rest.tasks.export_data', 'rest.tasks.list', 'rest.credits.balance.warn',
    'rest.credits.balance.critical', 'errors.folding.quota',
    'errors.folding.retry_limit', 'rest.items.retry.item_limit',
    'errors.folding.transient', 'errors.detail.user_absent', 'ws.hello',
    'ws.hello.bad_key', 'ws.claim.submit.new',
  ];
  for (const id of needed) {
    assert.ok(S.CONTRACTS[id], `missing contract ${id}`);
  }
});

test('rigors are the contract values, and lite is cobuilder-only (B7)', () => {
  assert.deepEqual(S.RIGORS.cobuilder, ['full', 'norm', 'lite']);
  assert.deepEqual(S.RIGORS.basic, ['full', 'norm']);
  assert.ok(!S.RIGORS.basic.includes('lite'));
});

test('error catalogue keeps the contract messages verbatim (B2)', () => {
  assert.equal(S.ERRORS.quota.code, 'E_QUOTA_EXCEEDED');
  assert.equal(S.ERRORS.quota.status, 402);
  assert.equal(S.ERRORS.quota.message, S.CONTRACTS['errors.folding.quota'].expected.body.message);
  assert.equal(S.ERRORS.retry_user.scope, 'user');
  assert.equal(S.ERRORS.retry_item.scope, 'item');
  // Transient errors fold to E_INTERNAL, never to their real code.
  assert.equal(S.ERRORS.internal.code, 'E_INTERNAL');
});

// ---- World shape ---------------------------------------------------------

test('world covers all four user states', () => {
  const world = S.buildWorld();
  const states = new Set(world.items.map((i) => i.state));
  for (const s of ['processing', 'pending', 'done', 'archived']) {
    assert.ok(states.has(s), `no demo item in state ${s}`);
  }
});

test('user-state mapping follows 05 §1.6', () => {
  const table = {
    queued: 'processing', verifying: 'processing', retry_wait: 'processing',
    blocked: 'pending', failed: 'pending',
    ready: 'done', confirmed: 'done', submitted: 'done',
    archived: 'archived',
  };
  for (const [internal, want] of Object.entries(table)) {
    const got = S.userState(internal).key;
    assert.equal(got, want, `${internal} → ${got}, want ${want}`);
  }
});

test('no demo item leaks argument / provider / prompt_version (B5)', () => {
  const world = S.buildWorld();
  const forbidden = ['argument', 'provider', 'prompt_version', 'tokens_total'];
  const check = (node, where) => {
    if (!node || typeof node !== 'object') return;
    for (const key of forbidden) {
      assert.ok(!(key in node), `${where} exposes ${key}`);
    }
    for (const value of Object.values(node)) {
      if (Array.isArray(value)) value.forEach((v) => check(v, where));
      else check(value, where);
    }
  };
  for (const [id, item] of Object.entries(world.itemDetail)) {
    // `claim_text` is expected demo-only metadata; internals are not.
    check(API.toUserItem(item), id);
  }
});

test('export rows follow the contract and keep row_seq continuous', () => {
  const world = S.buildWorld();
  assert.equal(world.exportMeta.total, world.exportRows.length);
  assert.equal(world.exportMeta.seq_ok, true);
  world.exportRows.forEach((row, i) => {
    assert.equal(row.row_seq, i + 1);
    assert.ok(!('argument' in row));
    assert.ok(!('provider' in row));
  });
});

// ---- REST mock -----------------------------------------------------------

function withMock(fn) {
  const mock = API.install({ latency: 0 });
  return Promise.resolve()
    .then(fn)
    .finally(() => mock.uninstall());
}

const USER = { Authorization: 'Bearer user' };
const ADMIN = { Authorization: 'Bearer admin' };
const KEY = { 'X-Api-Key': 'ak_live_demo' };

test('signup policy drives the register form', async () => {
  await withMock(async () => {
    const res = await fetch('/api/v1/auth/signup-policy');
    const body = await res.json();
    assert.equal(typeof body.public_signup_enabled, 'boolean');
    assert.equal(body.require_invite_code, !body.public_signup_enabled);
  });
});

test('login does not reveal which field was wrong', async () => {
  await withMock(async () => {
    const badEmail = await fetch('/api/v1/auth/login', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ email: 'nobody@example.com', password: 'Passw0rd!2026' }),
    });
    const badPass = await fetch('/api/v1/auth/login', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ email: 'invitee@example.com', password: 'wrong-password' }),
    });
    assert.equal(badEmail.status, 401);
    assert.equal(badPass.status, 401);
    // Only trace_id may differ; the code and message must be identical.
    const a = await badEmail.json();
    const b = await badPass.json();
    assert.equal(a.code, b.code);
    assert.equal(a.message, b.message);
  });
});

test('balance low_level is computed server-side (05 §1.5)', async () => {
  await withMock(async () => {
    const res = await fetch('/api/v1/credits/balance', { headers: KEY });
    const body = await res.json();
    assert.equal(body.low_level, 'warn');
    assert.equal(body.balance, 20);
    assert.equal(body.estimated_remaining_items, Math.floor(body.balance / body.thresholds.critical_estimated));
  });
});

test('recharge returns the placeholder error verbatim', async () => {
  await withMock(async () => {
    const res = await fetch('/api/v1/credits/recharge', { method: 'POST', headers: USER });
    assert.equal(res.status, 409);
    const body = await res.json();
    assert.equal(body.code, 'E_PAYMENT_UNAVAILABLE');
  });
});

test('keys create returns the full key once, list never does', async () => {
  await withMock(async () => {
    await fetch('/api/v1/keys', {
      method: 'POST',
      headers: { ...USER, 'Content-Type': 'application/json' },
      body: JSON.stringify({ note: '工作机' }),
    });
    const list = await (await fetch('/api/v1/keys', { headers: USER })).json();
    assert.ok(list.keys.length >= 1);
    for (const k of list.keys) assert.ok(!('key' in k), 'list leaked the full key');
  });
});

test('items are filtered by user state, not internal status (Q9)', async () => {
  await withMock(async () => {
    const res = await fetch('/api/v1/tasks/t_DEMO208272/items?state=done', { headers: KEY });
    const body = await res.json();
    assert.ok(body.items.length >= 1);
    for (const item of body.items) assert.equal(item.state, 'done');
    // A single internal status must not be what the UI asks for.
    const raw = await (await fetch('/api/v1/tasks/t_DEMO208272/items?status=queued', { headers: KEY })).json();
    assert.equal(raw.items.length, 0);
  });
});

test('export-data keeps row_seq continuous and hides internals', async () => {
  await withMock(async () => {
    const res = await fetch('/api/v1/tasks/t_DEMO208272/export-data', { headers: KEY });
    const body = await res.json();
    assert.equal(body.seq_ok, true);
    body.rows.forEach((row, i) => assert.equal(row.row_seq, i + 1));
    const json = JSON.stringify(body);
    assert.ok(!json.includes('"argument"'));
    assert.ok(!json.includes('"provider"'));
  });
});

test('feedback on an evidence item bumps the version', async () => {
  await withMock(async () => {
    const before = await (await fetch('/api/v1/items/it_u_DEMO0001_208272_N0021', { headers: KEY })).json();
    const res = await fetch('/api/v1/feedback', {
      method: 'POST',
      headers: { ...KEY, 'Content-Type': 'application/json' },
      body: JSON.stringify({
        items: [{ item_id: before.item_id, content_id: 'ct_1_01', feedback: 'unrelated', reason: 'manual' }],
      }),
    });
    const body = await res.json();
    assert.equal(body.results[0].ok, true);
    const after = await (await fetch('/api/v1/items/it_u_DEMO0001_208272_N0021', { headers: KEY })).json();
    assert.equal(after.version, before.version + 1);
    assert.ok(!after.evidence_links.some((l) => l.url === 'https://example.gov.cn/about'));
  });
});

test('PATCH validates adoption enums and the rewrite rule', async () => {
  await withMock(async () => {
    const bad = await fetch('/api/v1/items/it_u_DEMO0001_208272_N0021', {
      method: 'PATCH',
      headers: { ...KEY, 'Content-Type': 'application/json' },
      body: JSON.stringify({ adoption_status: 'not-an-enum' }),
    });
    assert.equal(bad.status, 400);

    const noRewrite = await fetch('/api/v1/items/it_u_DEMO0001_208272_N0021', {
      method: 'PATCH',
      headers: { ...KEY, 'Content-Type': 'application/json' },
      body: JSON.stringify({ adoption_status: 'rewrite', rewritten_claim: '' }),
    });
    assert.equal(noRewrite.status, 400);

    const ok = await fetch('/api/v1/items/it_u_DEMO0001_208272_N0021', {
      method: 'PATCH',
      headers: { ...KEY, 'Content-Type': 'application/json' },
      body: JSON.stringify({ adoption_status: 'rewrite', rewritten_claim: '公司于 2001 年成立于深圳', explanation: '改后的说明' }),
    });
    assert.equal(ok.status, 200);
    const body = await ok.json();
    assert.equal(body.rewritten_claim, '公司于 2001 年成立于深圳');
    assert.equal(body.explanation, '改后的说明');
  });
});

test('retry and recheck differ: retry is free, recheck bills', async () => {
  await withMock(async () => {
    const retry = await (await fetch('/api/v1/items/it_u_DEMO0001_208272_N0025/retry', { method: 'POST', headers: KEY })).json();
    assert.equal(retry.status, 'queued');

    const before = (await (await fetch('/api/v1/credits/balance', { headers: KEY })).json()).balance;
    const recheck = await (await fetch('/api/v1/items/it_u_DEMO0001_208272_N0021/recheck', { method: 'POST', headers: KEY })).json();
    assert.equal(recheck.attempt, 2);
    const after = (await (await fetch('/api/v1/credits/balance', { headers: KEY })).json()).balance;
    assert.ok(after < before, 'recheck must be charged (ADR-025)');
  });
});

test('admin routes reject a non-admin token with 403, not 401', async () => {
  await withMock(async () => {
    const res = await fetch('/admin/v1/stats', { headers: USER });
    assert.equal(res.status, 403);
    assert.equal((await res.json()).code, 'E_FORBIDDEN');

    const anon = await fetch('/admin/v1/stats');
    assert.equal(anon.status, 401);
  });
});

test('admin item view exposes the internals the user view strips', async () => {
  await withMock(async () => {
    const body = await (await fetch('/admin/v1/items/it_u_DEMO0001_208272_N0021', { headers: ADMIN })).json();
    for (const key of ['argument', 'provider', 'prompt_version', 'detail', 'claim_text']) {
      assert.ok(key in body, `admin view is missing ${key}`);
    }
    // And the user route must not.
    const userBody = await (await fetch('/api/v1/items/it_u_DEMO0001_208272_N0021', { headers: KEY })).json();
    for (const key of ['argument', 'provider', 'prompt_version', 'detail']) {
      assert.ok(!(key in userBody), `user view leaked ${key}`);
    }
  });
});

// ---- WebSocket mock ------------------------------------------------------

function collect(socket) {
  const frames = [];
  socket.onmessage = (ev) => frames.push(JSON.parse(ev.data));
  return frames;
}

test('hello handshake returns authority and rigors', async () => {
  const world = S.buildWorld();
  const socket = WS.connect(world);
  const frames = collect(socket);
  await new Promise((r) => { socket.onopen = r; });
  socket.send(JSON.stringify({
    v: 1, type: 'hello',
    payload: { app_key: 'ak_live_demo', client_version: '1.0.0', last_event_id: 0 },
  }));
  await new Promise((r) => setTimeout(r, 200));
  const ack = frames.find((f) => f.type === 'hello_ack');
  assert.ok(ack);
  assert.equal(ack.payload.authority, 'cobuilder');
  assert.deepEqual(ack.payload.rigors, ['full', 'norm', 'lite']);
  socket.close();
});

test('bad key gets E_KEY_INVALID and the socket closes', async () => {
  const world = S.buildWorld();
  const socket = WS.connect(world);
  const frames = collect(socket);
  await new Promise((r) => { socket.onopen = r; });
  let closed = false;
  socket.onclose = () => { closed = true; };
  socket.send(JSON.stringify({ v: 1, type: 'hello', payload: { app_key: 'nope', client_version: '1.0.0' } }));
  await new Promise((r) => setTimeout(r, 200));
  const err = frames.find((f) => f.type === 'error');
  assert.equal(err.payload.code, 'E_KEY_INVALID');
  assert.equal(closed, true);
});

test('claim.submit produces item.created then item.result', async () => {
  const world = S.buildWorld();
  const socket = WS.connect(world);
  const frames = collect(socket);
  await new Promise((r) => { socket.onopen = r; });
  socket.send(JSON.stringify({
    v: 1, type: 'claim.submit',
    payload: {
      client_msg_id: 'cm_test', source: 'page',
      claims: [{ task_id: '208299', fact_id: 'N9001', text: '测试陈述', rigor: 'full' }],
    },
  }));
  await new Promise((r) => setTimeout(r, 2200));
  const types = frames.map((f) => f.type);
  assert.ok(types.includes('item.created'), types.join(','));
  assert.ok(types.includes('item.result'), types.join(','));
  const created = frames.find((f) => f.type === 'item.created');
  assert.ok(!('argument' in created.payload.item));
  socket.close();
});

test('lite is refused for a basic account (05 §1.4)', async () => {
  const world = S.buildWorld();
  world.user.authority = 'basic';
  world.user.rigors = ['full', 'norm'];
  const socket = WS.connect(world);
  const frames = collect(socket);
  await new Promise((r) => { socket.onopen = r; });
  socket.send(JSON.stringify({
    v: 1, type: 'claim.submit',
    payload: { client_msg_id: 'cm_lite', source: 'page', claims: [{ task_id: '208299', fact_id: 'N9', text: 'x', rigor: 'lite' }] },
  }));
  await new Promise((r) => setTimeout(r, 400));
  const err = frames.find((f) => f.type === 'error');
  assert.equal(err.payload.code, 'E_FORBIDDEN');
  socket.close();
});

// ---- UI rendering --------------------------------------------------------

test('evidence rows carry an icon and a label, not just colour (03 §4.5)', () => {
  dom.install();
  delete require.cache[require.resolve('../shared/ui/ui.js')];
  const ui = require('../shared/ui/ui.js');

  const row = ui.evidenceRow(
    { content_id: 'ct_1_01', link: 'https://example.com/a', raw_key_text: ['2001'], authority: true, feedback: 'unreviewed' },
    { state: 'ok', hit: { result: 'all', hits: 1, total: 1 } },
    { feedback: false }
  );
  const text = row.textContent;
  assert.match(text, /权威/);
  assert.match(text, /全部命中/);
  assert.ok(row.querySelector('.tone-authoritative'), 'prefix tone class missing');
  assert.ok(row.querySelector('.tone-all'), 'body tone class missing');
});

test('evidence with no raw_key_text renders n/a and never "none" (03 §4.3)', () => {
  dom.install();
  delete require.cache[require.resolve('../shared/ui/ui.js')];
  const ui = require('../shared/ui/ui.js');
  const row = ui.evidenceRow(
    { content_id: 'ct_1_01', link: 'https://example.com/a', raw_key_text: [], authority: true, feedback: 'unreviewed' },
    { state: 'ok', hit: { result: 'na', hits: 0, total: 0 } },
    { feedback: false }
  );
  assert.match(row.textContent, /无锚点/);
  assert.ok(!/未命中/.test(row.textContent));
});

test('user state badges never show an internal status', () => {
  dom.install();
  delete require.cache[require.resolve('../shared/ui/ui.js')];
  const ui = require('../shared/ui/ui.js');
  const internals = ['queued', 'verifying', 'retry_wait', 'blocked', 'failed', 'ready', 'confirmed', 'submitted', 'archived'];
  for (const status of internals) {
    const text = ui.stateBadge({ status }).textContent;
    assert.ok(['处理中', '待处理', '已完成', '已归档'].includes(text), `${status} leaked as ${text}`);
  }
});

// ---- Boundary checks the plan depends on --------------------------------

test('a manual edit is visible on every read path (D8)', async () => {
  await withMock(async () => {
    const patch = await fetch('/api/v1/items/it_u_DEMO0001_208272_N0021', {
      method: 'PATCH',
      headers: { ...KEY, 'Content-Type': 'application/json' },
      body: JSON.stringify({ explanation: '人工改写的说明' }),
    });
    assert.equal(patch.status, 200);

    // Detail read, list read and the WS-shaped view must agree.
    const detail = await (await fetch('/api/v1/items/it_u_DEMO0001_208272_N0021', { headers: KEY })).json();
    assert.equal(detail.explanation, '人工改写的说明');

    const list = await (await fetch('/api/v1/tasks/t_DEMO208272/items', { headers: KEY })).json();
    const fromList = list.items.filter((i) => i.item_id === 'it_u_DEMO0001_208272_N0021')[0];
    assert.equal(fromList.explanation, '人工改写的说明');
  });
});

test('deleting an item removes it from every read path (02 §2.3)', async () => {
  await withMock(async () => {
    const res = await fetch('/api/v1/items/it_u_DEMO0001_208272_N0025', { method: 'DELETE', headers: KEY });
    assert.equal(res.status, 200);
    const del = await res.json();
    assert.equal(del.deleted, true);
    // Deletion is not archiving: the row leaves the detail and the list.
    const detail = await fetch('/api/v1/items/it_u_DEMO0001_208272_N0025', { headers: KEY });
    assert.equal(detail.status, 404);
    const list = await (await fetch('/api/v1/tasks/t_DEMO208272/items', { headers: KEY })).json();
    assert.equal(list.items.filter((i) => i.item_id === 'it_u_DEMO0001_208272_N0025').length, 0);
  });
});

test('ledger rows are internally consistent and end at the contract balance', () => {
  const world = S.buildWorld();
  // Newest first: replay oldest → newest and check every balance_after.
  const chrono = world.ledger.slice().reverse();
  let balance = 0;
  for (const entry of chrono) {
    balance += entry.delta;
    assert.equal(entry.balance_after, balance, `row ${entry.id} balance_after mismatch`);
  }
  // 05 §1.5: 余额 = credit_ledger.balance_after 最新值, and the balance endpoint
  // must agree with the ledger it shows.
  assert.equal(balance, world.user.balance);
  assert.equal(world.user.balance, S.BALANCE.warn.balance);
});

test('the demo never claims page-mode tasks complete (02 §1.6)', () => {
  const world = S.buildWorld();
  // page tasks stay running until the user stops them; only xlsx tasks finish.
  const page = world.tasks.filter((t) => t.source === 'page');
  assert.ok(page.length >= 1);
  for (const t of page) assert.notEqual(t.status, 'completed');
});

test('admin grant and role change are both audited', async () => {
  await withMock(async () => {
    await fetch('/admin/v1/credits/grant', {
      method: 'POST',
      headers: { ...ADMIN, 'Content-Type': 'application/json' },
      body: JSON.stringify({ user_id: 'u_DEMO0002', delta: 30, reason: '内测赠送' }),
    });
    await fetch('/admin/v1/users/u_DEMO0002/role', {
      method: 'PATCH',
      headers: { ...ADMIN, 'Content-Type': 'application/json' },
      body: JSON.stringify({ role: 'admin' }),
    });
    const audit = await (await fetch('/admin/v1/audit', { headers: ADMIN })).json();
    const actions = audit.entries.map((e) => e.action);
    assert.ok(actions.includes('credit_grant'));
    assert.ok(actions.includes('role_change'));
  });
});

// ---- Tool spend (09 §8, migration 0004) ---------------------------------

test('tool usage splits tool spend from model spend', async () => {
  await withMock(async () => {
    const u = await (await fetch('/admin/v1/tool-usage', { headers: ADMIN })).json();
    assert.ok(u.totals.searches > 0);
    assert.ok(u.totals.fetches > 0);
    // The invariant the console renders as a stacked bar.
    assert.equal(u.cost.total_micros, u.cost.tool_micros + u.cost.model_micros);
    // Per-call rates, no peak/idle split.
    assert.equal(u.rates.search_per_call, 0.005);
    assert.equal(u.rates.fetch_per_call, 0.005);
    // tool_micros must equal calls x rate exactly, not be a stored guess.
    const expected = Math.round((u.totals.searches * 0.005 + u.totals.fetches * 0.005) * 1e6);
    assert.equal(u.cost.tool_micros, expected);
    assert.ok(u.since, 'the window must be labelled');
    assert.ok(Array.isArray(u.per_day) && u.per_day.length > 0);
  });
});

test('tool calls can be filtered by kind and item', async () => {
  await withMock(async () => {
    const fetches = await (await fetch('/admin/v1/tool-calls?kind=fetch', { headers: ADMIN })).json();
    assert.ok(fetches.calls.length > 0);
    for (const c of fetches.calls) assert.equal(c.kind, 'fetch');

    const one = await (await fetch('/admin/v1/tool-calls?item_id=it_u_DEMO0001_208272_N0021', { headers: ADMIN })).json();
    for (const c of one.calls) assert.equal(c.item_id, 'it_u_DEMO0001_208272_N0021');

    const bad = await fetch('/admin/v1/tool-calls?kind=other', { headers: ADMIN });
    assert.equal(bad.status, 400);
  });
});

test('a fetch is attributable to a domain, a search is not', async () => {
  await withMock(async () => {
    const all = await (await fetch('/admin/v1/tool-calls', { headers: ADMIN })).json();
    for (const c of all.calls) {
      if (c.kind === 'fetch') assert.ok(c.domain, `fetch ${c.id} has no domain`);
      else assert.equal(c.domain, '');
    }
    // Cache hits are recorded, otherwise the hit-rate column is unprovable.
    assert.ok(all.calls.some((c) => c.from_cache));
  });
});

test('the admin item view carries its own tool cost', async () => {
  await withMock(async () => {
    const it = await (await fetch('/admin/v1/items/it_u_DEMO0001_208272_N0021', { headers: ADMIN })).json();
    assert.ok(Array.isArray(it.tool_calls));
    assert.ok(it.tool_calls.length > 0);
    assert.ok(it.tool_cost, 'tool_cost missing');
    const c = it.tool_cost;
    assert.equal(c.total_cost_micros, c.tool_cost_micros + c.model_cost_micros);
    assert.equal(c.has_cost_detail, true);
    // The per-item call list must match the item filter on the list endpoint.
    for (const call of it.tool_calls) assert.equal(call.item_id, 'it_u_DEMO0001_208272_N0021');
  });
});

test('users never see tool counts or cost (06 §5)', async () => {
  await withMock(async () => {
    const it = await (await fetch('/api/v1/items/it_u_DEMO0001_208272_N0021', { headers: KEY })).json();
    for (const k of ['tool_calls', 'tool_cost', 'search_calls', 'fetch_calls', 'tokens_total']) {
      assert.ok(!(k in it), `user item view leaked ${k}`);
    }
  });
});
