/**
 * Demo router: an in-memory implementation of the REST surface (06 §2).
 *
 * It answers every path the three front-ends use, from the demo world built out
 * of the contract samples. Nothing leaves the page: no network, no model, no
 * tools. Response shapes follow `server/testdata/contracts/` wherever a contract
 * pins the value.
 */
import {
  ADOPTION, ERRORS, RIGORS, buildWorld, userState, type DemoWorld, type ErrorKey,
} from './world';

export interface MockResult {
  ok: boolean;
  status: number;
  body: unknown;
}

function envelope(status: number, body: unknown): MockResult {
  return { ok: status >= 200 && status < 300, status, body };
}

function fail(world: DemoWorld, key: ErrorKey, extra?: Record<string, unknown>): MockResult {
  const e = ERRORS[key] as { code: string; status: number; message: string; scope?: string };
  const body: Record<string, unknown> = { code: e.code, message: e.message, trace_id: traceId(world) };
  if (e.scope) body.scope = e.scope;
  if (extra) Object.assign(body, extra);
  return envelope(e.status, body);
}

let traceSeq = 0;
function traceId(_world: DemoWorld): string {
  traceSeq += 1;
  return `tr_demo_${String(traceSeq).padStart(6, '0')}`;
}

type Kind = 'user' | 'admin';

function bearer(headers: Record<string, string>): Kind | null {
  const raw = headers.Authorization || headers.authorization || '';
  if (!raw) return null;
  const token = raw.replace(/^Bearer\s+/i, '');
  if (token === 'admin') return 'admin';
  if (token === 'user') return 'user';
  return null;
}

function apiKey(headers: Record<string, string>): Kind | null {
  const k = headers['X-Api-Key'] || headers['x-api-key'] || '';
  if (!k) return null;
  if (k.startsWith('ak_live_admin')) return 'admin';
  if (k.startsWith('ak_live_')) return 'user';
  return null;
}

function paginate<T>(list: T[], cursor: string | null, limit: number, key: keyof T): T[] {
  if (!cursor) return list.slice(0, limit > 0 ? limit : 50);
  const at = list.findIndex((x) => String(x[key]) === cursor);
  if (at < 0) return list.slice(0, limit > 0 ? limit : 50);
  return list.slice(at + 1, at + 1 + (limit > 0 ? limit : 50));
}

function findTask(world: DemoWorld, ref: string) {
  return world.tasks.find((x) => x.task_id === ref || x.external_task_id === ref);
}

/** 02 §1.3: the user projection never carries argument/provider/prompt_version. */
function toUserItem(it: Record<string, any>) {
  return {
    item_id: it.item_id,
    task_id: it.task_id,
    fact_id: it.fact_id,
    claim_text: it.claim_text,
    status: it.status,
    adoption_status: it.adoption_status,
    rewritten_claim: it.rewritten_claim,
    illusion: it.illusion,
    explanation: it.explanation,
    evidence_links: it.evidence_links,
    version: it.version,
    // DEMO-only fields the static UI needs and the server does not return yet.
    state: it.state,
    row_seq: it.row_seq,
    last_error_code: it.last_error_code || '',
  };
}

function loginBody(world: DemoWorld, kind: Kind) {
  const who = kind === 'admin' ? world.admin : world.user;
  return {
    user_id: who.user_id,
    authority: who.authority,
    rigors: who.rigors,
    access_token: kind === 'admin' ? 'admin' : 'user',
    refresh_token: kind === 'admin' ? 'rf_admin' : 'rf_user',
    expires_in: 900,
  };
}

