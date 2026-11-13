/**
 * Demo world for the front-ends (ADR-045, ALPHA-PLAN §H).
 *
 * Everything pinned by a contract is read from `web/shared/types/contracts.ts`
 * (generated from `server/testdata/contracts/`); values no contract pins are
 * marked `DEMO:` inline, so the boundary between "contract fact" and "demo
 * filler" stays visible.
 *
 * The demo follows `docs/design/`, not the current Go implementation. Where the
 * two disagree, the difference belongs in `discuss/discussion.md`; the demo must
 * never be read as proof the server already behaves this way.
 */
import { CONTRACTS } from '../types/contracts';

function contract<T = any>(id: keyof typeof CONTRACTS): T {
  const c = (CONTRACTS as Record<string, unknown>)[id as string];
  if (!c) throw new Error(`missing contract: ${String(id)}`);
  return c as T;
}
const expected = (id: keyof typeof CONTRACTS): any => (contract(id) as any).expected;
const body = (id: keyof typeof CONTRACTS): any => expected(id).body;

// ---- Values pinned by contracts -----------------------------------------

/** 05 §1.4 / B7: lite is only offered to cobuilder. */
export const RIGORS = {
  cobuilder: expected('ws.hello').body.payload.rigors as string[],
  basic: body('rest.auth.register.public').rigors as string[],
};

export const SIGNUP_POLICY = {
  public_signup_enabled: (contract('rest.auth.register.public') as any).fixtures.public_signup_enabled as boolean,
  require_invite_code: !(contract('rest.auth.register.public') as any).fixtures.public_signup_enabled,
};

const BALANCE = {
  warn: body('rest.credits.balance.warn'),
  critical: body('rest.credits.balance.critical'),
};

const ITEM = body('rest.items.get');
const EXPORT = body('rest.tasks.export_data');
const TASK_PAGE = body('rest.tasks.list');
const KEYS_LIST = body('rest.keys.list');
export const HELLO = expected('ws.hello').body;

/** 02 §1.1 / 02 §5: adoption enums, in display order. */
export const ADOPTION = [
  { value: 'adopt', label: '采纳' },
  { value: 'rewrite', label: '改写' },
  { value: 'undetermined', label: '无法确定' },
  { value: 'no_need', label: '无需查证' },
  { value: 'ambiguous', label: '语义不明' },
];

/** 05 §1.6 user-state mapping (internal status → the only thing the UI shows). */
export const USER_STATES = {
  processing: { key: 'processing', label: '处理中', internal: ['queued', 'verifying', 'retry_wait'] },
  // `editing` is 待处理 (Q8): it waits on a human, it is not running.
  pending: { key: 'pending', label: '待处理', internal: ['blocked', 'failed', 'editing'] },
  done: { key: 'done', label: '已完成', internal: ['ready', 'confirmed', 'submitted'] },
  archived: { key: 'archived', label: '已归档', internal: ['archived'] },
} as const;

export type UserStateKey = keyof typeof USER_STATES;

export function userState(internal: string): { key: UserStateKey; label: string; internal: string[] } | null {
  for (const k of Object.keys(USER_STATES) as UserStateKey[]) {
    if ((USER_STATES[k].internal as readonly string[]).includes(internal)) return USER_STATES[k] as any;
  }
  return null;
}

/** User-action errors are returned verbatim (B2), so the UI can show them. */
export const ERRORS = {
  quota: { code: 'E_QUOTA_EXCEEDED', status: 402, message: body('errors.folding.quota').message },
  retry_user: {
    code: 'E_RETRY_LIMIT', status: 409, scope: 'user', message: body('errors.folding.retry_limit').message,
  },
  retry_item: {
    code: 'E_RETRY_LIMIT', status: 409, scope: 'item', message: body('rest.items.retry.item_limit').message,
  },
  internal: { code: 'E_INTERNAL', status: 500, message: body('errors.folding.transient').message },
  not_found: { code: 'E_NOT_FOUND', status: 404, message: body('errors.detail.user_absent').message },
  unauthorized: { code: 'E_UNAUTHORIZED', status: 401, message: '未登录或登录已过期，请重新登录' },
  forbidden: { code: 'E_FORBIDDEN', status: 403, message: '需要管理员权限' },
  validation: { code: 'E_VALIDATION', status: 400, message: '参数错误' },
  invite: { code: 'E_INVITE_INVALID', status: 400, message: '邀请码无效、已过期或用尽' },
  conflict: { code: 'E_CONFLICT', status: 409, message: '该邮箱已注册' },
  key_invalid: { code: 'E_KEY_INVALID', status: 401, message: expected('ws.hello.bad_key').body.payload.message },
  // DEMO: E_PAYMENT_UNAVAILABLE is returned by the running server but is not in
  // the 06 §4 table (Q11).
  payment: { code: 'E_PAYMENT_UNAVAILABLE', status: 409, message: '充值功能尚未开放' },
} as const;

