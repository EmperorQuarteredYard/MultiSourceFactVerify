// 管理端演示数据：与 /admin/v1 契约同形，状态随操作推进（仅演示与页面测试）。
import type { DemoRequest, DemoResponse } from '../api/client';
import { fail, iso, ok, paginateById, validation } from './respond';

export interface AdminUserSnapshot {
  user_id: string;
  email: string;
  authority: string;
  role: string;
  status: string;
  credit_balance: number;
  registered_via: string;
  default_rigor: string;
  created_at: string;
  upgraded_at: string | null;
}

export interface AdminBatchSnapshot {
  batch_id: string;
  batch_name: string;
  stage: string;
  rigor: string;
  total_tasks: number;
  created_at: string;
  owner_id: string;
}

export interface AdminTaskSnapshot {
  task_id: string;
  batch_id: string;
  fact_id: string;
  owner_id: string;
  status: string;
  stage: string;
  adoption_status: string | null;
  updated_at: string;
}

export interface AdminTaskEvidence {
  content_id: string;
  link: string;
  argument: string;
  raw_key_text: string[];
  authority: boolean;
  authority_basis: string;
  feedback: string;
  feedback_source: string;
  page_state: string;
  hit_result: string;
}

export interface AdminTaskDetailInput extends AdminTaskSnapshot {
  task_text: string;
  row_seq: number | null;
  rigor: string;
  explanation: string;
  rewritten_claim: string;
  provider: string | null;
  model: string | null;
  prompt_version: string | null;
  evidence_links: AdminTaskEvidence[];
  versions: Array<{ task_id: string; attempt: number; current: boolean }>;
}

export interface AdminDeps {
  user: () => AdminUserSnapshot & { keys?: number };
  batches: () => AdminBatchSnapshot[];
  tasks: () => AdminTaskSnapshot[];
  task: (id: string) => AdminTaskDetailInput | null;
  balance: () => number;
  addBalance: (delta: number) => void;
}

interface InviteRec {
  id: number;
  code: string;
  status: string;
  max_uses: number;
  used_count: number;
  expires_at: string | null;
  note: string;
  created_at: string;
}

interface PromptRec {
  id: number;
  version: string;
  status: string;
  gray_ratio: number;
  note: string;
  blocks: Record<string, unknown>;
  created_at: string;
}

interface RuleRec {
  id: number;
  domain: string;
  kind: string;
  source: string;
  sample_count: number;
  unrelated_ratio: number;
  status: string;
  updated_at: string;
}

interface AuditRec {
  id: number;
  actor_type: string;
  actor_id: string;
  action: string;
  target: string;
  detail: unknown;
  ip_hash: string | null;
  created_at: string;
}

const TOOL_CALLS = [
  { id: 3, kind: 'web_fetch', target: 'https://example.gov.cn/about', domain: 'example.gov.cn', from_cache: false, result_count: 1, chars_out: 6120, latency_ms: 1640, rag_level: 'l2', error_code: null },
  { id: 2, kind: 'web_search', target: '星海市 成立 年份', domain: '', from_cache: true, result_count: 8, chars_out: 3210, latency_ms: 120, rag_level: 'l1', error_code: null },
  { id: 1, kind: 'web_fetch', target: 'https://news.example.com/a', domain: 'news.example.com', from_cache: false, result_count: 1, chars_out: 8900, latency_ms: 2210, rag_level: null, error_code: null },
];

