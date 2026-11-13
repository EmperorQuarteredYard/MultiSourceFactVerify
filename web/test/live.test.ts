/**
 * 三端对真实后端的联测（ALPHA-PLAN H-6）。
 *
 * 由 `server/internal/livetest` 启动一个真实的 `cmd/api`，把地址放进
 * `MSFV_LIVE_BASE_URL` 后调用本文件；单独运行只会 skip。
 *
 * 测的是「页面与服务端是否真的对得上」，因此：
 *   - 请求一律走 `web/shared/api/client.ts`（页面同款请求层），不另写客户端；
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
 *     go test ./internal/livetest -count=1
 */
import { execFile } from 'node:child_process';
import { promisify } from 'node:util';
import { afterAll, describe, expect, it } from 'vitest';
import { createClient, LIVE } from '../shared/api/client';
import { createLiveTransport } from '../shared/api/live';
import { createStore } from '../shared/api/transport';

const execFileAsync = promisify(execFile);

const BASE = process.env.MSFV_LIVE_BASE_URL;

// Not configured: skip the whole file. A normal `npm test` must never require a
// running backend.
const maybe = BASE ? describe : describe.skip;

/** A client bound to its own session store, so two accounts never share a token. */
function liveClient() {
  const session = createStore();
  const client = createClient({
    live: createLiveTransport({ baseUrl: () => clientRef.url }),
    mock: { send: async () => { throw new Error('demo transport used in a live suite'); } },
    session,
  });
  // The transport resolves URLs through the client's current base.
  const clientRef = { url: `${BASE}/api/v1` };
  client.configure({ mode: LIVE, baseUrl: BASE });
  return { session, client, request: client.request.bind(client) };
}

let seq = 0;
function uniqueEmail(tag: string): string {
  seq += 1;
  return `${tag}-${Date.now()}-${seq}@example.com`;
}

const PASSWORD = 'Passw0rd!2026';

interface Frame {
  v: number;
  type: string;
  event_id?: number;
  payload: any;
}

// ---- 1. 用户站 -----------------------------------------------------------

