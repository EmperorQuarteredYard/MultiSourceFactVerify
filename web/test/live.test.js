'use strict';

/**
 * 三端对真实后端的联测（ALPHA-PLAN H-6）。
 *
 * 由 `server/internal/livetest` 启动一个真实的 `cmd/api`，把地址放进
 * `MSFV_LIVE_BASE_URL` 后调用本文件；单独运行只会 skip。
 *
 * 测的是「页面与服务端是否真的对得上」，因此：
 *   - 请求一律走 `web/shared/api/client.js`（页面同款请求层），不另写客户端；
 *   - 断言用的是服务端契约字段，不是 mock 的演示值；
 *   - WS 用真实 `WebSocket` 连 `/api/v1/ws`（H-3）。
 *
 * 覆盖 ALPHA-PLAN §E 的三条验收：
 *   1. 用户站：注册 → 建 key → 上传 xlsx → 任务进度 → 打开条目 → 导出数据
 *   2. 管理端：管理员登录 → 仪表盘 → 搜条目（含 argument/provider）→ 搜用户 → 审计
 *   3. sidepanel：key 握手 → claim.submit → 收到 item 事件 → item.review
 *
 * 运行：
 *   MSFV_LIVE_DSN='postgres://…/msfv_contract?sslmode=disable' \
 *   MSFV_LIVE_REDIS_URL='redis://127.0.0.1:16379/15' \
 *     GOROOT="C:/Program Files/Go" go test ./internal/livetest -count=1
 */

const test = require('node:test');
const assert = require('node:assert/strict');
const path = require('node:path');

const BASE = process.env.MSFV_LIVE_BASE_URL;

// 未配置时整份文件 skip：常规 `npm test` 不该要求后端在跑。
const maybe = BASE ? test : test.skip;

const client = require('../shared/api/client.js');

/** A storage handle with the same surface as `ui.store()` but in memory. */
function memStore() {
  const data = {};
  return {
    get: (k, fallback) => (k in data ? data[k] : fallback),
    set: (k, v) => { data[k] = v; },
    remove: (k) => { delete data[k]; },
  };
}

/**
 * Point the shared client at the live server with its own session.
 *
 * `client.scoped()` is what keeps two accounts from sharing one token: the page
 * has a single session, but a suite that drives a user and an admin at the same
 * time must not.
 */
function liveClient() {
  const session = memStore();
  client.configure({ mode: 'live', baseUrl: BASE });
  const bound = client.scoped(session);
  return { session, request: (m, p, b, o) => bound.request(m, p, b, o), client: bound };
}

let seq = 0;
function uniqueEmail(tag) {
  seq += 1;
  return `${tag}-${Date.now()}-${seq}@example.com`;
}

const PASSWORD = 'Passw0rd!2026';

// ---- 1. 用户站 -----------------------------------------------------------