const MODEL_CALLS = [
  { id: 6, turn_index: 1, provider: 'opencode-go', model: 'deepseek-v4.1-flash', protocol: 'anthropic', prompt_version: 'pv_20261210_1', server_version: 'v0.1.0', status_code: 200, ttft_ms: null, ttaft_ms: 1240, tokens_per_sec: 46.2, latency_ms: 8400, tokens_in: 11820, tokens_cached: 9600, tokens_out: 260, error_code: null, response_digest: '结论：改写。依据市政府网站……' },
  { id: 5, turn_index: 0, provider: 'opencode-go', model: 'deepseek-v4.1-flash', protocol: 'anthropic', prompt_version: 'pv_20261210_1', server_version: 'v0.1.0', status_code: 200, ttft_ms: 640, ttaft_ms: null, tokens_per_sec: 38.5, latency_ms: 4200, tokens_in: 9400, tokens_cached: 0, tokens_out: 120, error_code: null, response_digest: '需要检索：成立时间……' },
  { id: 4, turn_index: 0, provider: 'deepseek', model: 'deepseek-chat', protocol: 'openai', prompt_version: 'pv_20261209_2', server_version: 'v0.1.0', status_code: 200, ttft_ms: 910, ttaft_ms: null, tokens_per_sec: 31.2, latency_ms: 5100, tokens_in: 8800, tokens_cached: 0, tokens_out: 150, error_code: null, response_digest: '复核中……' },
];

export class DemoAdmin {
  private invites: InviteRec[] = [];
  private prompts: PromptRec[] = [];
  private rules: RuleRec[] = [];
  private audits: AuditRec[] = [];
  private seq = 100;
  private fallback = false;
  private signupEnabled = true;
  private budget = { rigor: 'full', max_search_per_task: 3, max_fetch_per_task: 12, fetch_text_max_chars: 8000, max_tokens_per_task: 32768 };
  private userOverrides = new Map<string, Record<string, unknown>>();
  private cachedUsers: Array<AdminUserSnapshot & { keys: number }>;
  private readonly now: () => number;

  constructor(private deps: AdminDeps, options: { now?: () => Date } = {}) {
    this.now = () => (options.now ?? (() => new Date()))().getTime();
    this.cachedUsers = [
      { ...deps.user(), keys: 1 },
      { user_id: 'u_demo0002', email: 'li***@example.com', authority: 'basic', role: 'user', status: 'active', credit_balance: 42, registered_via: 'public', default_rigor: 'norm', created_at: iso(this.now() - 12 * 86400_000), upgraded_at: null, keys: 1 },
      { user_id: 'u_demo0003', email: 'wa***@example.com', authority: 'cobuilder', role: 'user', status: 'active', credit_balance: 310, registered_via: 'invite', default_rigor: 'full', created_at: iso(this.now() - 30 * 86400_000), upgraded_at: iso(this.now() - 20 * 86400_000), keys: 2 },
      { user_id: 'u_demo0004', email: 'zh***@example.com', authority: 'basic', role: 'user', status: 'suspended', credit_balance: 0, registered_via: 'public', default_rigor: 'full', created_at: iso(this.now() - 3 * 86400_000), upgraded_at: null, keys: 0 },
    ];
    this.invites = [
      { id: 2, code: 'INV-7FG2K9', status: 'active', max_uses: 5, used_count: 2, expires_at: null, note: '冷启动', created_at: iso(this.now() - 6 * 86400_000) },
      { id: 1, code: 'INV-3QX8M1', status: 'active', max_uses: 1, used_count: 1, expires_at: null, note: '种子用户', created_at: iso(this.now() - 15 * 86400_000) },
    ];
    this.prompts = [
      { id: 3, version: 'pv_20261210_1', status: 'active', gray_ratio: 1, note: '收紧 raw_key_text', blocks: this.defaultBlocks('必须给出证据原文片段'), created_at: iso(this.now() - 86400_000) },
      { id: 2, version: 'pv_20261209_2', status: 'archived', gray_ratio: 0, note: '上一版', blocks: this.defaultBlocks('给出证据原文'), created_at: iso(this.now() - 2 * 86400_000) },
      { id: 1, version: 'pv_20261201_1', status: 'archived', gray_ratio: 0, note: '初版', blocks: this.defaultBlocks('证据原文'), created_at: iso(this.now() - 9 * 86400_000) },
    ];
    this.rules = [
      { id: 3, domain: 'content-farm.example', kind: 'observe', source: 'stat', sample_count: 240, unrelated_ratio: 0.72, status: 'pending', updated_at: iso(this.now() - 3600_000) },
      { id: 2, domain: 'news.example.com', kind: 'white', source: 'manual', sample_count: 88, unrelated_ratio: 0.05, status: 'approved', updated_at: iso(this.now() - 5 * 86400_000) },
      { id: 1, domain: 'spam.example.net', kind: 'black', source: 'manual', sample_count: 130, unrelated_ratio: 0.91, status: 'approved', updated_at: iso(this.now() - 8 * 86400_000) },
    ];
    this.audits = [
      { id: 3, actor_type: 'admin', actor_id: 'u_demo0001', action: 'prompt_activate', target: 'prompt:3', detail: { diff: 'constraints' }, ip_hash: null, created_at: iso(this.now() - 3600_000) },
      { id: 2, actor_type: 'admin', actor_id: 'u_demo0001', action: 'credits_grant', target: 'user:u_demo0002', detail: { credits: 20, reason: '补偿' }, ip_hash: null, created_at: iso(this.now() - 86400_000) },
      { id: 1, actor_type: 'admin', actor_id: 'u_demo0001', action: 'signup_policy_patch', target: 'public_signup_enabled:true', detail: { reason: '冷启动结束' }, ip_hash: null, created_at: iso(this.now() - 3 * 86400_000) },
    ];
  }