export type ErrorKey = keyof typeof ERRORS;

// ---- Demo content (not pinned by any contract) --------------------------

export const DEMO_NOW = '2026-10-24T09:30:00Z';

const DEMO_CLAIMS: Record<string, string> = {
  N0021: '公司于 1999 年成立于深圳，总部位于南山区',
  N0022: '总部位于深圳',
  N0023: '员工超过一千人',
  // DEMO: extra rows so every user state can be demoed.
  N0024: '公司于 2019 年在创业板上市',
  N0025: '公司为国家高新技术企业',
  N0026: '公司年营收超过 10 亿元',
};

const DEMO_ILLUSION = {
  head: '该陈述基本正确，但成立时间有误。',
  content: [
    {
      fact_point: '公司于 1999 年成立于深圳',
      verification_note: {
        head: '关于成立时间',
        content: [
          {
            content_id: ITEM.illusion.content[0].verification_note.content[0].content_id,
            link: 'https://example.gov.cn/about',
            raw_key_text: ITEM.illusion.content[0].verification_note.content[0].raw_key_text,
            authority: ITEM.illusion.content[0].verification_note.content[0].authority,
            feedback: ITEM.illusion.content[0].verification_note.content[0].feedback,
          },
          {
            content_id: 'ct_1_02',
            link: 'https://example.com/company-profile',
            raw_key_text: ['成立于 2001 年'],
            authority: false,
            feedback: 'unreviewed',
          },
        ],
        tail: '故成立时间需改写',
      },
    },
  ],
  tail: '综上，该公司成立时间应为 2001 年。',
};

const EXPLANATION =
  '该陈述基本正确，但成立时间有误。关于成立时间：根据 XX 市政府网站指出，该公司成立于 2001 年……故成立时间需改写。综上，该公司成立时间应为 2001 年。';

/** DEMO: an evidence row without raw_key_text exercises the `n/a` path (03 §4.3). */
const DEMO_ITEM_EMPTY_RAW = {
  item_id: 'it_u_DEMO0001_208272_N0023',
  task_id: TASK_PAGE.tasks[0].external_task_id,
  fact_id: 'N0023',
  status: 'ready',
  adoption_status: 'adopt',
  rewritten_claim: '',
  illusion: {
    head: '该陈述可在公开资料中查到。',
    content: [
      {
        fact_point: DEMO_CLAIMS.N0023,
        verification_note: {
          head: '关于员工规模',
          content: [
            { content_id: 'ct_1_01', link: 'https://example.org/report-2025', raw_key_text: [], authority: true, feedback: 'unreviewed' },
          ],
          tail: '',
        },
      },
    ],
    tail: '',
  },
  explanation: '该陈述可在公开资料中查到。关于员工规模：年报显示员工总数超过一千人。',
  evidence_links: [{ url: 'https://example.org/report-2025', raw_key_text: [], authority: true }],
  version: 2,
};

/** DEMO: ledger rows; `balance_after` ends at the warn-level balance (20). */
const DEMO_LEDGER = [
  { id: 918, type: 'consume', delta: -55, balance_after: 20, ref_type: 'task', ref_id: '208272', note: '批量核查（11 条）', created_at: '2026-10-24T09:12:00Z' },
  { id: 917, type: 'consume', delta: -5, balance_after: 75, ref_type: 'item', ref_id: 'it_u_DEMO0001_208272_N0022', note: '', created_at: '2026-10-24T09:11:00Z' },
  { id: 916, type: 'refund', delta: 5, balance_after: 80, ref_type: 'item', ref_id: 'it_u_DEMO0001_208272_N0018', note: '失败不计费', created_at: '2026-10-23T14:02:00Z' },
  { id: 915, type: 'grant', delta: 30, balance_after: 75, ref_type: 'admin', ref_id: 'u_ADMIN001', note: '内测赠送', created_at: '2026-10-23T11:40:00Z' },
  { id: 914, type: 'consume', delta: -5, balance_after: 45, ref_type: 'item', ref_id: 'it_u_DEMO0001_208272_N0018', note: '', created_at: '2026-10-23T11:39:00Z' },
  { id: 913, type: 'recharge', delta: 50, balance_after: 50, ref_type: 'order', ref_id: 'ord_demo_01', note: '', created_at: '2026-10-23T09:00:00Z' },
];