maybe('用户站：注册 → 建 key → 上传 xlsx → 任务/条目 → 导出数据', async () => {
  const { session, request } = liveClient();

  // 注册策略：前端据此决定是否显示邀请码输入。
  const policy = await request('GET', '/auth/signup-policy');
  assert.equal(typeof policy.public_signup_enabled, 'boolean');
  assert.equal(typeof policy.require_invite_code, 'boolean');

  const email = uniqueEmail('live-user');
  const reg = await request('POST', '/auth/register', { email, password: PASSWORD });
  assert.ok(reg.access_token, 'register must return an access token');
  assert.ok(reg.refresh_token, 'register must return a refresh token');
  assert.ok(reg.user_id.startsWith('u_'), 'user_id is the public id');
  // The page stores the whole login response; the client reads the same shape.
  session.set('session', reg);

  const me = await request('GET', '/me');
  assert.equal(me.user_id, reg.user_id);
  assert.equal(me.email, email);
  assert.equal(me.role, 'user', 'a public registration is never an admin');
  assert.ok(Array.isArray(me.rigors));
  assert.ok(me.preferences && typeof me.preferences.low_credit_warn === 'number');

  // PATCH /me/preferences 的字段名必须是服务端 DTO 里的那三个（不是 low_warn_*）。
  const prefs = await request('PATCH', '/me/preferences', {
    low_credit_notify: true,
    low_credit_warn: 42,
    default_rigor: 'full',
  });
  assert.equal(prefs.low_credit_warn, 42);

  // 完整 key 只在创建时返回一次。
  const key = await request('POST', '/keys', { note: 'live-suite' });
  assert.match(key.key, /^ak_live_/, 'the full key starts with ak_live_');
  assert.ok(key.key_prefix);

  const keys = await request('GET', '/keys');
  assert.ok(keys.keys.some((k) => k.id === key.id));
  assert.ok(keys.keys.every((k) => k.key === undefined), 'list never returns the full key');

  // 禁用（PATCH）与删除（DELETE）是两个动词（Q12）。
  const disabled = await request('PATCH', `/keys/${key.id}`, { status: 'disabled' });
  assert.equal(disabled.status, 'disabled');
  const removed = await request('DELETE', `/keys/${key.id}`);
  assert.equal(removed.deleted, true);

  // 上传：column_mapping 必须七键齐全（06 §2.3）。
  const taskId = `LIVE-${Date.now()}`;
  const up = await request('POST', '/upload/xlsx', {
    query_id: taskId,
    column_mapping: {
      factId: 'Fact ID', claim: '待改写事实点', adoptionStatus: '',
      explanation: '', rewrittenClaim: '', evidenceLinks: '', workflow: '作业流程',
    },
    rows: [
      { row_seq: 1, fact_id: 'N0001', claim: '公司成立于 1999 年', workflow_raw: 'pending' },
      { row_seq: 2, fact_id: 'N0002', claim: '总部位于深圳', workflow_raw: 'pending' },
    ],
    rigor: 'full',
  });
  assert.equal(up.accepted_rows, 2);
  assert.ok(up.task_id, 'upload returns the task external id');

  const tasks = await request('GET', '/tasks');
  const task = tasks.tasks.find((t) => t.external_task_id === taskId);
  assert.ok(task, 'the uploaded task shows up in the list');
  assert.equal(task.source, 'xlsx');

  // 列表里的 task_id 是内部 id；条目列表用外部 id 也能解析（Q13）。
  const detailByExternal = await request('GET', `/tasks/${encodeURIComponent(taskId)}`);
  assert.equal(detailByExternal.task_id, task.task_id);
  assert.equal(detailByExternal.counts.total, 2);

  const items = await request('GET', `/tasks/${encodeURIComponent(taskId)}/items?limit=50`);
  assert.equal(items.items.length, 2);
  assert.equal(items.next_cursor, null, 'a short page has no cursor');

  const item = items.items[0];
  assert.equal(item.fact_id, 'N0001');
  assert.equal(item.task_id, taskId, 'item DTO carries the external task id');
  assert.equal(typeof item.claim_text, 'string');

  const one = await request('GET', `/items/${encodeURIComponent(item.item_id)}`);
  assert.equal(one.claim_text, '公司成立于 1999 年');
  // B5 / 06 §5：argument 从不下发，但 explanation 有内容。
  assert.equal(Object.prototype.hasOwnProperty.call(one, 'argument'), false);
  assert.equal(Object.prototype.hasOwnProperty.call(one, 'provider'), false);

  // 人工编辑：保存后所有读路径立即生效（05 §1.6）。
  const patched = await request('PATCH', `/items/${encodeURIComponent(item.item_id)}`, {
    explanation: '人工改写的查证说明',
  });
  assert.equal(patched.explanation, '人工改写的查证说明');
  const reread = await request('GET', `/items/${encodeURIComponent(item.item_id)}`);
  assert.equal(reread.explanation, '人工改写的查证说明');

  // 导出数据（B4：服务端只给分页数据，文件由客户端生成）。
  const exp = await request('GET', `/tasks/${encodeURIComponent(taskId)}/export-data?cursor=0&limit=100`);
  assert.equal(exp.total, 2);
  assert.equal(exp.seq_ok, true);
  assert.equal(exp.rows.length, 2);
  assert.equal(exp.rows[0].row_seq, 1);
  assert.equal(Object.prototype.hasOwnProperty.call(exp.rows[0], 'argument'), false);

  const stats = await request('GET', `/tasks/${encodeURIComponent(taskId)}/stats`);
  assert.equal(stats.task_id, taskId);

  const ledger = await request('GET', '/credits/ledger?limit=20');
  assert.ok(Array.isArray(ledger.entries));

  const balance = await request('GET', '/credits/balance');
  assert.equal(typeof balance.balance, 'number');
  assert.ok(['none', 'warn', 'critical'].includes(balance.low_level));
});