  handle(req: DemoRequest): DemoResponse | null {
    const { method, path, query, body } = req;
    const b = (body ?? {}) as Record<string, unknown>;
    if (!path.startsWith('/admin/v1')) return null;
    if (this.deps.user().role !== 'admin') return fail(403, 'E_FORBIDDEN', '无权限访问管理端');
    let m: RegExpExecArray | null;

    // ---- 仪表盘
    if (method === 'GET' && path === '/admin/v1/metrics') {
      const tasks = this.deps.tasks();
      const finished = tasks.filter((t) => t.status === 'finish').length;
      const failed = tasks.filter((t) => t.status === 'verify_failed').length;
      const blocked = tasks.filter((t) => t.status === 'verify_blocked').length;
      return ok({
        window: query.window || '24h',
        since: iso(this.now() - 86400_000),
        throughput: { tasks_total: tasks.length, tasks_finished: finished, tasks_failed: failed, tasks_blocked: blocked, retry_manual: 3, retry_auto: 1 },
        streaming: {
          ttft_ms: { p50: 640, p95: 1900 },
          ttaft_ms: { p50: 980, p95: 3200, samples: 3 },
          tokens_per_sec: { p50: 42.5, p95: 78.1 },
          sample_ratio: 0.998,
        },
        success: { model_response_rate: 0.981, parse_rate: 0.967 },
        budget: { exhausted_ratio: 0.011 },
        cost: { tool_micros: 12400000, model_micros: 30120000, currency: 'CNY' },
      });
    }
    if (method === 'GET' && path === '/admin/v1/provider-quota') return ok(this.quota());
    if (method === 'POST' && path === '/admin/v1/provider-quota/fallback') {
      this.fallback = Boolean(b.enable);
      this.audit('provider_fallback', `enable:${this.fallback}`, { reason: b.reason ?? '' });
      return ok(this.quota());
    }

    // ---- 工具与成本
    if (method === 'GET' && path === '/admin/v1/tool-usage') {
      return ok({
        since: iso(this.now() - 86400_000),
        totals: { calls: 5820, cache_hits: 2130, cache_hit_rate: 0.366, failures: 14, chars_out: 18420000 },
        by_kind: [
          { kind: 'web_search', calls: 3120, cache_hits: 1400, failures: 4 },
          { kind: 'web_fetch', calls: 2610, cache_hits: 705, failures: 10 },
          { kind: 'rag_search', calls: 90, cache_hits: 25, failures: 0 },
        ],
        cost: { tool_micros: 29100000, model_micros: 30120000, total_micros: 59220000, currency: 'CNY' },
        rates: { web_search_per_call: 0.005, web_fetch_per_call: 0.005 },
        top_domains: [
          { domain: 'example.gov.cn', calls: 44, cache_hits: 12 },
          { domain: 'news.example.com', calls: 31, cache_hits: 9 },
        ],
        rag: { l1: 1400, l2: 705, l3: 90, miss: 3625 },
      });
    }
    if (method === 'GET' && path === '/admin/v1/tool-calls') {
      const kind = query.kind;
      const rows = TOOL_CALLS.filter((r) => !kind || r.kind === kind).map((r, i) => ({
        ...r,
        created_at: iso(this.now() - (i + 1) * 60_000),
      }));
      return ok(paginateById(rows, query, 100));
    }
    if (method === 'GET' && path === '/admin/v1/model-calls') {
      const rows = MODEL_CALLS.filter(
        (r) =>
          (!query.provider || r.provider === query.provider) &&
          (!query.prompt_version || r.prompt_version === query.prompt_version) &&
          (!query.turn_index || String(r.turn_index) === query.turn_index),
      ).map((r, i) => ({ ...r, created_at: iso(this.now() - (i + 1) * 60_000) }));
      return ok(paginateById(rows, query, 100));
    }
    if (method === 'GET' && path === '/admin/v1/cost-summary') {
      return ok({
        window: query.window || '7d',
        groups: [
          { provider: 'opencode-go', model: 'deepseek-v4.1-flash', prompt_version: 'pv_20261210_1', server_version: 'v0.1.0', annotation_tasks: 4120, tool_micros: 21000000, model_micros: 28000000, p50_cost_micros: 12000, p90_cost_micros: 27000, p99_cost_micros: 58000 },
          { provider: 'deepseek', model: 'deepseek-chat', prompt_version: 'pv_20261209_2', server_version: 'v0.1.0', annotation_tasks: 310, tool_micros: 1800000, model_micros: 2900000, p50_cost_micros: 15000, p90_cost_micros: 31000, p99_cost_micros: 62000 },
        ],
      });
    }

    // ---- 计费
    if (method === 'POST' && path === '/admin/v1/credits/grant') {
      const user = this.findUser(String(b.user_id ?? ''));
      if (!user) return fail(404, 'E_NOT_FOUND', '资源不存在');
      const credits = Number(b.credits);
      if (!Number.isInteger(credits) || credits < 1 || credits > 10000) return validation({ credits: '范围 1–10000' });
      if (!String(b.reason ?? '').trim()) return validation({ reason: '必填' });
      this.deps.addBalance(credits);
      this.audit('credits_grant', 'user:' + user.user_id, { credits, reason: b.reason });
      return ok({ user_id: user.user_id, credits, balance_after: user.credit_balance + credits, ledger_id: this.nextId() });
    }
    if (method === 'GET' && path === '/admin/v1/reconcile') {
      const balance = this.deps.balance();
      return ok({
        date: query.date || iso(this.now()).slice(0, 10),
        ledger_sum: balance,
        users_balance_sum: balance,
        balanced: true,
        consume_records: 2,
        charged_annotation_tasks: 2,
        missing_charge: [],
      });
    }

    // ---- 用户
    if (method === 'GET' && path === '/admin/v1/users') {
      let rows = this.users();
      if (query.q) rows = rows.filter((u) => u.email.includes(query.q!) || u.user_id === query.q);
      if (query.authority) rows = rows.filter((u) => u.authority === query.authority);
      if (query.role) rows = rows.filter((u) => u.role === query.role);
      if (query.status) rows = rows.filter((u) => u.status === query.status);
      const page = paginateById(rows.map((u, i) => ({ ...u, id: 100 - i })), query, 50);
      return ok({ ...page, items: page.items.map(({ id: _id, ...rest }) => rest) });
    }
    if (method === 'PATCH' && (m = /^\/admin\/v1\/users\/([^/]+)$/.exec(path))) {
      const id = decodeURIComponent(m[1]);
      const user = this.findUser(id);
      if (!user) return fail(404, 'E_NOT_FOUND', '资源不存在');
      if (b.status !== undefined && !['active', 'suspended'].includes(String(b.status))) {
        return validation({ status: '必须为 active / suspended' });
      }
      if (b.authority !== undefined && !['basic', 'cobuilder'].includes(String(b.authority))) {
        return validation({ authority: '必须为 basic / cobuilder' });
      }
      if (b.role !== undefined && !['user', 'admin'].includes(String(b.role))) {
        return validation({ role: '必须为 user / admin' });
      }
      const patch: Record<string, unknown> = {};
      for (const key of ['status', 'authority', 'role'] as const) {
        if (b[key] !== undefined) patch[key] = b[key];
      }
      this.userOverrides.set(id, { ...(this.userOverrides.get(id) ?? {}), ...patch });
      this.audit('user_patch', 'user:' + id, patch);
      return ok(this.detailOf(id));
    }
    if (method === 'GET' && (m = /^\/admin\/v1\/users\/([^/]+)$/.exec(path))) {
      const id = decodeURIComponent(m[1]);
      if (!this.findUser(id)) return fail(404, 'E_NOT_FOUND', '资源不存在');
      return ok(this.detailOf(id));
    }

    // ---- 批次 / 任务
    if (method === 'GET' && path === '/admin/v1/batches') {
      const rows = this.deps.batches().map((x, i) => ({ ...x, id: 50 - i }));
      return ok(paginateById(rows, query, 50));
    }
    if (method === 'GET' && path === '/admin/v1/tasks') {
      let rows = this.deps.tasks().map((t, i) => ({ ...t, id: 100 - i, budget_exhausted: false }));
      if (query.batch_id) rows = rows.filter((t) => t.batch_id === query.batch_id);
      if (query.status) rows = rows.filter((t) => t.status === query.status);
      if (query.adoption_status) rows = rows.filter((t) => t.adoption_status === query.adoption_status);
      return ok(paginateById(rows, query, 50));
    }
    if (method === 'GET' && (m = /^\/admin\/v1\/tasks\/([^/]+)$/.exec(path))) {
      const detail = this.deps.task(decodeURIComponent(m[1]));
      if (!detail) return fail(404, 'E_NOT_FOUND', '资源不存在');
      return ok(this.taskDetail(detail));
    }

    // ---- 注册治理
    if (method === 'GET' && path === '/admin/v1/invite-codes') {
      const rows = this.invites.filter((x) => !query.status || x.status === query.status);
      return ok(paginateById(rows, query, 100));
    }
    if (method === 'POST' && path === '/admin/v1/invite-codes') {
      const count = Number(b.count);
      if (!Number.isInteger(count) || count < 1 || count > 100) return validation({ count: '范围 1–100' });
      const codes: string[] = [];
      for (let i = 0; i < count; i += 1) {
        const code = 'INV-' + Math.random().toString(36).slice(2, 8).toUpperCase();
        codes.push(code);
        this.invites.push({
          id: this.nextId(), code, status: 'active', max_uses: Number(b.max_uses) || 1,
          used_count: 0, expires_at: (b.expires_at as string | undefined) ?? null,
          note: String(b.note ?? ''), created_at: iso(this.now()),
        });
      }
      this.audit('invite_create', `count:${count}`, { count });
      return ok({ codes, count }, 201);
    }
    if (method === 'PATCH' && (m = /^\/admin\/v1\/invite-codes\/([\d]+)$/.exec(path))) {
      if (b.status !== 'disabled') return validation({ status: '仅接受 disabled' });
      const rec = this.invites.find((x) => x.id === Number(m![1]));
      if (!rec) return fail(404, 'E_NOT_FOUND', '资源不存在');
      rec.status = 'disabled';
      this.audit('invite_disable', 'invite:' + rec.id, {});
      return ok({ id: rec.id, status: 'disabled' });
    }
    if (method === 'GET' && path === '/admin/v1/signup-policy') {
      return ok({ public_signup_enabled: this.signupEnabled, require_invite_code: !this.signupEnabled, invite_code_optional: this.signupEnabled });
    }
    if (method === 'PATCH' && path === '/admin/v1/signup-policy') {
      if (!String(b.reason ?? '').trim()) return validation({ reason: '必填' });
      this.signupEnabled = Boolean(b.public_signup_enabled);
      this.audit('signup_policy_patch', `public_signup_enabled:${this.signupEnabled}`, { reason: b.reason });
      return ok({ public_signup_enabled: this.signupEnabled, require_invite_code: !this.signupEnabled, invite_code_optional: this.signupEnabled });
    }
    if (method === 'GET' && path === '/admin/v1/signup-risk-events') {
      const rows = [
        { id: 2, email_domain: 'mailinator.com', ip_hash: null, result: 'reject', reason: '一次性邮箱', created_at: iso(this.now() - 7200_000) },
        { id: 1, email_domain: 'example.org', ip_hash: '9f3c2a81', result: 'challenge', reason: '同域名注册过多', created_at: iso(this.now() - 86400_000) },
      ].filter((r) => !query.result || r.result === query.result);
      return ok({ items: rows, next_cursor: null, total: null });
    }

    // ---- 提示词
    if (method === 'GET' && path === '/admin/v1/prompt-versions') {
      const rows = this.prompts.filter((p) => !query.status || p.status === query.status);
      const page = paginateById(rows, query, 50);
      return ok({
        ...page,
        items: page.items.map(({ blocks: _blocks, ...rest }) => rest),
      });
    }
    if (method === 'POST' && path === '/admin/v1/prompt-versions') {
      if (!b.blocks || typeof b.blocks !== 'object') return validation({ blocks: '必填' });
      const today = iso(this.now()).slice(0, 10).replace(/-/g, '');
      const n = this.prompts.filter((p) => p.version.startsWith('pv_' + today)).length + 1;
      const rec: PromptRec = {
        id: this.nextId(), version: `pv_${today}_${n}`, status: 'draft', gray_ratio: 0,
        note: String(b.note ?? ''), blocks: b.blocks as Record<string, unknown>, created_at: iso(this.now()),
      };
      this.prompts.push(rec);
      this.audit('prompt_create', 'prompt:' + rec.id, { version: rec.version });
      const { blocks: _blocks, ...view } = rec;
      return ok(view, 201);
    }
    if (method === 'PATCH' && (m = /^\/admin\/v1\/prompt-versions\/([\d]+)$/.exec(path))) {
      const rec = this.prompts.find((p) => p.id === Number(m![1]));
      if (!rec) return fail(404, 'E_NOT_FOUND', '资源不存在');
      if (!['draft', 'gray'].includes(rec.status)) return fail(409, 'E_CONFLICT', '只能编辑 draft / gray 版本');
      if (b.blocks && typeof b.blocks === 'object') rec.blocks = b.blocks as Record<string, unknown>;
      if (b.note !== undefined) rec.note = String(b.note);
      if (b.gray_ratio !== undefined) rec.gray_ratio = Number(b.gray_ratio);
      this.audit('prompt_update', 'prompt:' + rec.id, {});
      return ok({ id: rec.id });
    }
    if (method === 'POST' && (m = /^\/admin\/v1\/prompt-versions\/([\d]+)\/activate$/.exec(path))) {
      const rec = this.prompts.find((p) => p.id === Number(m![1]));
      if (!rec) return fail(404, 'E_NOT_FOUND', '资源不存在');
      for (const p of this.prompts) if (p.status === 'active') p.status = 'archived';
      rec.status = 'active';
      this.audit('prompt_activate', 'prompt:' + rec.id, {});
      return ok({ id: rec.id, status: 'active' });
    }
    if (method === 'POST' && (m = /^\/admin\/v1\/prompt-versions\/([\d]+)\/rollback$/.exec(path))) {
      const target = this.prompts.filter((p) => p.status === 'archived').sort((a, b) => b.id - a.id)[0];
      if (!target) return fail(409, 'E_CONFLICT', '没有可回滚的版本');
      for (const p of this.prompts) if (p.status === 'active') p.status = 'archived';
      target.status = 'active';
      this.audit('prompt_rollback', 'prompt:' + target.id, {});
      return ok({ id: target.id, status: 'active' });
    }
    if (method === 'POST' && (m = /^\/admin\/v1\/prompt-versions\/([\d]+)\/preview$/.exec(path))) {
      const rec = this.prompts.find((p) => p.id === Number(m![1]));
      if (!rec) return fail(404, 'E_NOT_FOUND', '资源不存在');
      const digest = `sha256:${Math.abs(hash(String(b.task_text ?? '') + rec.version)).toString(16)}`;
      return ok({
        assembled_prompt_digest: digest,
        model_output_preview: '',
        parse_ok: false,
        parse_errors: ['预览未调用模型（当前构建未接入）'],
      });
    }

    // ---- 域名规则
    if (method === 'GET' && path === '/admin/v1/domain-rules') {
      const rows = this.rules.filter((r) => (!query.kind || r.kind === query.kind) && (!query.status || r.status === query.status));
      return ok(paginateById(rows, query, 100));
    }
    if (method === 'PATCH' && (m = /^\/admin\/v1\/domain-rules\/([\d]+)$/.exec(path))) {
      if (!['black', 'white', 'observe'].includes(String(b.kind))) return validation({ kind: '必须为 black / white / observe' });
      const rec = this.rules.find((r) => r.id === Number(m![1]));
      if (!rec) return fail(404, 'E_NOT_FOUND', '资源不存在');
      rec.kind = String(b.kind);
      rec.updated_at = iso(this.now());
      this.audit('domain_rule_patch', 'domain:' + rec.domain, { kind: rec.kind, reason: b.reason });
      return ok({ id: rec.id, kind: rec.kind });
    }

    // ---- 缓存 / 预算 / 审计
    if (method === 'GET' && path === '/admin/v1/fetch-cache') {
      return ok({ fetch: { entries: 1287 }, search: { entries: 642 } });
    }
    if (method === 'DELETE' && (m = /^\/admin\/v1\/fetch-cache\/([^/]+)$/.exec(path))) {
      const hash = decodeURIComponent(m[1]);
      this.audit('fetch_cache_delete', 'url_hash:' + hash, {});
      return ok({ url_hash: hash, deleted: true });
    }
    if (method === 'GET' && path === '/admin/v1/task-budget') return ok(this.budget);
    if (method === 'PATCH' && path === '/admin/v1/task-budget') {
      const checks: Array<[keyof typeof this.budget, number, number]> = [
        ['max_search_per_task', 1, 10], ['max_fetch_per_task', 1, 20],
        ['fetch_text_max_chars', 2000, 20000], ['max_tokens_per_task', 8192, 131072],
      ];
      for (const [key, min, max] of checks) {
        const value = Number(b[key]);
        if (!Number.isInteger(value) || value < min || value > max) return validation({ [key]: `范围 ${min}–${max}` });
      }
      this.budget = {
        rigor: String(b.rigor ?? 'full'),
        max_search_per_task: Number(b.max_search_per_task),
        max_fetch_per_task: Number(b.max_fetch_per_task),
        fetch_text_max_chars: Number(b.fetch_text_max_chars),
        max_tokens_per_task: Number(b.max_tokens_per_task),
      };
      this.audit('task_budget_patch', 'task_budget', this.budget);
      return ok(this.budget);
    }
    if (method === 'GET' && path === '/admin/v1/audit') {
      const rows = this.audits.filter(
        (a) => (!query.action || a.action === query.action) && (!query.actor_id || a.actor_id === query.actor_id),
      );
      return ok(paginateById(rows, query, 100));
    }
    return fail(404, 'E_NOT_FOUND', '资源不存在');
  }