function register(world: DemoWorld, body: any): MockResult {
  const email = String(body?.email || '').toLowerCase().trim();
  const password = String(body?.password || '');
  const code = String(body?.invite_code || '').trim();
  if (!/^[^@\s]+@[^@\s]+\.[^@\s]+$/.test(email)) return fail(world, 'validation', { message: '邮箱格式不正确' });
  if (password.length < 8) return fail(world, 'validation', { message: '密码长度需为 8–128 个字符' });
  if (world.signupPolicy.require_invite_code && !code) return fail(world, 'invite');
  if (code && code !== 'INV-DEMO') return fail(world, 'invite');
  const authority = code ? 'cobuilder' : 'basic';
  return envelope(201, {
    user_id: 'u_DEMO_NEW',
    email,
    authority,
    registered_via: code ? 'invite' : 'public',
    rigors: [...RIGORS[authority as 'cobuilder' | 'basic']],
    access_token: 'user',
    refresh_token: 'rf_demo_new',
    expires_in: 900,
  });
}

function login(world: DemoWorld, body: any): MockResult {
  const email = String(body?.email || '').toLowerCase().trim();
  const password = String(body?.password || '');
  if (email === world.admin.email && password === world.admin.password) return envelope(200, loginBody(world, 'admin'));
  if (email === world.user.email && password === world.user.password) return envelope(200, loginBody(world, 'user'));
  // 06 §2.1: never say which field was wrong.
  return fail(world, 'unauthorized');
}

export function createMockWorld(): DemoWorld {
  return buildWorld();
}