maybe('用户站：refresh 轮换后 access token 可用（H-4）', async () => {
  const { session, request, client: bound } = liveClient();
  const email = uniqueEmail('live-refresh');
  const reg = await request('POST', '/auth/register', { email, password: PASSWORD });
  session.set('session', reg);

  const refreshed = await bound.refresh();
  assert.ok(refreshed.access_token);
  assert.notEqual(refreshed.refresh_token, reg.refresh_token, 'the refresh token rotates');
  assert.equal(session.get('session').access_token, refreshed.access_token, 'the store is updated');

  // The old refresh token is retired: reusing it must fail.
  await assert.rejects(
    () => request('POST', '/auth/refresh', { refresh_token: reg.refresh_token }),
    (err) => err.status === 401,
    'the previous refresh token is invalid after rotation'
  );

  // 换来的 token 可以访问 /me。
  const me = await request('GET', '/me');
  assert.equal(me.email, email);
});

// ---- 2. 管理端 -----------------------------------------------------------

maybe('管理端：登录 → 仪表盘 → 条目详情（argument/provider）→ 用户 → 审计', async () => {
  const adminEmail = uniqueEmail('live-admin');
  const { session, request } = liveClient();
  const reg = await request('POST', '/auth/register', {
    email: adminEmail, password: PASSWORD, invite_code: 'INV-LIVE',
  });
  assert.ok(reg.access_token);
  session.set('session', reg);

  // 非管理员访问 /admin/v1/* 必须是 403 E_FORBIDDEN，而不是 401。
  await assert.rejects(
    () => request('GET', '/admin/v1/stats'),
    (err) => err.status === 403 && err.code === 'E_FORBIDDEN',
    'a normal account gets 403 on the admin console'
  );

  // 把账号升成管理员（ADR-039 的 CLI 走同一张 users 表）。
  await promoteAdmin(adminEmail);

  const me = await request('GET', '/me');
  assert.equal(me.role, 'admin', 'role is what the console gates on (D-2)');

  const stats = await request('GET', '/admin/v1/stats');
  assert.ok(stats.counts && typeof stats.counts.users === 'number');
  assert.ok(Array.isArray(stats.providers));

  const billing = await request('GET', '/admin/v1/billing');
  assert.ok(Array.isArray(billing.balance_buckets));
  assert.equal(typeof billing.today.consumed, 'number');

  const providers = await request('GET', '/admin/v1/providers');
  assert.ok(Array.isArray(providers.groups));

  const quota = await request('GET', '/admin/v1/quota');
  assert.ok(Array.isArray(quota.snapshots));

  const prompts = await request('GET', '/admin/v1/prompts');
  assert.equal(prompts.blocks.length, 8);
  // 06 §5：任何前端都不含提示词正文。
  assert.equal(JSON.stringify(prompts).includes('body'), false);
  assert.ok(prompts.assemblies.full);

  // 弄一条带内部字段的条目：建一个普通用户 → 上传 → 等 worker 不用起，
  // 只需要条目存在即可验证管理端的读模型。
  const owner = await registerAndUpload('live-admin-owner');
  const adminItem = await request('GET', `/admin/v1/items/${encodeURIComponent(owner.itemId)}`);
  // 05 §2.9：管理端可见用户端被剔除的字段。
  assert.equal(Object.prototype.hasOwnProperty.call(adminItem, 'argument'), true);
  assert.equal(Object.prototype.hasOwnProperty.call(adminItem, 'provider'), true);
  assert.equal(Object.prototype.hasOwnProperty.call(adminItem, 'prompt_version'), true);

  const list = await request('GET', `/admin/v1/items?q=${encodeURIComponent(owner.factId)}`);
  assert.ok(list.items.some((it) => it.item_id === owner.itemId));

  const users = await request('GET', `/admin/v1/users?q=${encodeURIComponent(owner.email)}`);
  assert.ok(users.users.some((u) => u.email === owner.email));

  const user = await request('GET', `/admin/v1/users/${encodeURIComponent(owner.userId)}`);
  assert.equal(user.email, owner.email);
  assert.equal(typeof user.credit_balance, 'number');

  // 审计：刚才的人工编辑必须留痕（ALPHA-PLAN §E 第 2 条）。
  const audit = await request('GET', `/admin/v1/audit?actor=${encodeURIComponent(owner.userId)}`);
  assert.ok(Array.isArray(audit.actions), 'the action dictionary comes from the server');
  assert.ok(audit.entries.some((e) => e.action === 'item_edit'), 'the manual edit is audited');

  // 赠送积分写审计，返回新余额（D-12）。
  const granted = await request('POST', '/admin/v1/credits/grant', {
    user_id: owner.userId, delta: 10, reason: 'live-suite',
  });
  assert.ok(granted.credit_balance >= 10);

  // 改角色：不能撤销自己的管理员权限。
  await assert.rejects(
    () => request('PATCH', `/admin/v1/users/${encodeURIComponent(me.user_id)}/role`, { role: 'user' }),
    (err) => err.status === 400 || err.status === 409,
    'an admin cannot demote themselves'
  );
});