  // ------------------------------------------------------------ 内部

  private quota() {
    return {
      provider: 'opencode-go',
      model: 'deepseek-v4.1-flash',
      worst_percent: 0.74,
      windows: {
        rolling: { kind: 'rolling', percent: 0.62, status: 'ok', resets_at: iso(this.now() + 3 * 3600_000) },
        weekly: { kind: 'weekly', percent: 0.74, status: 'ok', resets_at: iso(this.now() + 3 * 86400_000) },
        monthly: { kind: 'monthly', percent: 0.41, status: 'ok', resets_at: iso(this.now() + 20 * 86400_000) },
      },
      source: 'api',
      stale: false,
      concurrency_policy: 'normal',
      fallback: { active: this.fallback, manual_override: this.fallback },
    };
  }

  private users() {
    return this.cachedUsers.map((u) => {
      const merged = { ...u, ...(this.userOverrides.get(u.user_id) ?? {}) } as AdminUserSnapshot & { keys: number };
      if (u.user_id === this.deps.user().user_id) merged.credit_balance = this.deps.balance();
      return merged;
    });
  }

  private findUser(id: string) {
    return this.users().find((u) => u.user_id === id);
  }

  private detailOf(id: string) {
    const u = this.findUser(id);
    if (!u) return null;
    return {
      ...u,
      consume_30d: 12,
      recent_batches: this.deps.batches().slice(0, 3).map((b) => ({
        batch_id: b.batch_id, batch_name: b.batch_name, stage: b.stage,
        rigor: b.rigor, total_tasks: b.total_tasks, created_at: b.created_at,
      })),
      last_active_at: iso(this.now() - 3600_000),
    };
  }