maybe('用户站', () => {
  it('注册 → 建 key → 上传 xlsx → 任务/条目 → 导出数据', async () => {
    const { session, request } = liveClient();

    const policy = await request<any>('GET', '/auth/signup-policy');
    expect(typeof policy.public_signup_enabled).toBe('boolean');
    expect(typeof policy.require_invite_code).toBe('boolean');

    const email = uniqueEmail('live-user');
    const reg = await request<any>('POST', '/auth/register', { email, password: PASSWORD });
    expect(reg.access_token).toBeTruthy();
    expect(reg.refresh_token).toBeTruthy();
    expect(String(reg.user_id).startsWith('u_')).toBe(true);
    session.set('session', reg as never);

    const me = await request<any>('GET', '/me');
    expect(me.user_id).toBe(reg.user_id);
    expect(me.email).toBe(email);
    expect(me.role).toBe('user');
    expect(Array.isArray(me.rigors)).toBe(true);
    expect(typeof me.preferences.low_credit_warn).toBe('number');

    // The PATCH body must use the server DTO's field names, not `low_warn_*`.
    const prefs = await request<any>('PATCH', '/me/preferences', {
      low_credit_notify: true,
      low_credit_warn: 42,
      default_rigor: 'full',
    });
    expect(prefs.low_credit_warn).toBe(42);

    // The full key exists in the response exactly once.
    const key = await request<any>('POST', '/keys', { note: 'live-suite' });
    expect(key.key).toMatch(/^ak_live_/);
    expect(key.key_prefix).toBeTruthy();

    const keys = await request<any>('GET', '/keys');
    expect(keys.keys.some((k: any) => k.id === key.id)).toBe(true);
    expect(keys.keys.every((k: any) => k.key === undefined)).toBe(true);

    // Disable (PATCH) and delete (DELETE) are two verbs (Q12).
    const disabled = await request<any>('PATCH', `/keys/${key.id}`, { status: 'disabled' });
    expect(disabled.status).toBe('disabled');
    const removed = await request<any>('DELETE', `/keys/${key.id}`);
    expect(removed.deleted).toBe(true);

    // Upload: column_mapping needs all seven keys (06 §2.3).
    const taskId = `LIVE-${Date.now()}`;
    const up = await request<any>('POST', '/upload/xlsx', {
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
    expect(up.accepted_rows).toBe(2);
    expect(up.task_id).toBeTruthy();

    const tasks = await request<any>('GET', '/tasks');
    const task = tasks.tasks.find((t: any) => t.external_task_id === taskId);
    expect(task).toBeTruthy();
    expect(task.source).toBe('xlsx');

    // The list carries the internal id; the detail endpoint resolves the
    // external one too (Q13).
    const detail = await request<any>('GET', `/tasks/${encodeURIComponent(taskId)}`);
    expect(detail.task_id).toBe(task.task_id);
    expect(detail.counts.total).toBe(2);

    const items = await request<any>('GET', `/tasks/${encodeURIComponent(taskId)}/items?limit=50`);
    expect(items.items.length).toBe(2);
    expect(items.next_cursor).toBeNull();

    const item = items.items[0];
    expect(item.fact_id).toBe('N0001');
    expect(item.task_id).toBe(taskId);
    expect(typeof item.claim_text).toBe('string');

    const one = await request<any>('GET', `/items/${encodeURIComponent(item.item_id)}`);
    expect(one.claim_text).toBe('公司成立于 1999 年');
    // B5 / 06 §5: argument never travels; explanation still has content.
    expect(Object.prototype.hasOwnProperty.call(one, 'argument')).toBe(false);
    expect(Object.prototype.hasOwnProperty.call(one, 'provider')).toBe(false);

    // A saved edit is visible on every read path (05 §1.6).
    const patched = await request<any>('PATCH', `/items/${encodeURIComponent(item.item_id)}`, {
      explanation: '人工改写的查证说明',
    });
    expect(patched.explanation).toBe('人工改写的查证说明');
    const reread = await request<any>('GET', `/items/${encodeURIComponent(item.item_id)}`);
    expect(reread.explanation).toBe('人工改写的查证说明');

    // Export data (B4: paged data only; the file is built client-side).
    const exp = await request<any>('GET', `/tasks/${encodeURIComponent(taskId)}/export-data?cursor=0&limit=100`);
    expect(exp.total).toBe(2);
    expect(exp.seq_ok).toBe(true);
    expect(exp.rows.length).toBe(2);
    expect(exp.rows[0].row_seq).toBe(1);
    expect(Object.prototype.hasOwnProperty.call(exp.rows[0], 'argument')).toBe(false);

    const stats = await request<any>('GET', `/tasks/${encodeURIComponent(taskId)}/stats`);
    expect(stats.task_id).toBe(taskId);

    const ledger = await request<any>('GET', '/credits/ledger?limit=20');
    expect(Array.isArray(ledger.entries)).toBe(true);

    const balance = await request<any>('GET', '/credits/balance');
    expect(typeof balance.balance).toBe('number');
    expect(['none', 'warn', 'critical']).toContain(balance.low_level);
  });

  it('refresh 轮换后 access token 可用（H-4）', async () => {
    const { session, client, request } = liveClient();
    const email = uniqueEmail('live-refresh');
    const reg = await request<any>('POST', '/auth/register', { email, password: PASSWORD });
    session.set('session', reg as never);

    const refreshed = await client.refresh();
    expect(refreshed.access_token).toBeTruthy();
    expect(refreshed.refresh_token).not.toBe(reg.refresh_token);
    expect((session.get('session') as any).access_token).toBe(refreshed.access_token);

    // The old refresh token is retired: reusing it must fail.
    await expect(request('POST', '/auth/refresh', { refresh_token: reg.refresh_token })).rejects.toMatchObject({
      status: 401,
    });

    const me = await request<any>('GET', '/me');
    expect(me.email).toBe(email);
  });
});

// ---- 2. 管理端 -----------------------------------------------------------

maybe('管理端', () => {
  it('登录 → 仪表盘 → 条目详情（argument/provider）→ 用户 → 审计', async () => {
    const adminEmail = uniqueEmail('live-admin');
    const { session, request } = liveClient();
    const reg = await request<any>('POST', '/auth/register', {
      email: adminEmail, password: PASSWORD, invite_code: 'INV-LIVE',
    });
    expect(reg.access_token).toBeTruthy();
    session.set('session', reg as never);

    // A normal account gets 403 E_FORBIDDEN, not 401.
    await expect(request('GET', '/admin/v1/stats')).rejects.toMatchObject({ status: 403, code: 'E_FORBIDDEN' });

    // Role escalation stays on the CLI path (ADR-039), same `users` table.
    await promoteAdmin(adminEmail);

    const me = await request<any>('GET', '/me');
    expect(me.role).toBe('admin');

    const stats = await request<any>('GET', '/admin/v1/stats');
    expect(stats.counts && typeof stats.counts.users).toBe('number');
    expect(Array.isArray(stats.providers)).toBe(true);

    const billing = await request<any>('GET', '/admin/v1/billing');
    expect(Array.isArray(billing.balance_buckets)).toBe(true);
    expect(typeof billing.today.consumed).toBe('number');

    const providers = await request<any>('GET', '/admin/v1/providers');
    expect(Array.isArray(providers.groups)).toBe(true);

    const quota = await request<any>('GET', '/admin/v1/quota');
    expect(Array.isArray(quota.snapshots)).toBe(true);

    const prompts = await request<any>('GET', '/admin/v1/prompts');
    expect(prompts.blocks.length).toBe(8);
    // 06 §5: no front-end ever carries prompt text.
    expect(JSON.stringify(prompts).includes('body')).toBe(false);
    expect(prompts.assemblies.full).toBeTruthy();

    // One item with internal fields: a regular user uploads, the admin reads it.
    const owner = await registerAndUpload('live-admin-owner');
    const adminItem = await request<any>('GET', `/admin/v1/items/${encodeURIComponent(owner.itemId)}`);
    // 05 §2.9: the console sees what the user DTO strips.
    expect(Object.prototype.hasOwnProperty.call(adminItem, 'argument')).toBe(true);
    expect(Object.prototype.hasOwnProperty.call(adminItem, 'provider')).toBe(true);
    expect(Object.prototype.hasOwnProperty.call(adminItem, 'prompt_version')).toBe(true);

    const list = await request<any>('GET', `/admin/v1/items?q=${encodeURIComponent(owner.factId)}`);
    expect(list.items.some((it: any) => it.item_id === owner.itemId)).toBe(true);

    const users = await request<any>('GET', `/admin/v1/users?q=${encodeURIComponent(owner.email)}`);
    expect(users.users.some((u: any) => u.email === owner.email)).toBe(true);

    const user = await request<any>('GET', `/admin/v1/users/${encodeURIComponent(owner.userId)}`);
    expect(user.email).toBe(owner.email);
    expect(typeof user.credit_balance).toBe('number');

    // Audit: the manual edit above must have left a trace.
    const audit = await request<any>('GET', `/admin/v1/audit?actor=${encodeURIComponent(owner.userId)}`);
    expect(Array.isArray(audit.actions)).toBe(true);
    expect(audit.entries.some((e: any) => e.action === 'item_edit')).toBe(true);

    // A credit grant writes an audit row and returns the new balance (D-12).
    const granted = await request<any>('POST', '/admin/v1/credits/grant', {
      user_id: owner.userId, delta: 10, reason: 'live-suite',
    });
    expect(granted.credit_balance).toBeGreaterThanOrEqual(10);

    // An admin cannot demote themselves.
    await expect(
      request('PATCH', `/admin/v1/users/${encodeURIComponent(me.user_id)}/role`, { role: 'user' }),
    ).rejects.toMatchObject({ status: expect.any(Number) });
  });
});

// ---- 3. sidepanel（真实 WS） --------------------------------------------

maybe('sidepanel', () => {
  it('WS 握手 → claim.submit → 事件 → item.review', async () => {
    const { session, request, client } = liveClient();
    const email = uniqueEmail('live-ws');
    const reg = await request<any>('POST', '/auth/register', { email, password: PASSWORD });
    session.set('session', reg as never);
    const key = await request<any>('POST', '/keys', { note: 'ws' });

    // The page's own entry point: live mode returns a real WebSocket (H-3).
    expect(client.wsUrl.startsWith('ws://')).toBe(true);
    const socket = new WebSocket(client.wsUrl);
    const frames: Frame[] = [];

    const waitFor = (predicate: (f: Frame) => boolean, ms = 10000) =>
      new Promise<Frame>((resolve, reject) => {
        const started = Date.now();
        const tick = setInterval(() => {
          const hit = frames.find(predicate);
          if (hit) {
            clearInterval(tick);
            resolve(hit);
          } else if (Date.now() - started > ms) {
            clearInterval(tick);
            reject(new Error(`timed out; saw: ${frames.map((f) => f.type).join(', ')}`));
          }
        }, 50);
      });

    await new Promise<void>((resolve, reject) => {
      const timer = setTimeout(() => reject(new Error('no hello_ack within 10s')), 10000);
      socket.onopen = () => {
        socket.send(
          JSON.stringify({
            v: 1, type: 'hello', payload: { app_key: key.key, client_version: 'live-test', last_event_id: 0 },
          }),
        );
      };
      socket.onerror = () => {
        clearTimeout(timer);
        reject(new Error('ws error'));
      };
      socket.onmessage = (ev) => {
        const frame = JSON.parse(String(ev.data)) as Frame;
        frames.push(frame);
        if (frame.type === 'hello_ack') {
          clearTimeout(timer);
          resolve();
        }
      };
    });

    const ack = frames.find((f) => f.type === 'hello_ack')!;
    expect(ack.payload.user_id).toBe(reg.user_id);
    expect(ack.payload.rigors).toContain('full');
    expect(typeof ack.payload.replay_truncated).toBe('boolean');

    const taskId = `WS-${Date.now()}`;
    socket.send(
      JSON.stringify({
        v: 1,
        type: 'claim.submit',
        payload: {
          client_msg_id: `cm_${Date.now()}`,
          source: 'page',
          claims: [{ task_id: taskId, fact_id: 'N0001', text: '公司成立于 1999 年', rigor: 'full' }],
        },
      }),
    );

    const created = await waitFor((f) => f.type === 'item.created');
    const item = created.payload.item;
    expect(item.fact_id).toBe('N0001');
    expect(item.task_id).toBe(taskId);

    // The item is readable over REST too: one data source, two paths.
    const viaRest = await request<any>('GET', `/items/${encodeURIComponent(item.item_id)}`);
    expect(viaRest.fact_id).toBe('N0001');

    // item.review: confirm writes `submitted` (progress accounting, Q15 / A9).
    socket.send(
      JSON.stringify({
        v: 1,
        type: 'item.review',
        payload: { item_id: item.item_id, action: 'confirm', external_action: 'continue' },
      }),
    );
    const reviewed = await waitFor(
      (f) => f.type === 'item.updated' && f.payload?.item?.item_id === item.item_id && f.payload.item.status === 'submitted',
    );
    expect(reviewed.payload.item.status).toBe('submitted');

    socket.close();
  });
});

// ---- helpers ------------------------------------------------------------

/**
 * Promote an account to admin.
 *
 * The promotion itself is the `api promote-admin` CLI (ADR-039 keeps role
 * escalation off the HTTP surface). The Go harness sets MSFV_LIVE_BIN so the
 * suite uses the same binary it started.
 */
async function promoteAdmin(email: string): Promise<void> {
  const bin = process.env.MSFV_LIVE_BIN;
  if (!bin) throw new Error('MSFV_LIVE_BIN is not set; the harness must pass it');
  await execFileAsync(bin, ['promote-admin', email], {
    env: { ...process.env, DATABASE_URL: process.env.MSFV_LIVE_DSN },
  });
}

/** Register a user, upload one row, return the ids the admin checks need. */
async function registerAndUpload(tag: string) {
  const { session, request } = liveClient();
  const email = uniqueEmail(tag);
  const reg = await request<any>('POST', '/auth/register', { email, password: PASSWORD });
  session.set('session', reg as never);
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
  const items = await request<any>('GET', `/tasks/${encodeURIComponent(taskId)}/items?limit=10`);
  const item = items.items[0];
  await request('PATCH', `/items/${encodeURIComponent(item.item_id)}`, {
    explanation: '人工编辑以便审计可见',
  });
  return { email, userId: reg.user_id, itemId: item.item_id, factId: item.fact_id };
}

afterAll(() => {
  // Nothing to tear down: the Go harness owns the server process.
});