// ---- 3. sidepanel（真实 WS） --------------------------------------------

maybe('sidepanel：WS 握手 → claim.submit → 事件 → item.review', async () => {
  const { session, request } = liveClient();
  const email = uniqueEmail('live-ws');
  const reg = await request('POST', '/auth/register', { email, password: PASSWORD });
  session.set('session', reg);
  const key = await request('POST', '/keys', { note: 'ws' });

  // 用页面同款入口建 socket：live 模式返回真实 WebSocket（H-3）。
  const cfg = client.config();
  assert.ok(cfg.wsUrl.startsWith('ws://'), 'the ws url is derived from the http base');

  const socket = client.openSocket(null, {});
  const frames = [];
  await new Promise((resolve, reject) => {
    const timer = setTimeout(() => reject(new Error('no hello_ack within 10s')), 10000);
    socket.onopen = () => {
      socket.send(JSON.stringify({
        v: 1, type: 'hello',
        payload: { app_key: key.key, client_version: 'live-test', last_event_id: 0 },
      }));
    };
    socket.onerror = (e) => { clearTimeout(timer); reject(new Error('ws error: ' + (e && e.message))); };
    socket.onmessage = (ev) => {
      const frame = JSON.parse(ev.data);
      frames.push(frame);
      if (frame.type === 'hello_ack') {
        clearTimeout(timer);
        resolve();
      }
    };
  });

  const ack = frames.find((f) => f.type === 'hello_ack');
  assert.equal(ack.payload.user_id, reg.user_id);
  assert.ok(ack.payload.rigors.includes('full'));
  assert.equal(typeof ack.payload.replay_truncated, 'boolean');

  const taskId = `WS-${Date.now()}`;
  socket.send(JSON.stringify({
    v: 1, type: 'claim.submit',
    payload: {
      client_msg_id: 'cm_' + Date.now(),
      source: 'page',
      claims: [{ task_id: taskId, fact_id: 'N0001', text: '公司成立于 1999 年', rigor: 'full' }],
    },
  }));

  const created = await waitFor(frames, (f) => f.type === 'item.created', 10000);
  const item = created.payload.item;
  assert.equal(item.fact_id, 'N0001');
  assert.equal(item.task_id, taskId, 'the WS item carries the external task id');

  // 提交后的条目在 REST 上也读得到（两条路径同一份数据）。
  const viaRest = await request('GET', `/items/${encodeURIComponent(item.item_id)}`);
  assert.equal(viaRest.fact_id, 'N0001');

  // item.review：确认即写入 submitted（进度口径，Q15 / A9）。
  socket.send(JSON.stringify({
    v: 1, type: 'item.review',
    payload: { item_id: item.item_id, action: 'confirm', external_action: 'continue' },
  }));
  const reviewed = await waitFor(frames, (f) => f.type === 'item.updated' &&
    f.payload && f.payload.item && f.payload.item.item_id === item.item_id &&
    f.payload.item.status === 'submitted', 10000);
  assert.equal(reviewed.payload.item.status, 'submitted');

  socket.close();
});