  private taskDetail(detail: AdminTaskDetailInput) {
    return {
      task_id: detail.task_id,
      batch_id: detail.batch_id,
      fact_id: detail.fact_id,
      row_seq: detail.row_seq,
      task_text: detail.task_text,
      stage: detail.stage,
      status: detail.status,
      attempt: 0,
      version: detail.versions.length,
      adoption_status: detail.adoption_status,
      rewritten_claim: detail.rewritten_claim,
      explanation: detail.explanation,
      provider: detail.provider,
      model: detail.model,
      prompt_version: detail.prompt_version,
      rigor: detail.rigor,
      raw_response: '{"head":"……","sub_facts":[……]}（截断摘要）',
      resources: { search_calls: 2, fetch_calls: 1, tokens_total: 13194, budget_exhausted: false },
      stream_metrics: { ttft_ms: 640, ttaft_ms: 1240, tokens_per_sec: 46.2, duration_ms: 8400 },
      evidence_links: detail.evidence_links,
      model_calls: 2,
      tool_calls: 2,
      cost: { tool_cost_micros: 10000, model_cost_micros: 21800, total_micros: 31800 },
      versions: detail.versions,
    };
  }

  private audit(action: string, target: string, detail: unknown) {
    this.audits.unshift({
      id: this.nextId(), actor_type: 'admin', actor_id: this.deps.user().user_id,
      action, target, detail, ip_hash: null, created_at: iso(this.now()),
    });
  }

  private nextId() {
    this.seq += 1;
    return this.seq;
  }

  private defaultBlocks(constraints: string) {
    return {
      role: '核验员', workflow: '先检索证据再判断', budget: '最多 3 次检索 / 12 次抓取',
      'format.full': '输出 JSON', 'format.norm': '输出 JSON', 'format.lite': '输出 JSON',
      constraints, blacklist: [], language: '中文', authority: '权威性仅辅助判断',
    };
  }
}

function hash(s: string): number {
  let h = 0;
  for (let i = 0; i < s.length; i += 1) h = (h * 31 + s.charCodeAt(i)) | 0;
  return h;
}