/** DEMO: admin aggregates, shaped after `GET /admin/v1/stats`. */
const DEMO_ADMIN_STATS = {
  counts: { users: 37, tasks: 14, items: 1240, failed: 23, ready: 96, budget_exhausted: 7 },
  providers: [
    { provider: 'opencode', calls: 1860, failures: 41 },
    { provider: 'deepseek', calls: 122, failures: 9 },
  ],
};

/** DEMO: tool invocations and their spend (migration 0004, 09 §8). */
const TOOL_RATE = { search: 0.005, fetch: 0.005 };

const DEMO_TOOL_CALLS = [
  { id: 501, item_id: 'it_u_DEMO0001_208272_N0021', fact_id: 'N0021', user_id: 'u_DEMO0001', kind: 'search', target: '公司 成立 时间 深圳', domain: '', from_cache: false, result_count: 8, chars_out: 1840, latency_ms: 920, created_at: '2026-10-24T09:11:20Z' },
  { id: 502, item_id: 'it_u_DEMO0001_208272_N0021', fact_id: 'N0021', user_id: 'u_DEMO0001', kind: 'search', target: '公司 成立 年份 官方', domain: '', from_cache: true, result_count: 8, chars_out: 1802, latency_ms: 12, created_at: '2026-10-24T09:11:24Z' },
  { id: 503, item_id: 'it_u_DEMO0001_208272_N0021', fact_id: 'N0021', user_id: 'u_DEMO0001', kind: 'fetch', target: 'https://example.gov.cn/about', domain: 'example.gov.cn', from_cache: false, result_count: 1, chars_out: 6120, latency_ms: 1640, created_at: '2026-10-24T09:11:31Z' },
  { id: 504, item_id: 'it_u_DEMO0001_208272_N0019', fact_id: 'N0019', user_id: 'u_DEMO0001', kind: 'search', target: '履约保函 有效期 届满 自动终止', domain: '', from_cache: false, result_count: 8, chars_out: 2104, latency_ms: 1180, created_at: '2026-10-24T09:14:02Z' },
  { id: 505, item_id: 'it_u_DEMO0001_208272_N0019', fact_id: 'N0019', user_id: 'u_DEMO0001', kind: 'fetch', target: 'https://wap.cmbc.com.cn/guarantee', domain: 'wap.cmbc.com.cn', from_cache: false, result_count: 1, chars_out: 7900, latency_ms: 2310, created_at: '2026-10-24T09:14:11Z' },
  { id: 506, item_id: 'it_u_DEMO0001_208272_N0019', fact_id: 'N0019', user_id: 'u_DEMO0001', kind: 'fetch', target: 'https://m.64365.com/faq/baohan', domain: 'm.64365.com', from_cache: false, result_count: 1, chars_out: 4302, latency_ms: 1520, created_at: '2026-10-24T09:14:18Z' },
  { id: 507, item_id: 'it_u_DEMO0001_208272_N0019', fact_id: 'N0019', user_id: 'u_DEMO0001', kind: 'fetch', target: 'https://gf.gzggzy.cn/notice/1', domain: 'gf.gzggzy.cn', from_cache: true, result_count: 1, chars_out: 5210, latency_ms: 9, created_at: '2026-10-24T09:14:22Z' },
  { id: 508, item_id: 'it_u_DEMO0001_208272_N0023', fact_id: 'N0023', user_id: 'u_DEMO0001', kind: 'search', target: '剑桥词典 CEFR 标注', domain: '', from_cache: false, result_count: 8, chars_out: 1980, latency_ms: 1010, created_at: '2026-10-24T09:16:40Z' },
  { id: 509, item_id: 'it_u_DEMO0001_208272_N0023', fact_id: 'N0023', user_id: 'u_DEMO0001', kind: 'fetch', target: 'https://dictionary.cambridge.org/help', domain: 'dictionary.cambridge.org', from_cache: false, result_count: 1, chars_out: 8000, latency_ms: 2870, error_code: '', created_at: '2026-10-24T09:16:52Z' },
  { id: 510, item_id: 'it_u_DEMO0001_208272_N0024', fact_id: 'N0024', user_id: 'u_DEMO0002', kind: 'fetch', target: 'https://broken.example/502', domain: 'broken.example', from_cache: false, result_count: 0, chars_out: 0, latency_ms: 15000, error_code: 'E_TOOL_UPSTREAM', created_at: '2026-10-24T09:18:03Z' },
];