// ---- helpers ------------------------------------------------------------

function waitFor(frames, predicate, ms) {
  return new Promise((resolve, reject) => {
    const started = Date.now();
    const tick = setInterval(() => {
      const hit = frames.find(predicate);
      if (hit) {
        clearInterval(tick);
        resolve(hit);
        return;
      }
      if (Date.now() - started > ms) {
        clearInterval(tick);
        reject(new Error('timed out waiting for a frame; saw: ' +
          frames.map((f) => f.type).join(', ')));
      }
    }, 50);
  });
}

/**
 * Promote an account to admin.
 *
 * The promotion itself is the `api promote-admin` CLI (ADR-039 keeps role
 * escalation out of the HTTP surface). The Go harness sets MSFV_LIVE_BIN so the
 * JS suite uses the same binary it started.
 */
async function promoteAdmin(email) {
  const { execFile } = require('node:child_process');
  const bin = process.env.MSFV_LIVE_BIN;
  if (!bin) throw new Error('MSFV_LIVE_BIN is not set; the harness must pass it');
  await new Promise((resolve, reject) => {
    execFile(bin, ['promote-admin', email], {
      env: { ...process.env, DATABASE_URL: process.env.MSFV_LIVE_DSN },
    }, (err, stdout, stderr) => {
      if (err) reject(new Error('promote-admin failed: ' + err.message + '\n' + stderr));
      else resolve(stdout);
    });
  });
}

/** Register a user, upload one row, return the ids the admin checks need. */
async function registerAndUpload(tag) {
  const { session, request } = liveClient();
  const email = uniqueEmail(tag);
  const reg = await request('POST', '/auth/register', { email, password: PASSWORD });
  session.set('session', reg);
  const taskId = `LIVE-A-${Date.now()}`;
  await request('POST', '/upload/xlsx', {
    query_id: taskId,
    column_mapping: {
      factId: 'Fact ID', claim: '待改写事实点', adoptionStatus: '',
      explanation: '', rewrittenClaim: '', evidenceLinks: '', workflow: '',
    },
    rows: [{ row_seq: 1, fact_id: 'A0001', claim: '用于管理端检查的陈述', workflow_raw: 'pending' }],
    rigor: 'full',
  });
  const items = await request('GET', `/tasks/${encodeURIComponent(taskId)}/items?limit=10`);
  const item = items.items[0];
  await request('PATCH', `/items/${encodeURIComponent(item.item_id)}`, {
    explanation: '人工编辑以便审计可见',
  });
  return { email, userId: reg.user_id, itemId: item.item_id, factId: item.fact_id };
}
