/**
 * Demo scenario for the static front-ends.
 *
 * Everything here is derived from `server/testdata/contracts/**` wherever the
 * contracts pin a value (enum lists, thresholds, error messages, row data,
 * response shapes). Values the contracts do not pin — extra demo items, ledger
 * rows, admin aggregates — are marked `DEMO:` inline so the boundary between
 * "contract fact" and "demo filler" stays visible.
 *
 * The mock follows `manual/design/` (the design source of truth), not the
 * current Go implementation. Where the two disagree, the difference is listed
 * in `discuss/discussion.md` and in `docs/ALPHA-PLAN.md`; the demo must not be read as
 * proof that the server already behaves this way.
 */
(function (global, factory) {
  if (typeof module === 'object' && module.exports) {
    module.exports = factory(require('./contracts.js'));
  } else {
    global.MSFV = global.MSFV || {};
    global.MSFV.scenario = factory(global.MSFV_CONTRACTS);
  }
})(typeof self !== 'undefined' ? self : this, function (CONTRACTS) {
  'use strict';

  if (!CONTRACTS) throw new Error('contracts.js must be loaded first');

  function contract(id) {
    var c = CONTRACTS[id];
    if (!c) throw new Error('missing contract: ' + id);
    return c;
  }
  function expected(id) {
    return contract(id).expected;
  }
  function body(id) {
    return expected(id).body;
  }

  // ---- Values pinned by contracts -----------------------------------------

  // 05 §1.4 / B7: lite is only offered to cobuilder.
  var RIGORS = {
    cobuilder: expected('ws.hello').body.payload.rigors,
    basic: body('rest.auth.register.public').rigors,
  };

  var SIGNUP_POLICY = {
    public_signup_enabled: contract('rest.auth.register.public').fixtures.public_signup_enabled,
    require_invite_code: !contract('rest.auth.register.public').fixtures.public_signup_enabled,
  };

  var BALANCE = {
    warn: body('rest.credits.balance.warn'),
    critical: body('rest.credits.balance.critical'),
  };

  var ITEM = body('rest.items.get');
  var EXPORT = body('rest.tasks.export_data');
  var TASK_PAGE = body('rest.tasks.list');
  var KEYS_LIST = body('rest.keys.list');
  var HELLO = expected('ws.hello').body;
  var CLAIM_NEW = expected('ws.claim.submit.new').body;

  // 02 §1.1 / 02 §5: adoption enums, in display order.
  var ADOPTION = [
    { value: 'adopt', label: '采纳' },
    { value: 'rewrite', label: '改写' },
    { value: 'undetermined', label: '无法确定' },
    { value: 'no_need', label: '无需查证' },
    { value: 'ambiguous', label: '语义不明' },
  ];

  // 05 §1.6 user-state mapping (internal status → the only thing the UI shows).
  var USER_STATES = {
    processing: { key: 'processing', label: '处理中', internal: ['queued', 'verifying', 'retry_wait'] },
    // `editing` is 待处理 (Q8): it waits on a human, it is not running.
    pending: { key: 'pending', label: '待处理', internal: ['blocked', 'failed', 'editing'] },
    done: { key: 'done', label: '已完成', internal: ['ready', 'confirmed', 'submitted'] },
    archived: { key: 'archived', label: '已归档', internal: ['archived'] },
  };

  // Error catalogue: user-action errors are returned verbatim (B2), so the UI
  // can show the contract's own message.
  var ERRORS = {
    quota: { code: 'E_QUOTA_EXCEEDED', status: 402, message: body('errors.folding.quota').message },
    retry_user: {
      code: 'E_RETRY_LIMIT', status: 409, scope: 'user',
      message: body('errors.folding.retry_limit').message,
    },
    retry_item: {
      code: 'E_RETRY_LIMIT', status: 409, scope: 'item',
      message: body('rest.items.retry.item_limit').message,
    },
    internal: { code: 'E_INTERNAL', status: 500, message: body('errors.folding.transient').message },
    not_found: { code: 'E_NOT_FOUND', status: 404, message: body('errors.detail.user_absent').message },
    unauthorized: { code: 'E_UNAUTHORIZED', status: 401, message: '未登录或登录已过期，请重新登录' },
    forbidden: { code: 'E_FORBIDDEN', status: 403, message: '需要管理员权限' },
    validation: { code: 'E_VALIDATION', status: 400, message: '参数错误' },
    invite: { code: 'E_INVITE_INVALID', status: 400, message: '邀请码无效、已过期或用尽' },
    conflict: { code: 'E_CONFLICT', status: 409, message: '该邮箱已注册' },
    key_invalid: { code: 'E_KEY_INVALID', status: 401, message: body('ws.hello.bad_key').payload.message },
    // DEMO: E_PAYMENT_UNAVAILABLE is returned by the running server but is not
    // in the 06 §4 error table (open question Q11).
    payment: { code: 'E_PAYMENT_UNAVAILABLE', status: 409, message: '充值功能尚未开放' },
  };

  // ---- Demo content (not pinned by any contract) --------------------------

  var DEMO_NOW = '2026-10-24T09:30:00Z';

  var DEMO_CLAIMS = {
    N0021: '公司于 1999 年成立于深圳，总部位于南山区',
    N0022: '总部位于深圳',
    N0023: '员工超过一千人',
    // DEMO: extra rows so every user state can be demoed.
    N0024: '公司于 2019 年在创业板上市',
    N0025: '公司为国家高新技术企业',
    N0026: '公司年营收超过 10 亿元',
  };

  var DEMO_ILLUSION = {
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

  var EXPLANATION =
    '该陈述基本正确，但成立时间有误。关于成立时间：根据 XX 市政府网站指出，该公司成立于 2001 年……故成立时间需改写。综上，该公司成立时间应为 2001 年。';

  // DEMO: an evidence row without raw_key_text exercises the `n/a` path (03 §4.3).
  var DEMO_ITEM_EMPTY_RAW = {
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
              {
                content_id: 'ct_1_01',
                link: 'https://example.org/report-2025',
                raw_key_text: [],
                authority: true,
                feedback: 'unreviewed',
              },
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

  // DEMO: ledger rows. 05 §1.5 names the types (充值/消费/赠送/退款) but the
  // storage enum is not written down anywhere (open question Q10).
  // `balance_after` is internally consistent and ends at the warn-level balance
  // the contract's `credits.balance.warn` fixture pins (20).
  var DEMO_LEDGER = [
    { id: 918, type: 'consume', delta: -55, balance_after: 20, ref_type: 'task', ref_id: '208272', note: '批量核查（11 条）', created_at: '2026-10-24T09:12:00Z' },
    { id: 917, type: 'consume', delta: -5, balance_after: 75, ref_type: 'item', ref_id: 'it_u_DEMO0001_208272_N0022', note: '', created_at: '2026-10-24T09:11:00Z' },
    { id: 916, type: 'refund', delta: 5, balance_after: 80, ref_type: 'item', ref_id: 'it_u_DEMO0001_208272_N0018', note: '失败不计费', created_at: '2026-10-23T14:02:00Z' },
    { id: 915, type: 'grant', delta: 30, balance_after: 75, ref_type: 'admin', ref_id: 'u_ADMIN001', note: '内测赠送', created_at: '2026-10-23T11:40:00Z' },
    { id: 914, type: 'consume', delta: -5, balance_after: 45, ref_type: 'item', ref_id: 'it_u_DEMO0001_208272_N0018', note: '', created_at: '2026-10-23T11:39:00Z' },
    { id: 913, type: 'recharge', delta: 50, balance_after: 50, ref_type: 'order', ref_id: 'ord_demo_01', note: '', created_at: '2026-10-23T09:00:00Z' },
  ];

  // DEMO: admin aggregates. Shaped after `handleAdminStats` so the page renders
  // exactly what the live endpoint returns today.
  var DEMO_ADMIN_STATS = {
    counts: { users: 37, tasks: 14, items: 1240, failed: 23, ready: 96, budget_exhausted: 7 },
    providers: [
      { provider: 'opencode', calls: 1860, failures: 41 },
      { provider: 'deepseek', calls: 122, failures: 9 },
    ],
  };

  // DEMO: tool invocations and their spend (migration 0004, 09 §8).
  //
  // The shape mirrors `tool_call_logs`; the numbers mirror the 20-row lite run
  // in manual/replay-report.md §9 so the console shows the same story the
  // report tells: 2.1 search + 0.9 fetch per item, half the money on tools.
  var TOOL_RATE = { search: 0.005, fetch: 0.005 };

  var DEMO_TOOL_CALLS = [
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

  // DEMO: per-day cache shift, so the console can show whether a change moved
  // the hit rate instead of only showing today's number.
  var DEMO_TOOL_PER_DAY = [
    { day: '2026-10-21', searches: 31, fetches: 12, cache_hits: 3, cache_hit_rate: '7.0%' },
    { day: '2026-10-22', searches: 38, fetches: 17, cache_hits: 8, cache_hit_rate: '14.5%' },
    { day: '2026-10-23', searches: 40, fetches: 16, cache_hits: 14, cache_hit_rate: '25.0%' },
    { day: '2026-10-24', searches: 42, fetches: 18, cache_hits: 21, cache_hit_rate: '35.0%' },
  ];

  // DEMO: audit rows. Table `audit_logs` exists and `item_edit` is written by
  // PATCH /items/{id}; there is no read endpoint yet (gap D-7).
  var DEMO_AUDIT = [
    { id: 3041, actor_type: 'user', actor_id: 'u_demo01', action: 'item_edit', target: 'it_u_DEMO0001_208272_N0021', detail_json: '{"explanation":"..."}', created_at: '2026-10-24T09:20:00Z' },
    { id: 3040, actor_type: 'user', actor_id: 'u_demo01', action: 'invite_upgrade', target: 'u_demo01', detail_json: '{}', created_at: '2026-10-24T08:55:00Z' },
    { id: 3039, actor_type: 'admin', actor_id: 'u_admin', action: 'credit_grant', target: 'u_demo02', detail_json: '{"delta":30,"reason":"内测赠送"}', created_at: '2026-10-23T14:02:00Z' },
    { id: 3038, actor_type: 'user', actor_id: 'u_demo02', action: 'register', target: 'u_demo02', detail_json: '{"registered_via":"public"}', created_at: '2026-10-23T13:10:00Z' },
  ];

  // DEMO: quota snapshot rows (04 §9.2, B9). Percentages only — the upstream
  // endpoint returns percent, never money.
  var DEMO_QUOTA = [
    { provider: 'opencode', model: 'claude-sonnet-4-5', window_kind: 'rolling', percent: 42, resets_at: '2026-10-24T13:00:00Z', source: 'api', stale: false },
    { provider: 'opencode', model: 'claude-sonnet-4-5', window_kind: 'weekly', percent: 61, resets_at: '2026-10-27T00:00:00Z', source: 'api', stale: false },
    { provider: 'opencode', model: 'claude-sonnet-4-5', window_kind: 'monthly', percent: 78, resets_at: '2026-11-01T00:00:00Z', source: 'api', stale: true },
  ];

  // DEMO: prompt block list (D-11). Names follow 07 §1.1.
  var DEMO_PROMPT_BLOCKS = [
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

  function clone(v) {
    return v === undefined ? undefined : JSON.parse(JSON.stringify(v));
  }

  function userState(internal) {
    for (var k in USER_STATES) {
      if (USER_STATES[k].internal.indexOf(internal) >= 0) return USER_STATES[k];
    }
    return null;
  }

  function buildItem(factID, status, extra) {
    var base = {
      item_id: 'it_u_DEMO0001_208272_' + factID,
      task_id: TASK_PAGE.tasks[0].external_task_id,
      fact_id: factID,
      status: status,
      adoption_status: '',
      rewritten_claim: '',
      illusion: null,
      explanation: '',
      evidence_links: [],
      version: 1,
      // DEMO: not part of the user DTO (02 §1.3). The demo UI shows it from the
      // task side so the reader knows what is being verified; Q7 tracks whether
      // the server should expose it.
      claim_text: DEMO_CLAIMS[factID] || '',
      row_seq: 0,
      state: userState(status) ? userState(status).key : 'pending',
    };
    return Object.assign(base, extra || {});
  }

  function buildMainItem() {
    var it = buildItem('N0021', 'ready', {
      adoption_status: ITEM.adoption_status,
      rewritten_claim: ITEM.rewritten_claim,
      illusion: DEMO_ILLUSION,
      explanation: EXPLANATION,
      evidence_links: [
        { url: 'https://example.gov.cn/about', raw_key_text: ITEM.evidence_links[0].raw_key_text, authority: true },
        { url: 'https://example.com/company-profile', raw_key_text: ['成立于 2001 年'], authority: false },
      ],
      version: ITEM.version,
    });
    it.row_seq = 1;
    return it;
  }

  function buildItems() {
    var rows = EXPORT.rows;
    return [
      buildMainItem(),
      buildItem('N0022', 'submitted', {
        row_seq: rows[1].row_seq,
        adoption_status: rows[1].adoption_status,
        version: 4,
        explanation: '该陈述与公开资料一致。',
      }),
      Object.assign(buildItem('N0023', 'ready'), DEMO_ITEM_EMPTY_RAW, {
        claim_text: DEMO_CLAIMS.N0023,
        row_seq: rows[2].row_seq,
        state: 'done',
      }),
      buildItem('N0024', 'verifying', { row_seq: 4, version: 1 }),
      buildItem('N0025', 'failed', { row_seq: 5, version: 2, last_error_code: 'E_INTERNAL' }),
      buildItem('N0026', 'archived', { row_seq: 6, version: 1, adoption_status: 'adopt' }),
    ];
  }

  function buildTasks() {
    // `tasks.list` is a limit=2 page, so the third task id comes from its
    // fixtures (the fixture is the same source that seeded the contract run).
    var fixtureTasks = contract('rest.tasks.list').fixtures.tasks;
    return [
      {
        task_id: 't_DEMO208272',
        external_task_id: TASK_PAGE.tasks[0].external_task_id,
        source: 'xlsx',
        status: 'running',
        rigor: 'full',
        total_items: 6,
        progress: 2 / 6,
        counts: { total: 6, queued: 0, verifying: 1, ready: 2, blocked: 0, failed: 1, submitted: 1, archived: 1 },
        created_at: '2026-10-23T09:02:00Z',
        updated_at: DEMO_NOW,
      },
      {
        task_id: 't_DEMO208271',
        external_task_id: TASK_PAGE.tasks[1].external_task_id,
        source: 'page',
        status: 'running',
        rigor: 'full',
        total_items: 24,
        progress: 17 / 24,
        counts: { total: 24, queued: 1, verifying: 0, ready: 2, blocked: 0, failed: 1, submitted: 17, archived: 0 },
        created_at: '2026-10-22T10:30:00Z',
        updated_at: '2026-10-24T08:40:00Z',
      },
      {
        task_id: 't_DEMO208270',
        external_task_id: fixtureTasks[0].external_task_id,
        source: 'page',
        status: 'cancelled',
        rigor: 'norm',
        total_items: 3,
        progress: 1,
        counts: { total: 3, queued: 0, verifying: 0, ready: 0, blocked: 0, failed: 0, submitted: 3, archived: 0 },
        created_at: '2026-10-21T16:10:00Z',
        updated_at: '2026-10-21T18:02:00Z',
      },
    ];
  }

  function buildKeys() {
    // The contract pins the shape but uses `<placeholder>` tokens for the
    // values (it asserts "no element has a `key` field", not the exact mask).
    // Substitute demo values; the shape stays exactly what the contract says.
    var demoPrefixes = ['ak_live_9f3c…', 'ak_live_2b71…'];
    var demoNotes = ['工作机', '笔记本'];
    return KEYS_LIST.keys.map(function (k, i) {
      return {
        id: i === 0 ? 'k_DEMO0001' : 'k_DEMO000' + (i + 1),
        key_prefix: demoPrefixes[i] || k.key_prefix,
        note: k.note || demoNotes[i] || '',
        status: k.status,
        created_at: i === 0 ? '2026-10-20T11:02:00Z' : '2026-10-22T15:31:00Z',
        last_used_at: i === 0 ? '2026-10-24T08:59:00Z' : null,
      };
    });
  }

  function buildWorld() {
    var items = buildItems();
    var detail = {};
    for (var i = 0; i < items.length; i++) detail[items[i].item_id] = items[i];
    detail[DEMO_ITEM_EMPTY_RAW.item_id] = Object.assign({}, items[2]);

    return {
      now: DEMO_NOW,
      signupPolicy: clone(SIGNUP_POLICY),
      user: {
        user_id: 'u_DEMO0001',
        email: 'invitee@example.com',
        password: 'Passw0rd!2026',
        authority: 'cobuilder',
        registered_via: 'invite',
        rigors: clone(RIGORS.cobuilder),
        balance: BALANCE.warn.balance,
        thresholds: clone(BALANCE.warn.thresholds),
        preferences: { low_warn_override: null, low_warn_enabled: true, default_rigor: 'full' },
      },
      admin: {
        user_id: 'u_ADMIN001',
        email: 'admin@example.com',
        password: 'Passw0rd!2026',
        authority: 'cobuilder',
        role: 'admin',
        rigors: clone(RIGORS.cobuilder),
      },
      keys: buildKeys(),
      ledger: clone(DEMO_LEDGER),
      tasks: buildTasks(),
      items: items,
      itemDetail: detail,
      exportRows: clone(EXPORT.rows),
      exportMeta: { task_id: EXPORT.task_id, total: EXPORT.total, seq_ok: EXPORT.seq_ok },
      adminStats: clone(DEMO_ADMIN_STATS),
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
      // DEMO: admin user list (gap D-5).
      adminUsers: [
        { user_id: 'u_DEMO0001', email: 'invitee@example.com', authority: 'cobuilder', role: 'user', status: 'active', credit_balance: BALANCE.warn.balance, registered_via: 'invite', created_at: '2026-10-20T11:00:00Z' },
        { user_id: 'u_DEMO0002', email: 'public@example.com', authority: 'basic', role: 'user', status: 'active', credit_balance: 4, registered_via: 'public', created_at: '2026-10-23T13:10:00Z' },
        { user_id: 'u_ADMIN001', email: 'admin@example.com', authority: 'cobuilder', role: 'admin', status: 'active', credit_balance: 0, registered_via: 'invite', created_at: '2026-10-01T00:00:00Z' },
      ],
    };
  }

  return {
    CONTRACTS: CONTRACTS,
    contract: contract,
    RIGORS: RIGORS,
    SIGNUP_POLICY: SIGNUP_POLICY,
    BALANCE: BALANCE,
    ITEM: ITEM,
    EXPORT: EXPORT,
    TASK_PAGE: TASK_PAGE,
    KEYS_LIST: KEYS_LIST,
    HELLO: HELLO,
    CLAIM_NEW: CLAIM_NEW,
    ADOPTION: ADOPTION,
    USER_STATES: USER_STATES,
    ERRORS: ERRORS,
    DEMO_NOW: DEMO_NOW,
    ERRORS_FOR_UI: ['quota', 'retry_user', 'retry_item', 'internal', 'not_found', 'validation', 'conflict', 'invite', 'key_invalid', 'payment'],
    buildWorld: buildWorld,
    userState: userState,
  };
});