/** DEMO: per-day cache shift, so the console can show whether a change moved the hit rate. */
const DEMO_TOOL_PER_DAY = [
  { day: '2026-10-21', searches: 31, fetches: 12, cache_hits: 3, cache_hit_rate: '7.0%' },
  { day: '2026-10-22', searches: 38, fetches: 17, cache_hits: 8, cache_hit_rate: '14.5%' },
  { day: '2026-10-23', searches: 40, fetches: 16, cache_hits: 14, cache_hit_rate: '25.0%' },
  { day: '2026-10-24', searches: 42, fetches: 18, cache_hits: 21, cache_hit_rate: '35.0%' },
];

/** DEMO: audit rows (`audit_logs` has no read endpoint for users). */
const DEMO_AUDIT = [
  { id: 3041, actor_type: 'user', actor_id: 'u_demo01', action: 'item_edit', target: 'it_u_DEMO0001_208272_N0021', detail_json: '{"explanation":"..."}', created_at: '2026-10-24T09:20:00Z' },
  { id: 3040, actor_type: 'user', actor_id: 'u_demo01', action: 'invite_upgrade', target: 'u_demo01', detail_json: '{}', created_at: '2026-10-24T08:55:00Z' },
  { id: 3039, actor_type: 'admin', actor_id: 'u_admin', action: 'credit_grant', target: 'u_demo02', detail_json: '{"delta":30,"reason":"内测赠送"}', created_at: '2026-10-23T14:02:00Z' },
  { id: 3038, actor_type: 'user', actor_id: 'u_demo02', action: 'register', target: 'u_demo02', detail_json: '{"registered_via":"public"}', created_at: '2026-10-23T13:10:00Z' },
];

/** DEMO: quota snapshot rows (04 §9.2, B9). Percentages only. */
const DEMO_QUOTA = [
  { provider: 'opencode', model: 'claude-sonnet-4-5', window_kind: 'rolling', percent: 42, resets_at: '2026-10-24T13:00:00Z', source: 'api', stale: false },
  { provider: 'opencode', model: 'claude-sonnet-4-5', window_kind: 'weekly', percent: 61, resets_at: '2026-10-27T00:00:00Z', source: 'api', stale: false },
  { provider: 'opencode', model: 'claude-sonnet-4-5', window_kind: 'monthly', percent: 78, resets_at: '2026-11-01T00:00:00Z', source: 'api', stale: true },
];

/** DEMO: prompt block list (D-11). Names follow 07 §1.1. */
const DEMO_PROMPT_BLOCKS = [
  { key: 'head', title: '角色与总则', chars: 2140, version: 'pv_20261022_3' },
  { key: 'adoption', title: '采纳判定规则', chars: 3860, version: 'pv_20261022_3' },
  { key: 'evidence', title: '证据与权威性', chars: 2980, version: 'pv_20261022_3' },
  { key: 'raw_key_text', title: '原文锚点规则', chars: 1420, version: 'pv_20261022_3' },
  { key: 'output', title: '输出模板', chars: 2210, version: 'pv_20261022_3' },
  { key: 'tail', title: '收尾约束', chars: 980, version: 'pv_20261022_3' },
  { key: 'examples', title: '示例', chars: 4120, version: 'pv_20261022_3' },
  { key: 'lite', title: 'lite 档差异', chars: 760, version: 'pv_20261022_3' },
];

// ---- World --------------------------------------------------------------