/** Answers one REST call from the demo world. */
export function route(
  world: DemoWorld,
  method: string,
  path: string,
  query: URLSearchParams,
  headers: Record<string, string>,
  body: any,
): MockResult {
  const m = method.toUpperCase();

  // Public auth (06 §2.1).
  if (m === 'GET' && path === '/auth/signup-policy') return envelope(200, world.signupPolicy);
  if (m === 'POST' && path === '/auth/register') return register(world, body);
  if (m === 'POST' && path === '/auth/login') return login(world, body);
  if (m === 'POST' && path === '/auth/refresh') {
    // 06 §2.1: the refresh token travels in the body and the pair rotates.
    const rt = String(body?.refresh_token || '');
    if (rt === 'rf_admin') return envelope(200, loginBody(world, 'admin'));
    if (rt === 'rf_user' || rt === 'rf_demo_new') return envelope(200, loginBody(world, 'user'));
    return fail(world, 'unauthorized');
  }

  // Account (06 §2.5). `role` is what lets the admin console decide to render.
  if (m === 'GET' && path === '/me') {
    const who = bearer(headers) || apiKey(headers);
    if (!who) return fail(world, 'unauthorized');
    if (who === 'admin') {
      return envelope(200, {
        user_id: world.admin.user_id, email: world.admin.email, authority: world.admin.authority,
        registered_via: 'invite', rigors: world.admin.rigors, role: 'admin',
        preferences: world.user.preferences,
      });
    }
    return envelope(200, {
      user_id: world.user.user_id, email: world.user.email, authority: world.user.authority,
      registered_via: world.user.registered_via, rigors: world.user.rigors, role: 'user',
      credits: world.user.balance, preferences: world.user.preferences,
    });
  }
  if (m === 'PATCH' && path === '/me/preferences') {
    Object.assign(world.user.preferences, body || {});
    return envelope(200, world.user.preferences);
  }
  if (m === 'POST' && path === '/me/invite-upgrade') {
    if (world.user.authority === 'cobuilder') return fail(world, 'conflict', { message: '账号已是高等级，无需升级' });
    if (body?.invite_code !== 'INV-DEMO') return fail(world, 'invite');
    world.user.authority = 'cobuilder';
    world.user.rigors = [...RIGORS.cobuilder];
    return envelope(200, { authority: 'cobuilder', rigors: world.user.rigors });
  }

  // Keys (06 §2.2).
  if (m === 'GET' && path === '/keys') {
    if (!bearer(headers)) return fail(world, 'unauthorized');
    return envelope(200, { keys: world.keys });
  }
  if (m === 'POST' && path === '/keys') {
    if (!bearer(headers)) return fail(world, 'unauthorized');
    const note = body?.note || '';
    const suffix = String(world.keys.length + 1).padStart(4, '0');
    const created = {
      id: `k_DEMO9${suffix}`, key: `ak_live_demo_${suffix}_only_shown_once`,
      key_prefix: 'ak_live_demo…', note, status: 'active', created_at: world.now, last_used_at: null,
    };
    world.keys.unshift({
      id: created.id, key_prefix: created.key_prefix, note, status: 'active',
      created_at: created.created_at, last_used_at: null,
    } as never);
    return envelope(201, created);
  }
  const keyMatch = /^\/keys\/([^/]+)$/.exec(path);
  if (keyMatch && m === 'PATCH') {
    // Q12 / D-3: PATCH disables (frequent, reversible).
    if (!bearer(headers)) return fail(world, 'unauthorized');
    if (body?.status !== 'disabled') return fail(world, 'validation', { message: 'status 只接受 disabled' });
    const k = world.keys.find((x) => x.id === keyMatch[1]);
    if (!k) return fail(world, 'not_found');
    k.status = 'disabled';
    return envelope(200, { id: keyMatch[1], status: 'disabled' });
  }
  if (keyMatch && m === 'DELETE') {
    // Q12 / D-3: DELETE removes the key permanently.
    if (!bearer(headers)) return fail(world, 'unauthorized');
    const before = world.keys.length;
    world.keys = world.keys.filter((k) => k.id !== keyMatch[1]);
    if (world.keys.length === before) return fail(world, 'not_found');
    return envelope(200, { id: keyMatch[1], deleted: true });
  }

  // Credits (06 §2.2).
  if (m === 'GET' && path === '/credits/balance') {
    if (!apiKey(headers) && !bearer(headers)) return fail(world, 'unauthorized');
    const bal = world.user.balance as number;
    const th = world.user.thresholds as { warn: number; critical_estimated: number };
    const level = bal < th.critical_estimated ? 'critical' : bal < th.warn ? 'warn' : 'none';
    const price = Math.max(th.critical_estimated, 1);
    return envelope(200, {
      balance: bal, low_level: level, estimated_remaining_items: Math.floor(bal / price),
      thresholds: { warn: th.warn, critical_estimated: th.critical_estimated },
    });
  }
  if (m === 'GET' && path === '/credits/ledger') {
    if (!bearer(headers)) return fail(world, 'unauthorized');
    const type = query.get('type') || '';
    const from = query.get('from') || '';
    const to = query.get('to') || '';
    const rows = world.ledger.filter((e) => {
      if (type && e.type !== type) return false;
      if (from && e.created_at.slice(0, 10) < from) return false;
      if (to && e.created_at.slice(0, 10) > to) return false;
      return true;
    });
    const limit = parseInt(query.get('limit') || '50', 10);
    const page = paginate(rows as any[], query.get('cursor'), limit, 'id');
    const last = page.length ? page[page.length - 1].id : null;
    return envelope(200, { entries: page, next_cursor: rows.length > page.length && last !== null ? last : null });
  }
  if (m === 'POST' && path === '/credits/recharge') {
    if (!bearer(headers)) return fail(world, 'unauthorized');
    return fail(world, 'payment');
  }

  // Tasks (06 §2.3).
  if (m === 'POST' && path === '/tasks') {
    if (!apiKey(headers) && !bearer(headers)) return fail(world, 'unauthorized');
    const ext = body?.external_task_id || '';
    const existing = world.tasks.find((t) => t.external_task_id === ext);
    if (existing) {
      return envelope(200, {
        task_id: existing.task_id, external_task_id: existing.external_task_id, source: existing.source,
        status: existing.status, rigor: existing.rigor, created: false,
      });
    }
    const t = {
      task_id: `t_DEMO${String(Date.now()).slice(-6)}`, external_task_id: ext,
      source: body?.source || 'page', status: 'running', rigor: body?.rigor || 'full',
      total_items: 0, progress: 0,
      counts: { total: 0, queued: 0, verifying: 0, ready: 0, blocked: 0, failed: 0, submitted: 0, archived: 0 },
      created_at: world.now, updated_at: world.now,
    };
    world.tasks.unshift(t as never);
    return envelope(200, {
      task_id: t.task_id, external_task_id: t.external_task_id, source: t.source,
      status: t.status, rigor: t.rigor, created: true,
    });
  }
  if (m === 'GET' && path === '/tasks') {
    if (!apiKey(headers) && !bearer(headers)) return fail(world, 'unauthorized');
    const limit = parseInt(query.get('limit') || '50', 10);
    const page = paginate(world.tasks as any[], query.get('cursor'), limit, 'task_id');
    const last = page.length ? page[page.length - 1].task_id : null;
    return envelope(200, {
      tasks: page.map((x) => ({
        task_id: x.task_id, external_task_id: x.external_task_id, source: x.source,
        status: x.status, rigor: x.rigor, total_items: x.total_items,
        created_at: x.created_at, updated_at: x.updated_at,
      })),
      next_cursor: world.tasks.length > page.length && last ? last : null,
    });
  }
  const taskMatch = /^\/tasks\/([^/]+)$/.exec(path);
  if (taskMatch && m === 'GET') {
    const found = findTask(world, taskMatch[1]);
    if (!found) return fail(world, 'not_found');
    return envelope(200, found);
  }
  const statsMatch = /^\/tasks\/([^/]+)\/stats$/.exec(path);
  if (statsMatch && m === 'GET') {
    const st = findTask(world, statsMatch[1]);
    if (!st) return fail(world, 'not_found');
    const mine = world.items.filter((x) => x.task_id === st.external_task_id);
    const done = mine.filter((x) => x.status === 'submitted').length;
    return envelope(200, {
      task_id: st.task_id,
      date: query.get('date') || world.now.slice(0, 10),
      submitted_today: done,
      completed_today: done,
      total_items: st.total_items || mine.length,
    });
  }
  const itemsMatch = /^\/tasks\/([^/]+)\/items$/.exec(path);
  if (itemsMatch && m === 'GET') {
    const it = findTask(world, itemsMatch[1]);
    if (!it) return fail(world, 'not_found');
    let list = world.items.filter((x) => x.task_id === it.external_task_id);
    const want = query.get('status') || '';
    const wantState = query.get('state') || '';
    if (want) list = list.filter((x) => x.status === want);
    if (wantState) {
      // 05 §1.6: the user state spans several internal statuses (Q9).
      list = list.filter((x) => x.state === wantState);
    }
    const limit = parseInt(query.get('limit') || '50', 10);
    const page = paginate(list as any[], query.get('cursor'), limit, 'item_id');
    const last = page.length ? page[page.length - 1].item_id : null;
    return envelope(200, {
      items: page.map(toUserItem),
      next_cursor: list.length > page.length && last ? last : null,
    });
  }
  const exportMatch = /^\/tasks\/([^/]+)\/export-data$/.exec(path);
  if (exportMatch && m === 'GET') {
    if (!apiKey(headers) && !bearer(headers)) return fail(world, 'unauthorized');
    return envelope(200, {
      task_id: world.exportMeta.task_id, total: world.exportMeta.total, seq_ok: world.exportMeta.seq_ok,
      rows: world.exportRows, next_cursor: null,
    });
  }
  if (m === 'POST' && path === '/upload/xlsx') {
    if (!bearer(headers) && !apiKey(headers)) return fail(world, 'unauthorized');
    const uploaded: any[] = body?.rows || [];
    let accepted = 0;
    const rejected: any[] = [];
    for (let r = 0; r < uploaded.length; r++) {
      const row = uploaded[r];
      if (!row || !row.fact_id) {
        rejected.push({ row_seq: row ? row.row_seq : r + 1, reason: 'E_VALIDATION', field: 'fact_id' });
        continue;
      }
      accepted += 1;
      world.items.push({
        item_id: `it_u_DEMO0001_208272_${row.fact_id}`, task_id: '208272', fact_id: row.fact_id,
        status: 'queued', adoption_status: '', rewritten_claim: '', illusion: null, explanation: '',
        evidence_links: [], version: 1, claim_text: row.claim || '', row_seq: row.row_seq, state: 'processing',
      } as never);
    }
    return envelope(202, {
      task_id: body?.query_id || '208272', internal_task_id: 't_DEMO208272',
      accepted_rows: accepted,
      skipped_rows: uploaded.filter((x) => x && x.claim === '').length,
      rejected_rows: rejected.length ? rejected : null,
    });
  }

  // Items (06 §2.3).
  const itemMatch = /^\/items\/([^/]+)$/.exec(path);
  if (itemMatch) {
    const target = world.itemDetail[itemMatch[1]];
    if (!target) return fail(world, 'not_found');
    if (m === 'GET') return envelope(200, toUserItem(target));
    if (m === 'PATCH') {
      const patch = body || {};
      if (patch.adoption_status !== undefined) {
        if (!ADOPTION.some((a) => a.value === patch.adoption_status)) {
          return fail(world, 'validation', { message: 'adoption_status 取值不合法' });
        }
        target.adoption_status = patch.adoption_status;
      }
      if (patch.adoption_status === 'rewrite' && !String(patch.rewritten_claim || '').trim()) {
        return fail(world, 'validation', { message: '改写结论必须填写改写后的陈述' });
      }
      if (patch.rewritten_claim !== undefined) target.rewritten_claim = patch.rewritten_claim;
      if (patch.explanation !== undefined) target.explanation = patch.explanation;
      if (patch.evidence_links !== undefined) {
        const kept: any[] = [];
        for (const raw of patch.evidence_links || []) {
          const url = String(raw || '').trim();
          if (!url) continue;
          const before = (target.evidence_links || []).find((l: any) => l.url === url);
          kept.push(before || { url, raw_key_text: [], authority: false });
        }
        target.evidence_links = kept;
      }
      target.version += 1;
      world.audit.unshift({
        id: world.audit[0].id + 1, actor_type: 'user', actor_id: world.user.user_id,
        action: 'item_edit', target: target.item_id, detail_json: JSON.stringify(patch), created_at: world.now,
      } as never);
      return envelope(200, toUserItem(target));
    }
    if (m === 'DELETE') {
      // 02 §2.3: deleting the current version removes it and restores history.
      // The demo world keeps a flat list, so the common no-history case applies.
      delete world.itemDetail[itemMatch[1]];
      world.items = world.items.filter((x) => x.item_id !== itemMatch[1]);
      return envelope(200, { item_id: target.item_id, deleted: true, status: 'deleted' });
    }
  }
  const retryMatch = /^\/items\/([^/]+)\/retry$/.exec(path);
  if (retryMatch && m === 'POST') {
    const it = world.itemDetail[retryMatch[1]];
    if (!it) return fail(world, 'not_found');
    if (it.status === 'archived') return fail(world, 'validation', { message: '已归档条目不可重试' });
    it.status = 'queued';
    it.state = 'processing';
    it.last_error_code = '';
    return envelope(200, toUserItem(it));
  }
  const recheckMatch = /^\/items\/([^/]+)\/recheck$/.exec(path);
  if (recheckMatch && m === 'POST') {
    const old = world.itemDetail[recheckMatch[1]];
    if (!old) return fail(world, 'not_found');
    const th = world.user.thresholds as { critical_estimated: number };
    if (world.user.balance < th.critical_estimated) return fail(world, 'quota');
    old.status = 'archived';
    old.state = 'archived';
    // A10 / Q17: attempt 0 is the current version; the old one becomes history.
    const nextId = `${old.item_id}_h1`;
    const copy = {
      ...old, item_id: nextId, status: 'queued', state: userState('queued') ? 'processing' : 'pending',
      adoption_status: '', rewritten_claim: '', explanation: '', illusion: null, evidence_links: [], version: 1,
    };
    world.itemDetail[nextId] = copy;
    world.items.push(copy as never);
    world.user.balance -= th.critical_estimated;
    return envelope(202, { item_id: nextId, fact_id: old.fact_id, attempt: 0, status: 'queued' });
  }

  // Feedback (06 §2.4).
  if (m === 'POST' && path === '/feedback') {
    if (!apiKey(headers) && !bearer(headers)) return fail(world, 'unauthorized');
    const results: any[] = [];
    for (const fb of body?.items || []) {
      const hit = world.itemDetail[fb.item_id];
      let done = false;
      if (hit && hit.illusion) {
        for (const section of hit.illusion.content) {
          for (const ev of section.verification_note.content) {
            if (ev.content_id === fb.content_id) {
              ev.feedback = fb.feedback;
              done = true;
            }
          }
        }
        if (done) {
          hit.evidence_links = (hit.evidence_links || []).filter(
            (l: any) => !hit.illusion.content.some((sec: any) => sec.verification_note.content.some((ev: any) => ev.link === l.url && ev.feedback === 'unrelated')),
          );
          hit.version += 1;
        }
      }
      results.push({ item_id: fb.item_id, content_id: fb.content_id, ok: done });
    }
    return envelope(200, { results });
  }

  // Admin routes (ADR-039).
  if (path.startsWith('/admin/v1/') || path.startsWith('/admin/')) {
    const auth = bearer(headers);
    const key = apiKey(headers);
    if (!auth && !key) return fail(world, 'unauthorized');
    if (auth !== 'admin' && key !== 'admin') return fail(world, 'forbidden');
    return adminRoute(world, m, path, query, body);
  }

  return envelope(404, {
    code: 'E_NOT_FOUND', message: `演示环境未实现该接口：${m} ${path}`, trace_id: traceId(world),
  });
}