const clone = <T>(v: T): T => (v === undefined ? v : (JSON.parse(JSON.stringify(v)) as T));

function buildItem(factID: string, status: string, extra: Record<string, unknown> = {}) {
  const state = userState(status);
  return {
    item_id: `it_u_DEMO0001_208272_${factID}`,
    task_id: TASK_PAGE.tasks[0].external_task_id,
    fact_id: factID,
    status,
    adoption_status: '',
    rewritten_claim: '',
    illusion: null,
    explanation: '',
    evidence_links: [] as unknown[],
    version: 1,
    // DEMO: not part of the user DTO (02 §1.3). The demo UI shows it from the
    // task side so the reader knows what is being verified; Q7 tracks whether
    // the server should expose it.
    claim_text: DEMO_CLAIMS[factID] || '',
    row_seq: 0,
    state: state ? state.key : 'pending',
    ...extra,
  };
}

function buildItems() {
  const rows = EXPORT.rows as any[];
  const main = buildItem('N0021', 'ready', {
    adoption_status: ITEM.adoption_status,
    rewritten_claim: ITEM.rewritten_claim,
    illusion: DEMO_ILLUSION,
    explanation: EXPLANATION,
    evidence_links: [
      { url: 'https://example.gov.cn/about', raw_key_text: ITEM.evidence_links[0].raw_key_text, authority: true },
      { url: 'https://example.com/company-profile', raw_key_text: ['成立于 2001 年'], authority: false },
    ],
    version: ITEM.version,
    row_seq: 1,
  });
  return [
    main,
    buildItem('N0022', 'submitted', {
      row_seq: rows[1].row_seq, adoption_status: rows[1].adoption_status, version: 4, explanation: '该陈述与公开资料一致。',
    }),
    { ...buildItem('N0023', 'ready'), ...DEMO_ITEM_EMPTY_RAW, claim_text: DEMO_CLAIMS.N0023, row_seq: rows[2].row_seq, state: 'done' },
    buildItem('N0024', 'verifying', { row_seq: 4, version: 1 }),
    buildItem('N0025', 'failed', { row_seq: 5, version: 2, last_error_code: 'E_INTERNAL' }),
    buildItem('N0026', 'archived', { row_seq: 6, version: 1, adoption_status: 'adopt' }),
  ];
}

function buildTasks() {
  // `tasks.list` is a limit=2 page; the third id comes from its fixtures.
  const fixtureTasks = (contract('rest.tasks.list') as any).fixtures.tasks as any[];
  return [
    {
      task_id: 't_DEMO208272', external_task_id: TASK_PAGE.tasks[0].external_task_id,
      source: 'xlsx', status: 'running', rigor: 'full', total_items: 6, progress: 2 / 6,
      counts: { total: 6, queued: 0, verifying: 1, ready: 2, blocked: 0, failed: 1, submitted: 1, archived: 1 },
      created_at: '2026-10-23T09:02:00Z', updated_at: DEMO_NOW,
    },
    {
      task_id: 't_DEMO208271', external_task_id: TASK_PAGE.tasks[1].external_task_id,
      source: 'page', status: 'running', rigor: 'full', total_items: 24, progress: 17 / 24,
      counts: { total: 24, queued: 1, verifying: 0, ready: 2, blocked: 0, failed: 1, submitted: 17, archived: 0 },
      created_at: '2026-10-22T10:30:00Z', updated_at: '2026-10-24T08:40:00Z',
    },
    {
      task_id: 't_DEMO208270', external_task_id: fixtureTasks[0].external_task_id,
      source: 'page', status: 'cancelled', rigor: 'norm', total_items: 3, progress: 1,
      counts: { total: 3, queued: 0, verifying: 0, ready: 0, blocked: 0, failed: 0, submitted: 3, archived: 0 },
      created_at: '2026-10-21T16:10:00Z', updated_at: '2026-10-21T18:02:00Z',
    },
  ];
}

function buildKeys() {
  // The contract pins the shape but uses placeholders for the values.
  const demoPrefixes = ['ak_live_9f3c…', 'ak_live_2b71…'];
  const demoNotes = ['工作机', '笔记本'];
  return (KEYS_LIST.keys as any[]).map((k, i) => ({
    id: `k_DEMO000${i + 1}`,
    key_prefix: demoPrefixes[i] || k.key_prefix,
    note: k.note || demoNotes[i] || '',
    status: k.status,
    created_at: i === 0 ? '2026-10-20T11:02:00Z' : '2026-10-22T15:31:00Z',
    last_used_at: i === 0 ? '2026-10-24T08:59:00Z' : null,
  }));
}

export interface DemoWorld {
  now: string;
  signupPolicy: typeof SIGNUP_POLICY;
  user: Record<string, any>;
  admin: Record<string, any>;
  keys: ReturnType<typeof buildKeys>;
  ledger: typeof DEMO_LEDGER;
  tasks: ReturnType<typeof buildTasks>;
  items: ReturnType<typeof buildItems>;
  itemDetail: Record<string, any>;
  exportRows: any[];
  exportMeta: Record<string, any>;
  adminStats: typeof DEMO_ADMIN_STATS;
  adminUsers: Record<string, any>[];
  audit: typeof DEMO_AUDIT;
  quota: typeof DEMO_QUOTA;
  toolCalls: typeof DEMO_TOOL_CALLS;
  toolRate: typeof TOOL_RATE;
  toolPerDay: typeof DEMO_TOOL_PER_DAY;
  promptBlocks: typeof DEMO_PROMPT_BLOCKS;
  promptVersions: Record<string, any>[];
  storedEventId: number;
}

export function buildWorld(): DemoWorld {
  const items = buildItems();
  const detail: Record<string, any> = {};
  for (const it of items) detail[it.item_id] = it;
  detail[DEMO_ITEM_EMPTY_RAW.item_id] = { ...items[2] };

  return {
    now: DEMO_NOW,
    signupPolicy: clone(SIGNUP_POLICY),
    user: {
      user_id: 'u_DEMO0001', email: 'invitee@example.com', password: 'Passw0rd!2026',
      authority: 'cobuilder', registered_via: 'invite', rigors: clone(RIGORS.cobuilder),
      balance: BALANCE.warn.balance, thresholds: clone(BALANCE.warn.thresholds),
      preferences: { low_warn_override: null, low_warn_enabled: true, default_rigor: 'full' },
    },
    admin: {
      user_id: 'u_ADMIN001', email: 'admin@example.com', password: 'Passw0rd!2026',
      authority: 'cobuilder', role: 'admin', rigors: clone(RIGORS.cobuilder),
    },
    keys: buildKeys(),
    ledger: clone(DEMO_LEDGER),
    tasks: buildTasks(),
    items,
    itemDetail: detail,
    exportRows: clone(EXPORT.rows),
    exportMeta: { task_id: EXPORT.task_id, total: EXPORT.total, seq_ok: EXPORT.seq_ok },
    adminStats: clone(DEMO_ADMIN_STATS),
    adminUsers: [
      { user_id: 'u_DEMO0001', email: 'invitee@example.com', authority: 'cobuilder', role: 'user', status: 'active', credit_balance: BALANCE.warn.balance, registered_via: 'invite', created_at: '2026-10-20T11:00:00Z' },
      { user_id: 'u_DEMO0002', email: 'public@example.com', authority: 'basic', role: 'user', status: 'active', credit_balance: 4, registered_via: 'public', created_at: '2026-10-23T13:10:00Z' },
      { user_id: 'u_ADMIN001', email: 'admin@example.com', authority: 'cobuilder', role: 'admin', status: 'active', credit_balance: 0, registered_via: 'invite', created_at: '2026-10-01T00:00:00Z' },
    ],
    audit: clone(DEMO_AUDIT),
    quota: clone(DEMO_QUOTA),
    toolCalls: clone(DEMO_TOOL_CALLS),
    toolRate: clone(TOOL_RATE),
    toolPerDay: clone(DEMO_TOOL_PER_DAY),
    promptBlocks: clone(DEMO_PROMPT_BLOCKS),
    promptVersions: [
      { version: 'pv_20261022_3', status: 'active', created_at: '2026-10-22T09:00:00Z', created_by: 'admin' },
      { version: 'pv_20261020_2', status: 'archived', created_at: '2026-10-20T09:00:00Z', created_by: 'admin' },
      { version: 'pv_20261018_1', status: 'archived', created_at: '2026-10-18T09:00:00Z', created_by: 'admin' },
    ],
    storedEventId: 1200,
  };
}