function adminRoute(world: DemoWorld, m: string, path: string, query: URLSearchParams, body: any): MockResult {
  if (path === '/admin/v1/stats') return envelope(200, world.adminStats);

  const aItem = /^\/admin\/v1\/items\/([^/]+)$/.exec(path);
  if (aItem && m === 'GET') {
    const userItem = world.itemDetail[aItem[1]];
    if (!userItem) return fail(world, 'not_found');
    const mine = world.toolCalls.filter((c) => c.item_id === userItem.item_id);
    const searches = mine.filter((c) => c.kind === 'search').length;
    const fetches = mine.filter((c) => c.kind === 'fetch').length;
    const toolMu = Math.round((searches * world.toolRate.search + fetches * world.toolRate.fetch) * 1e6);
    const modelMu = Math.round(toolMu * 0.98);
    return envelope(200, {
      ...toUserItem(userItem),
      // 05 §2.9: admin sees what the user DTO strips.
      argument: userItem.explanation,
      claim_text: userItem.claim_text,
      provider: 'opencode',
      prompt_version: world.promptVersions[0].version,
      rigor: 'full',
      attempt: 1,
      row_seq: userItem.row_seq,
      workflow: 'pending',
      search_calls: 2,
      fetch_calls: 1,
      tokens_total: 13194,
      budget_exhausted: false,
      retry_count: 0,
      manual_retry_count: 0,
      last_error_code: userItem.last_error_code || '',
      created_at: world.now,
      tool_calls: mine,
      tool_cost: {
        search_calls: searches, fetch_calls: fetches,
        tool_cost_micros: toolMu, model_cost_micros: modelMu, total_cost_micros: toolMu + modelMu,
        tokens_in: 18450, tokens_out: 1180, provider: 'opencode',
        created_at: world.now, has_cost_detail: true,
      },
      detail: {
        user_id: 1, internal_id: 100 + (userItem.row_seq || 0),
        manual_edit: userItem.version > 1, illusion_raw: userItem.illusion,
      },
    });
  }
  const aUser = /^\/admin\/v1\/users\/([^/]+)$/.exec(path);
  if (aUser && m === 'GET') {
    const au = world.adminUsers.find((u) => u.user_id === aUser[1]);
    if (!au) return fail(world, 'not_found');
    return envelope(200, { detail: { internal_id: 1 }, ...au });
  }
  if (path === '/admin/v1/users' && m === 'GET') {
    const q = (query.get('q') || '').toLowerCase();
    const status = query.get('status') || '';
    const users = world.adminUsers.filter((u) => {
      if (q && !String(u.email).toLowerCase().includes(q) && !String(u.user_id).toLowerCase().includes(q)) return false;
      if (status && u.status !== status) return false;
      return true;
    });
    return envelope(200, { users, next_cursor: null });
  }
  if (path === '/admin/v1/items' && m === 'GET') {
    const fq = (query.get('q') || '').toLowerCase();
    const status = query.get('status') || '';
    const stateKey = query.get('state') || '';
    const rows = world.items
      .filter((x) => {
        if (fq && !x.fact_id.toLowerCase().includes(fq) && !x.item_id.toLowerCase().includes(fq)) return false;
        if (status && x.status !== status) return false;
        if (stateKey && x.state !== stateKey) return false;
        return true;
      })
      .map((x) => ({
        item_id: x.item_id, task_id: x.task_id, fact_id: x.fact_id, status: x.status, state: x.state,
        adoption_status: x.adoption_status, claim_text: x.claim_text, version: x.version, created_at: world.now,
      }));
    return envelope(200, { items: rows, next_cursor: null });
  }
  if (path === '/admin/v1/tool-calls' && m === 'GET') {
    const itemFilter = query.get('item_id') || '';
    const kindFilter = query.get('kind') || '';
    if (kindFilter && kindFilter !== 'search' && kindFilter !== 'fetch') {
      return fail(world, 'validation', { message: 'kind 只能是 search 或 fetch' });
    }
    const limit = parseInt(query.get('limit') || '100', 10);
    const calls = world.toolCalls
      .filter((c) => (!itemFilter || c.item_id === itemFilter) && (!kindFilter || c.kind === kindFilter))
      .slice(0, limit);
    return envelope(200, { calls, next_cursor: null });
  }
  if (path === '/admin/v1/tool-usage' && m === 'GET') {
    const since = query.get('since') || '2026-10-23T09:00:00Z';
    const calls = world.toolCalls;
    const searches = calls.filter((c) => c.kind === 'search').length;
    const fetches = calls.filter((c) => c.kind === 'fetch').length;
    const hits = calls.filter((c) => c.from_cache).length;
    const failures = calls.filter((c) => (c as any).error_code).length;
    const chars = calls.reduce((a, c) => a + c.chars_out, 0);
    const rate = world.toolRate;
    const toolMicros = Math.round((searches * rate.search + fetches * rate.fetch) * 1e6);
    // DEMO: model spend priced so the split matches the measured 20-row run.
    const modelMicros = Math.round(toolMicros * 0.98);
    const domainMap: Record<string, { domain: string; calls: number; cache_hits: number }> = {};
    for (const c of calls) {
      if (c.kind !== 'fetch' || !c.domain) continue;
      domainMap[c.domain] = domainMap[c.domain] || { domain: c.domain, calls: 0, cache_hits: 0 };
      domainMap[c.domain].calls += 1;
      if (c.from_cache) domainMap[c.domain].cache_hits += 1;
    }
    const topDomains = Object.values(domainMap).sort((a, b) => b.calls - a.calls);
    return envelope(200, {
      since, window: 'custom',
      totals: {
        searches, fetches, cache_hits: hits,
        cache_hit_rate: calls.length ? hits / calls.length : 0,
        failures, chars_out: chars,
      },
      cost: { tool_micros: toolMicros, model_micros: modelMicros, total_micros: toolMicros + modelMicros, currency: 'CNY' },
      rates: { search_per_call: rate.search, fetch_per_call: rate.fetch },
      top_domains: topDomains,
      per_day: world.toolPerDay,
    });
  }
  if (path === '/admin/v1/audit' && m === 'GET') {
    const actor = query.get('actor') || '';
    const action = query.get('action') || '';
    const logs = world.audit.filter((a) => (!actor || a.actor_id === actor) && (!action || a.action === action));
    return envelope(200, {
      entries: logs, next_cursor: null,
      actions: ['item_edit', 'invite_upgrade', 'credit_grant', 'register'],
    });
  }
  if (path === '/admin/v1/billing' && m === 'GET') {
    return envelope(200, {
      balance_buckets: [
        { label: '0', count: 2 }, { label: '1–49', count: 11 },
        { label: '50–199', count: 19 }, { label: '200+', count: 5 },
      ],
      today: { consumed: 214, granted: 30, refunded: 5, failed_unbilled: 7 },
      window_30d: { consumed: 4820, items: 964 },
    });
  }
  if (path === '/admin/v1/providers' && m === 'GET') {
    return envelope(200, {
      groups: [
        { provider: 'opencode', model: 'claude-sonnet-4-5', prompt_version: 'pv_20261022_3', calls: 1860, failures: 41, success_rate: 0.978, tokens: 1849200, p50_latency_ms: 18400 },
        { provider: 'deepseek', model: 'deepseek-chat', prompt_version: 'pv_20261022_3', calls: 122, failures: 9, success_rate: 0.926, tokens: 118400, p50_latency_ms: 12600 },
      ],
    });
  }
  if (path === '/admin/v1/quota' && m === 'GET') {
    return envelope(200, { snapshots: world.quota, tightest: 'monthly' });
  }
  if (path === '/admin/v1/prompts' && m === 'GET') {
    return envelope(200, {
      blocks: world.promptBlocks,
      versions: world.promptVersions,
      assemblies: {
        full: '【角色与总则】…【采纳判定规则】…【证据与权威性】…【原文锚点规则】…【输出模板】…【示例】…【收尾约束】',
        norm: '【角色与总则】…【采纳判定规则】…【证据与权威性】…【输出模板】…【示例】…【收尾约束】',
        lite: '【角色与总则】…【采纳判定规则】…【输出模板】…【lite 档差异】…【收尾约束】',
      },
    });
  }
  if (path === '/admin/v1/credits/grant' && m === 'POST') {
    const target = world.adminUsers.find((u) => u.user_id === body?.user_id);
    if (!target) return fail(world, 'not_found');
    const delta = parseInt(String(body?.delta || 0), 10);
    if (!delta) return fail(world, 'validation', { message: '数量必填' });
    target.credit_balance += delta;
    world.audit.unshift({
      id: world.audit[0].id + 1, actor_type: 'admin', actor_id: world.admin.user_id,
      action: 'credit_grant', target: target.user_id,
      detail_json: JSON.stringify({ delta, reason: body?.reason || '' }), created_at: world.now,
    } as never);
    return envelope(200, { user_id: target.user_id, credit_balance: target.credit_balance });
  }
  const roleMatch = /^\/admin\/v1\/users\/([^/]+)\/role$/.exec(path);
  if (roleMatch && m === 'PATCH') {
    const ru = world.adminUsers.find((u) => u.user_id === roleMatch[1]);
    if (!ru) return fail(world, 'not_found');
    if (body?.role !== 'admin' && body?.role !== 'user') return fail(world, 'validation', { message: 'role 取值不合法' });
    ru.role = body.role;
    world.audit.unshift({
      id: world.audit[0].id + 1, actor_type: 'admin', actor_id: world.admin.user_id,
      action: 'role_change', target: ru.user_id, detail_json: JSON.stringify(body), created_at: world.now,
    } as never);
    return envelope(200, { user_id: ru.user_id, role: ru.role });
  }
  return envelope(404, { code: 'E_NOT_FOUND', message: `演示环境未实现该接口：${path}`, trace_id: traceId(world) });
}
