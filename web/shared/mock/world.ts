// 演示模式的内存世界：契约形状的应答 + 可推进的状态（04 §9、08 §5.1）。
// 只服务演示与页面测试，不追求与后端逐字节一致；形状以 contracts 为准（由 web/test/mock.test.ts 守护）。
import type { DemoRequest, DemoResponse } from '../api/client';
import { adoptionLabel, stateForStatus } from '../domain/labels';
import { DemoAdmin, type AdminDeps, type AdminTaskDetailInput } from './admin';
import { fail, iso, ok, paginate, validation } from './respond';

interface Evidence {
  content_id: string;
  link: string;
  /** argument 只在管理端可见（B5 只约束用户可见标注任务）。 */
  argument?: string;
  raw_key_text: string[];
  authority: boolean;
  feedback: string;
}

interface Snapshot {
  status: string;
  adoption_status: string | null;
  rewritten_claim: string;
  explanation: string;
  evidence: Evidence[];
  created_at: string;
}

interface TaskRec {
  task_id: string;
  batch_id: string;
  fact_id: string;
  row_seq: number | null;
  task_text: string;
  workflow: string;
  status: string;
  adoption_status: string | null;
  rewritten_claim: string;
  explanation: string;
  evidence: Evidence[];
  attempt: number;
  version: number;
  retried: number;
  manual_retried: number;
  created_at: string;
  updated_at: string;
  history: Snapshot[];
  deleted: boolean;
}

interface BatchRec {
  batch_id: string;
  batch_name: string;
  stage: string;
  rigor: string;
  queue_length: number;
  preload_size: number;
  last_pause_reason: string | null;
  created_at: string;
  finished_at: string | null;
}

interface KeyRec {
  key_id: string;
  key: string;
  key_prefix: string;
  masked: string;
  note: string;
  status: string;
  last_used_at: string | null;
  created_at: string;
}

interface UserRec {
  email: string;
  authority: string;
  role: string;
  registered_via: string;
  default_rigor: string;
  low_credit_warn_absolute: number | null;
  low_credit_alert_enabled: boolean;
  balance: number;
  created_at: string;
  upgraded_at: string | null;
}

const RIGOR_PRICE: Record<string, number> = { full: 5, norm: 4, lite: 2 };
const DEFAULT_QUEUE = 20;
const DEFAULT_PRELOAD = 3;
const ADOPTION_VALUES = ['adopt', 'rewrite', 'undetermined', 'no_need', 'ambiguous'];

export class DemoWorld {
  private user: UserRec;
  private keys: KeyRec[] = [];
  private batches: BatchRec[] = [];
  private tasks: TaskRec[] = [];
  private ledger: Array<Record<string, unknown>> = [];
  private consume: Array<Record<string, unknown>> = [];
  private keySeq = 1;
  private ledgerSeq = 1;
  private taskSeq = 1;
  private readonly now: () => Date;
  private readonly base: number;
  private readonly admin: DemoAdmin;

  constructor(options: { now?: () => Date; role?: string } = {}) {
    this.now = options.now ?? (() => new Date());
    this.base = this.now().getTime();
    this.user = {
      email: 'demo@example.com',
      authority: 'cobuilder',
      role: options.role === 'admin' ? 'admin' : 'user',
      registered_via: 'invite',
      default_rigor: 'full',
      low_credit_warn_absolute: null,
      low_credit_alert_enabled: true,
      balance: 128,
      created_at: iso(this.base - 30 * 86400_000),
      upgraded_at: null,
    };
    this.seed();
    this.admin = new DemoAdmin(this.adminDeps(), { now: this.now });
  }

  handle(req: DemoRequest): DemoResponse {
    const { method, path, query, body } = req;
    const b = (body ?? {}) as Record<string, any>;
    if (path.startsWith('/admin/v1')) {
      const res = this.admin.handle(req);
      if (res) return res;
    }
    let m: RegExpExecArray | null;

    // ---- 账号
    if (method === 'GET' && path === '/api/v1/auth/signup-policy') {
      return ok({ public_signup_enabled: true, require_invite_code: false, invite_code_optional: true });
    }
    if (method === 'POST' && path === '/api/v1/auth/login') {
      if (!b.email || !b.password) return validation({ email: '必填', password: '必填' });
      if (b.password === 'wrong') return fail(401, 'E_UNAUTHORIZED', '邮箱或密码错误');
      this.user.role = String(b.email).includes('admin') ? 'admin' : 'user';
      return ok(this.authPayload(), 200);
    }
    if (method === 'POST' && path === '/api/v1/auth/register') {
      if (!b.email || !b.password) return validation({ email: '必填', password: '必填' });
      if (b.email === 'demo@example.com') return fail(409, 'E_CONFLICT', '邮箱已注册');
      const invited = typeof b.invite_code === 'string' && b.invite_code.length > 0;
      this.user = {
        ...this.user,
        email: b.email,
        authority: invited ? 'cobuilder' : 'basic',
        registered_via: invited ? 'invite' : 'public',
        upgraded_at: null,
      };
      return ok(this.authPayload(), 201, '注册成功');
    }
    if (method === 'POST' && path === '/api/v1/auth/refresh') {
      if (!b.refresh_token) return validation({ refresh_token: '必填' });
      return ok(this.authPayload());
    }
    if (method === 'POST' && path === '/api/v1/auth/logout') return ok({ revoked: 1 }, 200, '已登出');
    if (method === 'POST' && path.startsWith('/api/v1/auth/password/')) {
      return ok(null);
    }

    // ---- 我的账号
    if (method === 'GET' && path === '/api/v1/me') return ok(this.meView());
    if (method === 'DELETE' && path === '/api/v1/me') return ok({ deleted: true });
    if (method === 'PATCH' && path === '/api/v1/me/preferences') {
      if (b.default_rigor && !this.rigors().includes(b.default_rigor)) {
        return fail(403, 'E_FORBIDDEN', '当前等级不可使用该档位');
      }
      if (b.default_rigor) this.user.default_rigor = b.default_rigor;
      if (b.low_credit_warn_absolute !== undefined) {
        if (b.low_credit_warn_absolute === null) this.user.low_credit_warn_absolute = null;
        else if (Number.isInteger(b.low_credit_warn_absolute) && b.low_credit_warn_absolute >= 0) {
          this.user.low_credit_warn_absolute = b.low_credit_warn_absolute;
        } else return validation({ low_credit_warn_absolute: '必须为非负整数或 null' });
      }
      if (b.low_credit_alert_enabled !== undefined) {
        this.user.low_credit_alert_enabled = Boolean(b.low_credit_alert_enabled);
      }
      return ok(this.prefsView());
    }
    if (method === 'POST' && path === '/api/v1/me/invite-upgrade') {
      if (this.user.authority === 'cobuilder') return fail(409, 'E_CONFLICT', '已是共建者');
      if (!b.invite_code) return validation({ invite_code: '必填' });
      this.user.authority = 'cobuilder';
      this.user.upgraded_at = iso(this.now().getTime());
      return ok({ authority: 'cobuilder', rigors: this.rigors() }, 200, '升级成功');
    }

    // ---- Key
    if (method === 'GET' && path === '/api/v1/keys') {
      const page = paginate(this.keys, query);
      return ok({ ...page, total: this.keys.length });
    }
    if (method === 'POST' && path === '/api/v1/keys') {
      const rec = this.newKey(String(b.note ?? ''));
      return ok(
        {
          key_id: rec.key_id,
          key: rec.key,
          key_prefix: rec.key_prefix,
          masked: rec.masked,
          note: rec.note,
          status: rec.status,
          created_at: rec.created_at,
        },
        201,
        '已创建',
      );
    }
    if (method === 'PATCH' && (m = /^\/api\/v1\/keys\/([^/]+)$/.exec(path))) {
      if (b.status !== 'disabled') return validation({ status: '仅接受 disabled' });
      const rec = this.keys.find((k) => k.key_id === decodeURIComponent(m![1]));
      if (!rec) return fail(404, 'E_NOT_FOUND', '资源不存在');
      rec.status = 'disabled';
      return ok({ key_id: rec.key_id, status: 'disabled' });
    }
    if (method === 'DELETE' && (m = /^\/api\/v1\/keys\/([^/]+)$/.exec(path))) {
      const id = decodeURIComponent(m[1]);
      const idx = this.keys.findIndex((k) => k.key_id === id);
      if (idx < 0) return fail(404, 'E_NOT_FOUND', '资源不存在');
      this.keys.splice(idx, 1);
      return ok({ key_id: id, deleted: true });
    }

    // ---- 积分
    if (method === 'GET' && path === '/api/v1/credits/balance') return ok(this.balanceView());
    if (method === 'GET' && path === '/api/v1/credits/ledger') {
      let rows = this.ledger;
      if (query.type) {
        const types = new Set(query.type.split(','));
        rows = rows.filter((r) => types.has(String(r.type)));
      }
      if (query.from) rows = rows.filter((r) => String(r.created_at) >= query.from);
      if (query.to) rows = rows.filter((r) => String(r.created_at).slice(0, 10) <= query.to);
      return ok(paginate(rows, query));
    }
    if (method === 'GET' && path === '/api/v1/credits/consume') {
      let rows = this.consume;
      if (query.batch_id) rows = rows.filter((r) => r.batch_id === query.batch_id);
      if (query.key_id) rows = rows.filter((r) => r.api_key_id === query.key_id);
      if (query.from) rows = rows.filter((r) => String(r.created_at) >= query.from);
      if (query.to) rows = rows.filter((r) => String(r.created_at).slice(0, 10) <= query.to);
      const page = paginate(rows, query);
      const units = page.items.reduce((sum, r) => sum + Number(r.units ?? 0), 0);
      return ok({ ...page, summary: { units, annotation_tasks: page.items.length } });
    }
    if (method === 'POST' && path === '/api/v1/credits/recharge') {
      if (!b.amount_yuan) return validation({ amount_yuan: '必填' });
      return fail(409, 'E_PAYMENT_UNAVAILABLE', '充值通道暂未开放');
    }
    if (method === 'GET' && path.startsWith('/api/v1/orders/')) {
      return fail(404, 'E_NOT_FOUND', '资源不存在');
    }

    // ---- 批次
    if (method === 'GET' && path === '/api/v1/batches') {
      const rows = [...this.batches]
        .filter((x) => !query.stage || x.stage === query.stage)
        .sort((a, c) => (a.created_at < c.created_at ? 1 : -1))
        .map((x) => this.batchView(x));
      return ok(paginate(rows, query));
    }
    if (method === 'POST' && path === '/api/v1/batches') {
      const name = String(b.batch_name ?? '').trim();
      const id = String(b.batch_id ?? '').trim();
      if (!name) return validation({ batch_name: '必填' });
      if (name.length > 64) return validation({ batch_name: '必须为 1–64 字符' });
      const existing = this.batches.find((x) => x.batch_name === name || (id && x.batch_id === id));
      if (existing) {
        if (existing.batch_name !== name) return fail(409, 'E_CONFLICT', '批次名已被占用');
        return ok(this.createBatchView(existing, false));
      }
      if (this.user.authority !== 'cobuilder' && b.rigor === 'lite') {
        return fail(403, 'E_FORBIDDEN', '当前等级不可使用该档位');
      }
      const rec: BatchRec = {
        batch_id: id || `demo_${this.batches.length + 1}`,
        batch_name: name,
        stage: 'running',
        rigor: b.rigor ?? this.user.default_rigor,
        queue_length: DEFAULT_QUEUE,
        preload_size: DEFAULT_PRELOAD,
        last_pause_reason: null,
        created_at: iso(this.now().getTime()),
        finished_at: null,
      };
      this.batches.push(rec);
      return ok(this.createBatchView(rec, true), 201);
    }
    if ((m = /^\/api\/v1\/batches\/([^/]+)\/?$/.exec(path))) {
      const rec = this.findBatch(decodeURIComponent(m[1]));
      if (!rec) return fail(404, 'E_NOT_FOUND', '资源不存在');
      if (method === 'GET') return ok(this.batchDetail(rec));
      if (method === 'PATCH') {
        if (b.batch_name !== undefined) {
          const name = String(b.batch_name).trim();
          if (!name || name.length > 64) return validation({ batch_name: '必须为 1–64 字符' });
          if (this.batches.some((x) => x.batch_name === name && x !== rec)) {
            return fail(409, 'E_CONFLICT', '批次名已被占用');
          }
          rec.batch_name = name;
        }
        if (b.rigor !== undefined) {
          if (!['full', 'norm', 'lite'].includes(b.rigor)) return validation({ rigor: '未知档位' });
          if (b.rigor === 'lite' && this.user.authority !== 'cobuilder') {
            return fail(403, 'E_FORBIDDEN', '当前等级不可使用该档位');
          }
          rec.rigor = b.rigor;
        }
        if (b.queue_length !== undefined) rec.queue_length = Number(b.queue_length);
        if (b.preload_size !== undefined) rec.preload_size = Number(b.preload_size);
        return ok(this.batchDetail(rec));
      }
    }
    if (method === 'POST' && (m = /^\/api\/v1\/batches\/([^/]+)\/tasks$/.exec(path))) {
      return this.intake(decodeURIComponent(m[1]), b);
    }
    if (method === 'POST' && (m = /^\/api\/v1\/batches\/([^/]+)\/(pause|resume|stop)$/.exec(path))) {
      const rec = this.findBatch(decodeURIComponent(m[1]));
      if (!rec) return fail(404, 'E_NOT_FOUND', '资源不存在');
      const action = m[2];
      if (action === 'pause') {
        if (rec.stage !== 'running') return fail(409, 'E_CONFLICT', '当前阶段不可暂停');
        rec.stage = 'paused';
        rec.last_pause_reason = 'manual';
        return ok({ batch_id: rec.batch_id, stage: rec.stage, requeued: 0 });
      }
      if (action === 'resume') {
        if (rec.stage !== 'paused') return fail(409, 'E_CONFLICT', '只有暂停的批次可以恢复');
        rec.stage = 'running';
        rec.last_pause_reason = null;
        return ok({ batch_id: rec.batch_id, stage: rec.stage, requeued: 0 });
      }
      if (rec.stage !== 'running' && rec.stage !== 'paused') {
        return fail(409, 'E_CONFLICT', '当前阶段不可停止');
      }
      rec.stage = 'cancelling';
      return ok({ batch_id: rec.batch_id, stage: rec.stage, requeued: 0 }, 202, '已请求停止');
    }
    if (method === 'GET' && (m = /^\/api\/v1\/batches\/([^/]+)\/tasks$/.exec(path))) {
      return this.listTasks(decodeURIComponent(m[1]), query);
    }
    if (method === 'GET' && (m = /^\/api\/v1\/batches\/([^/]+)\/stats$/.exec(path))) {
      const rec = this.findBatch(decodeURIComponent(m[1]));
      if (!rec) return fail(404, 'E_NOT_FOUND', '资源不存在');
      const rows = this.liveTasks(rec.batch_id);
      return ok({
        batch_id: rec.batch_id,
        date: query.date ?? iso(this.now().getTime()).slice(0, 10),
        submitted_today: rows.length,
        finished_today: rows.filter((t) => t.status === 'finish').length,
        failed_today: rows.filter((t) => t.status === 'verify_failed').length,
        total_tasks: rows.length,
      });
    }
    if (method === 'GET' && (m = /^\/api\/v1\/batches\/([^/]+)\/export-data$/.exec(path))) {
      const rec = this.findBatch(decodeURIComponent(m[1]));
      if (!rec) return fail(404, 'E_NOT_FOUND', '资源不存在');
      return ok(this.exportData(rec, query));
    }

    // ---- 标注任务
    if (method === 'GET' && path === '/api/v1/tasks') {
      const batchRef = query.batch_id || query.batch_name || '';
      const rec = this.findBatch(batchRef);
      if (!rec || !query.fact_id) return validation({ batch_id: 'batch_id 与 fact_id 都必填' });
      const task = this.liveTasks(rec.batch_id).find((t) => t.fact_id === query.fact_id);
      if (!task) return fail(404, 'E_NOT_FOUND', '资源不存在');
      return ok(this.taskView(task));
    }
    if ((m = /^\/api\/v1\/tasks\/([^/]+)(\/versions)?$/.exec(path))) {
      const id = decodeURIComponent(m[1]);
      const task = this.tasks.find((t) => !t.deleted && t.task_id === id);
      if (!task) return fail(404, 'E_NOT_FOUND', '资源不存在');
      if (method === 'GET' && m[2]) return ok(this.versionsView(task));
      if (method === 'GET') return ok(this.taskView(task));
      if (method === 'PATCH') return this.patchTask(task, b);
      if (method === 'DELETE') return this.deleteTask(task);
    }
    if (method === 'POST' && (m = /^\/api\/v1\/tasks\/([^/]+)\/retry$/.exec(path))) {
      return this.retryTask(decodeURIComponent(m[1]), String(b.reason ?? ''));
    }
    if (method === 'POST' && (m = /^\/api\/v1\/tasks\/([^/]+)\/recheck$/.exec(path))) {
      return this.recheckTask(decodeURIComponent(m[1]), String(b.rigor ?? ''));
    }

    // ---- 反馈
    if (method === 'POST' && path === '/api/v1/feedback') {
      const items = Array.isArray(b.items) ? b.items : [];
      let updated = 0;
      let skipped = 0;
      const results = items.map((item: any) => {
        const task = this.tasks.find((t) => !t.deleted && t.task_id === item.task_id);
        const ev = task?.evidence.find((e) => e.content_id === item.content_id);
        if (!task || !ev) {
          skipped += 1;
          return { task_id: item.task_id, content_id: item.content_id, ok: false, code: 'E_NOT_FOUND' };
        }
        const source = item.source ?? 'human';
        if (ev.feedback.startsWith('human:') && source !== 'human') {
          skipped += 1;
          return { task_id: item.task_id, content_id: item.content_id, ok: false, code: 'E_CONFLICT' };
        }
        if (!['related', 'unrelated'].includes(item.feedback)) {
          skipped += 1;
          return { task_id: item.task_id, content_id: item.content_id, ok: false, code: 'E_VALIDATION' };
        }
        ev.feedback = source === 'human' ? `human:${item.feedback}` : item.feedback;
        if (source === 'human') ev.feedback = `human:${item.feedback}`;
        updated += 1;
        return { task_id: item.task_id, content_id: item.content_id, ok: true };
      });
      return ok({ results, updated, skipped });
    }

    if (method === 'GET' && path === '/healthz') return ok({ status: 'ok' });
    return fail(404, 'E_NOT_FOUND', '资源不存在');
  }

  // ------------------------------------------------------------ 管理端依赖

  private adminDeps(): AdminDeps {
    const owner = 'u_demo0001';
    return {
      user: () => ({
        user_id: owner,
        email: this.maskEmail(this.user.email),
        authority: this.user.authority,
        role: this.user.role,
        status: 'active',
        credit_balance: this.user.balance,
        registered_via: this.user.registered_via,
        default_rigor: this.user.default_rigor,
        created_at: this.user.created_at,
        upgraded_at: this.user.upgraded_at,
        keys: this.keys.length,
      }),
      batches: () =>
        this.batches.map((b) => ({
          batch_id: b.batch_id,
          batch_name: b.batch_name,
          stage: b.stage,
          rigor: b.rigor,
          total_tasks: this.liveTasks(b.batch_id).length,
          created_at: b.created_at,
          owner_id: owner,
        })),
      tasks: () =>
        this.tasks
          .filter((t) => !t.deleted)
          .map((t) => ({
            task_id: t.task_id,
            batch_id: t.batch_id,
            fact_id: t.fact_id,
            owner_id: owner,
            status: t.status,
            stage: this.stageFor(t.status),
            adoption_status: t.adoption_status,
            updated_at: t.updated_at,
          })),
      task: (id) => this.adminTask(id),
      balance: () => this.user.balance,
      addBalance: (delta) => {
        this.user.balance += delta;
      },
    };
  }

  private adminTask(id: string): AdminTaskDetailInput | null {
    const t = this.tasks.find((x) => !x.deleted && x.task_id === id);
    if (!t) return null;
    const hasResult = t.adoption_status !== null;
    return {
      task_id: t.task_id,
      batch_id: t.batch_id,
      fact_id: t.fact_id,
      owner_id: 'u_demo0001',
      status: t.status,
      stage: this.stageFor(t.status),
      adoption_status: t.adoption_status,
      updated_at: t.updated_at,
      task_text: t.task_text,
      row_seq: t.row_seq,
      rigor: this.findBatch(t.batch_id)?.rigor ?? this.user.default_rigor,
      explanation: t.explanation,
      rewritten_claim: t.rewritten_claim,
      provider: hasResult ? 'opencode-go' : null,
      model: hasResult ? 'deepseek-v4.1-flash' : null,
      prompt_version: hasResult ? 'pv_20261210_1' : null,
      evidence_links: t.evidence.map((e) => ({
        content_id: e.content_id,
        link: e.link,
        argument: e.argument ?? '',
        raw_key_text: e.raw_key_text,
        authority: e.authority,
        authority_basis: 'model',
        feedback: e.feedback.replace(/^human:/, ''),
        feedback_source: e.feedback.startsWith('human:') ? 'human' : 'model',
        page_state: 'ok',
        hit_result: 'all',
      })),
      versions: [
        { task_id: t.task_id, attempt: 0, current: true },
        ...t.history.map((_, i) => ({ task_id: `av_demo${String(i + 1).padStart(4, '0')}`, attempt: i + 1, current: false })),
      ],
    };
  }

  // ------------------------------------------------------------ 视图

  private rigors(): string[] {
    return this.user.authority === 'cobuilder' ? ['full', 'norm', 'lite'] : ['full', 'norm'];
  }

  private meView() {
    return {
      user_id: 'u_demo0001',
      email: this.maskEmail(this.user.email),
      authority: this.user.authority,
      registered_via: this.user.registered_via,
      role: this.user.role,
      rigors: this.rigors(),
      default_rigor: this.user.default_rigor,
      credit_balance: this.user.balance,
      created_at: this.user.created_at,
      upgraded_at: this.user.upgraded_at,
    };
  }

  private prefsView() {
    return {
      default_rigor: this.user.default_rigor,
      low_credit_warn_absolute: this.user.low_credit_warn_absolute,
      low_credit_alert_enabled: this.user.low_credit_alert_enabled,
    };
  }

  private authPayload() {
    return {
      user_id: 'u_demo0001',
      email: this.maskEmail(this.user.email),
      authority: this.user.authority,
      registered_via: this.user.registered_via,
      rigors: this.rigors(),
      access_token: `demo_access_${this.now().getTime()}`,
      refresh_token: `demo_refresh_${this.now().getTime()}`,
      expires_in: 900,
    };
  }

  private balanceView() {
    const price = RIGOR_PRICE[this.user.default_rigor] ?? 5;
    const warn = this.user.low_credit_warn_absolute ?? 50;
    let low_level = 'none';
    if (this.user.balance < warn) low_level = 'critical';
    else if (this.user.balance < warn * 2) low_level = 'warn';
    return {
      balance: this.user.balance,
      low_level,
      estimated_remaining_tasks: Math.floor(this.user.balance / price),
      thresholds: { warn, critical_estimated: null },
      computed_at: iso(this.now().getTime()),
    };
  }

  private batchCounts(batchId: string) {
    const rows = this.liveTasks(batchId);
    const count = (st: string) => rows.filter((t) => t.status === st).length;
    const verify = rows.filter((t) => stateForStatus(t.status) === 'processing').length;
    const confirm = rows.filter((t) => stateForStatus(t.status) === 'pending').length;
    return {
      total: rows.length,
      verify,
      confirm,
      finish: count('finish'),
      ignore: count('ignore'),
      blocked: count('verify_blocked'),
      failed: count('verify_failed'),
    };
  }

  private batchView(rec: BatchRec) {
    const counts = this.batchCounts(rec.batch_id);
    const progress = counts.total ? counts.finish / counts.total : 0;
    return {
      batch_id: rec.batch_id,
      batch_name: rec.batch_name,
      stage: rec.stage,
      rigor: rec.rigor,
      progress,
      counts,
      submitted_today: counts.total,
      created_at: rec.created_at,
      finished_at: rec.finished_at,
    };
  }

  private batchDetail(rec: BatchRec) {
    return {
      ...this.batchView(rec),
      queue_length: rec.queue_length,
      preload_size: rec.preload_size,
      last_pause_reason: rec.last_pause_reason,
    };
  }

  private createBatchView(rec: BatchRec, created: boolean) {
    return {
      batch_id: rec.batch_id,
      batch_name: rec.batch_name,
      stage: rec.stage,
      rigor: rec.rigor,
      created,
      total_tasks: this.liveTasks(rec.batch_id).length,
      created_at: rec.created_at,
    };
  }

  private taskView(t: TaskRec) {
    return {
      task_id: t.task_id,
      batch_id: t.batch_id,
      fact_id: t.fact_id,
      row_seq: t.row_seq,
      task_text: t.task_text,
      stage: this.stageFor(t.status),
      status: t.status,
      adoption_status: t.adoption_status,
      rewritten_claim: t.rewritten_claim,
      explanation: t.explanation,
      evidence_links: t.evidence.map((e) => ({
        content_id: e.content_id,
        link: e.link,
        raw_key_text: e.raw_key_text,
        authority: e.authority,
        feedback: e.feedback.replace(/^human:/, ''),
      })),
      attempt: t.attempt,
      version: t.version,
      created_at: t.created_at,
      updated_at: t.updated_at,
    };
  }

  private versionsView(t: TaskRec) {
    const items = [
      {
        task_id: t.task_id,
        attempt: 0,
        current: true,
        adoption_status: t.adoption_status,
        status_snapshot: t.status,
        provider: null,
        created_at: t.updated_at,
      },
      ...t.history.map((snap, i) => ({
        task_id: `av_demo${String(i + 1).padStart(4, '0')}`,
        attempt: i + 1,
        current: false,
        adoption_status: snap.adoption_status,
        status_snapshot: snap.status,
        provider: null,
        created_at: snap.created_at,
      })),
    ];
    return { items, next_cursor: null, total: null };
  }

  private exportData(rec: BatchRec, query: Record<string, string>) {
    const rows = this.liveTasks(rec.batch_id)
      .slice()
      .sort((a, b) => (a.row_seq ?? 0) - (b.row_seq ?? 0));
    const limit = Math.min(Math.max(Number(query.limit) || 2000, 1), 2000);
    const cursor = Math.max(Number(query.cursor) || 0, 0);
    const slice = rows.slice(cursor, cursor + limit);
    const seqs = rows.map((t) => t.row_seq).filter((s): s is number => s !== null);
    const seqOk = seqs.length === 0 || seqs.every((s, i) => s === i + 1);
    return {
      batch_id: rec.batch_id,
      total: rows.length,
      seq_ok: seqOk,
      next_cursor: cursor + limit < rows.length ? cursor + limit : null,
      rows: slice.map((t) => ({
        row_seq: t.row_seq,
        fact_id: t.fact_id,
        adoption_status: t.adoption_status,
        adoption_status_display: adoptionLabel(t.adoption_status),
        explanation: t.explanation,
        rewritten_claim: t.rewritten_claim,
        evidence_links: t.evidence
          .filter((e) => !e.feedback.endsWith('unrelated'))
          .map((e) => ({ link: e.link, raw_key_text: e.raw_key_text })),
        workflow: t.workflow,
      })),
    };
  }

  // ------------------------------------------------------------ 行为

  private intake(ref: string, body: Record<string, any>): DemoResponse {
    const rec = this.findBatch(ref);
    if (!rec) return fail(404, 'E_NOT_FOUND', '资源不存在');
    if (rec.stage === 'cancelled' || rec.stage === 'finished') {
      return fail(409, 'E_CONFLICT', '批次已结束，不能继续入库');
    }
    const tasks = Array.isArray(body.tasks) ? body.tasks : [];
    if (tasks.length < 1 || tasks.length > 5000) return validation({ tasks: '条数必须为 1–5000' });
    const hasSeq = tasks.some((t: any) => t.row_seq !== undefined && t.row_seq !== null);
    const rejected: Array<{ index: number; fact_id: string; reason: string }> = [];
    const seen = new Set(this.liveTasks(rec.batch_id).map((t) => t.fact_id));
    tasks.forEach((t: any, i: number) => {
      const fid = String(t.fact_id ?? '').trim();
      const text = String(t.task_text ?? '').trim();
      if (hasSeq && t.row_seq !== i + 1) {
        rejected.push({ index: i, fact_id: fid, reason: 'row_seq 必须从 1 开始连续、无重复' });
      } else if (!fid || fid.length > 64) {
        rejected.push({ index: i, fact_id: fid, reason: 'fact_id 缺失或超过 64 字符' });
      } else if (seen.has(fid)) {
        rejected.push({ index: i, fact_id: fid, reason: 'duplicate' });
      } else if (!text || text.length > 2000) {
        rejected.push({ index: i, fact_id: fid, reason: 'task_text 必须为 1–2000 字符' });
      }
      seen.add(fid);
    });
    if (rejected.length) {
      return fail(400, 'E_VALIDATION', '存在非法行，整请求未入库', { rejected_rows: rejected });
    }
    const stamp = iso(this.now().getTime());
    for (const [i, t] of tasks.entries()) {
      const fid = String(t.fact_id).trim();
      this.tasks.push({
        task_id: `at_demo${String(this.taskSeq++).padStart(4, '0')}`,
        batch_id: rec.batch_id,
        fact_id: fid,
        row_seq: hasSeq ? i + 1 : null,
        task_text: String(t.task_text).trim(),
        workflow: String(t.workflow_raw ?? 'pending') || 'pending',
        status: 'verify_queued',
        adoption_status: null,
        rewritten_claim: '',
        explanation: '',
        evidence: [],
        attempt: 0,
        version: 0,
        retried: 0,
        manual_retried: 0,
        created_at: stamp,
        updated_at: stamp,
        history: [],
        deleted: false,
      });
    }
    return ok(
      {
        batch_id: rec.batch_id,
        batch_name: rec.batch_name,
        accepted_rows: tasks.length,
        skipped_rows: 0,
        total_rows: tasks.length,
        rejected_rows: [],
      },
      202,
      '已受理',
    );
  }

  private listTasks(ref: string, query: Record<string, string>): DemoResponse {
    const rec = this.findBatch(ref);
    if (!rec) return fail(404, 'E_NOT_FOUND', '资源不存在');
    let rows = this.liveTasks(rec.batch_id);
    if (query.state) {
      const allowed = new Set(['processing', 'pending', 'done', 'archived']);
      if (!allowed.has(query.state)) return validation({ state: '必须为 processing / pending / done / archived' });
      rows = rows.filter((t) => stateForStatus(t.status) === query.state);
    } else if (query.status) {
      const set = new Set(query.status.split(','));
      rows = rows.filter((t) => set.has(t.status));
    }
    const items = rows
      .slice()
      .sort((a, b) => (a.row_seq ?? 0) - (b.row_seq ?? 0))
      .map((t) => this.taskView(t));
    return ok(paginate(items, query));
  }

  private patchTask(task: TaskRec, body: Record<string, any>): DemoResponse {
    if (task.status === 'finish' && body.confirm !== true) {
      return fail(409, 'E_CONFLICT', '已完成的任务需要二次确认');
    }
    if (body.adoption_status !== undefined) {
      if (!ADOPTION_VALUES.includes(body.adoption_status)) {
        return validation({ adoption_status: '未知采纳情况' });
      }
    }
    const nextAdoption = body.adoption_status !== undefined ? body.adoption_status : task.adoption_status;
    const nextRewrite = body.rewritten_claim !== undefined ? String(body.rewritten_claim) : task.rewritten_claim;
    if (nextAdoption === 'rewrite' && !nextRewrite.trim()) {
      return validation({ rewritten_claim: '改写时必填' });
    }
    const snapshot: Snapshot = {
      status: task.status,
      adoption_status: task.adoption_status,
      rewritten_claim: task.rewritten_claim,
      explanation: task.explanation,
      evidence: task.evidence.map((e) => ({ ...e })),
      created_at: task.updated_at,
    };
    task.history.unshift(snapshot);
    task.adoption_status = nextAdoption;
    task.rewritten_claim = nextRewrite;
    if (body.explanation !== undefined) task.explanation = String(body.explanation);
    if (Array.isArray(body.evidence_links)) {
      const byId = new Map(task.evidence.map((e) => [e.content_id, e]));
      const next: Evidence[] = [];
      for (const item of body.evidence_links) {
        if (item.content_id && byId.has(item.content_id)) {
          next.push(byId.get(item.content_id)!);
        } else if (item.link) {
          next.push({
            content_id: `ct_${task.fact_id}_${next.length + 1}`,
            link: String(item.link),
            raw_key_text: Array.isArray(item.raw_key_text) ? item.raw_key_text.map(String) : [],
            authority: Boolean(item.authority),
            feedback: 'unreviewed',
          });
        }
      }
      task.evidence = next;
    }
    task.status = 'confirm_queued';
    task.version += 1;
    task.updated_at = iso(this.now().getTime());
    return ok(this.taskView(task));
  }

  private deleteTask(task: TaskRec): DemoResponse {
    if (!task.history.length) {
      task.deleted = true;
      return ok({ task_id: task.task_id, deleted: true, restored: false, status: null });
    }
    const snap = task.history.shift()!;
    task.status = snap.status;
    task.adoption_status = snap.adoption_status;
    task.rewritten_claim = snap.rewritten_claim;
    task.explanation = snap.explanation;
    task.evidence = snap.evidence;
    task.updated_at = iso(this.now().getTime());
    return ok({ task_id: task.task_id, deleted: true, restored: true, status: task.status });
  }

  private retryTask(taskId: string, _reason: string): DemoResponse {
    const task = this.tasks.find((t) => !t.deleted && t.task_id === taskId);
    if (!task) return fail(404, 'E_NOT_FOUND', '资源不存在');
    const retryable = ['verify_retry_wait', 'verify_failed', 'confirm_queued', 'ignore'];
    if (!retryable.includes(task.status)) {
      return fail(409, 'E_CONFLICT', '当前状态不可重试');
    }
    const taskRemaining = 3 - task.retried;
    const userRemaining = Math.floor(this.liveTasks(task.batch_id).length * 0.5) + 10 - task.manual_retried;
    if (taskRemaining <= 0) {
      return fail(409, 'E_RETRY_LIMIT', '该标注任务的重试次数已用尽', { scope: 'task' });
    }
    if (userRemaining <= 0) {
      return fail(409, 'E_RETRY_LIMIT', '当前账号的重试额度已用尽', { scope: 'user' });
    }
    task.retried += 1;
    task.manual_retried += 1;
    task.status = 'verify_queued';
    task.updated_at = iso(this.now().getTime());
    this.enqueueConsume(task, 0);
    return ok(
      {
        task_id: task.task_id,
        status: task.status,
        retry_count: task.retried,
        manual_retry_count: task.manual_retried,
        quota: { task_remaining: taskRemaining - 1, user_remaining: userRemaining - 1 },
      },
      202,
      '已重新入队',
    );
  }

  private recheckTask(taskId: string, rigor: string): DemoResponse {
    const task = this.tasks.find((t) => !t.deleted && t.task_id === taskId);
    if (!task) return fail(404, 'E_NOT_FOUND', '资源不存在');
    if (['verify_queued', 'verify_processing', 'confirm_processing'].includes(task.status)) {
      return fail(409, 'E_CONFLICT', '正在处理中，不能重新核查');
    }
    const batch = this.findBatch(task.batch_id);
    const rigorUse = rigor || batch?.rigor || this.user.default_rigor;
    const price = RIGOR_PRICE[rigorUse] ?? 5;
    if (this.user.balance < price) {
      return fail(402, 'E_QUOTA_EXCEEDED', '积分不足，请充值后继续');
    }
    const previous = task.attempt;
    task.history.unshift({
      status: task.status,
      adoption_status: task.adoption_status,
      rewritten_claim: task.rewritten_claim,
      explanation: task.explanation,
      evidence: task.evidence.map((e) => ({ ...e })),
      created_at: task.updated_at,
    });
    task.attempt = 0;
    task.status = 'verify_queued';
    task.updated_at = iso(this.now().getTime());
    this.user.balance -= price;
    this.pushLedger('consume', -price, `task:${task.task_id}`);
    this.enqueueConsume(task, price, rigorUse);
    return ok(
      {
        task_id: task.task_id,
        status: task.status,
        attempt: 0,
        previous_attempt: previous,
        charged_units_estimate: price,
      },
      202,
      '已重新核查',
    );
  }

  // ------------------------------------------------------------ 数据

  private enqueueConsume(task: TaskRec, units: number, rigor?: string) {
    this.consume.unshift({
      id: this.ledgerSeq++,
      task_id: task.task_id,
      batch_id: task.batch_id,
      fact_id: task.fact_id,
      rigor: rigor ?? this.findBatch(task.batch_id)?.rigor ?? this.user.default_rigor,
      units,
      attempt: task.attempt,
      api_key_id: null,
      created_at: iso(this.now().getTime()),
    });
  }

  private pushLedger(type: string, delta: number, ref: string, refType = 'task') {
    this.ledger.unshift({
      id: this.ledgerSeq++,
      type,
      delta,
      balance_after: this.user.balance,
      ref_type: refType,
      ref_id: ref,
      created_at: iso(this.now().getTime()),
    });
  }

  private newKey(note: string): KeyRec {
    const secret = `ak_live_${Math.random().toString(36).slice(2, 12)}${Math.random().toString(36).slice(2, 12)}`;
    const rec: KeyRec = {
      key_id: `key_demo${String(this.keySeq++).padStart(2, '0')}`,
      key: secret,
      key_prefix: secret.slice(0, 12),
      masked: `${secret.slice(0, 12)}****`,
      note,
      status: 'active',
      last_used_at: null,
      created_at: iso(this.now().getTime()),
    };
    this.keys.unshift({
      ...rec,
      key: '',
    });
    return rec;
  }

  private findBatch(ref: string): BatchRec | undefined {
    if (!ref) return undefined;
    return this.batches.find((b) => b.batch_id === ref || b.batch_name === ref);
  }

  private liveTasks(batchId: string): TaskRec[] {
    return this.tasks.filter((t) => !t.deleted && t.batch_id === batchId);
  }

  private stageFor(status: string): string {
    if (status.startsWith('verify')) return 'verify';
    if (status.startsWith('confirm')) return 'confirm';
    return status;
  }

  private maskEmail(email: string): string {
    const [name, domain] = email.split('@');
    if (!domain) return email;
    return `${name.slice(0, 2)}***@${domain}`;
  }

  private seed() {
    const day = 86400_000;
    const keys: KeyRec[] = [
      {
        key_id: 'key_demo01',
        key: '',
        key_prefix: 'ak_live_demo',
        masked: 'ak_live_demo****',
        note: '拓展端（Chrome）',
        status: 'active',
        last_used_at: null,
        created_at: iso(this.base - 12 * day),
      },
    ];
    this.keys = keys;

    this.batches = [
      {
        batch_id: 'demo1',
        batch_name: '示例批次 · 新闻核查',
        stage: 'running',
        rigor: 'full',
        queue_length: DEFAULT_QUEUE,
        preload_size: DEFAULT_PRELOAD,
        last_pause_reason: null,
        created_at: iso(this.base - 2 * day),
        finished_at: null,
      },
      {
        batch_id: 'demo2',
        batch_name: '示例批次 · 已归档',
        stage: 'finished',
        rigor: 'norm',
        queue_length: DEFAULT_QUEUE,
        preload_size: DEFAULT_PRELOAD,
        last_pause_reason: null,
        created_at: iso(this.base - 9 * day),
        finished_at: iso(this.base - 7 * day),
      },
    ];

    const mk = (
      batchId: string,
      factId: string,
      rowSeq: number,
      text: string,
      status: string,
      patch: Partial<TaskRec> = {},
    ): TaskRec => {
      const stamp = iso(this.base - 2 * day + rowSeq * 60_000);
      return {
        ...({
        task_id: `at_demo${String(this.taskSeq++).padStart(4, '0')}`,
        batch_id: batchId,
        fact_id: factId,
        row_seq: rowSeq,
        task_text: text,
        workflow: 'pending',
        status,
        adoption_status: null,
        rewritten_claim: '',
        explanation: '',
        evidence: [],
        attempt: 0,
        version: 0,
        retried: 0,
        manual_retried: 0,
        created_at: stamp,
        updated_at: stamp,
        history: [],
        deleted: false,
        ...patch,
        } as TaskRec),
      };
    };

    this.tasks = [
      mk('demo1', 'N0001', 1, '星海市于 2001 年成立，是首批沿海开放城市之一。', 'confirm_queued', {
        adoption_status: 'rewrite',
        rewritten_claim: '星海市于 1999 年设立，2001 年被列为沿海开放城市。',
        explanation: '市政府网站记载设立于 1999 年，2001 年的说法来自另一份报道，已按前者改写。',
        version: 1,
        evidence: [
          {
            content_id: 'ct_demo1_01',
            link: 'https://example.gov.cn/about',
            argument: '市政府网站明确记载设立于 1999 年，与陈述中的 2001 年不一致。',
            raw_key_text: ['1999 年设立'],
            authority: true,
            feedback: 'unreviewed',
          },
          {
            content_id: 'ct_demo1_02',
            link: 'https://news.example.com/a',
            argument: '该报道只提到 2001 年开放，未提设立年份。',
            raw_key_text: ['2001 年开放'],
            authority: false,
            feedback: 'unreviewed',
          },
        ],
      }),
      mk('demo1', 'N0002', 2, '该市 2024 年 GDP 增速为 7.8%。', 'verify_queued'),
      mk('demo1', 'N0003', 3, '公司总部位于星海市高新区。', 'finish', {
        adoption_status: 'adopt',
        explanation: '公司官网与工商登记均记载总部在高新区。',
        version: 1,
        evidence: [
          {
            content_id: 'ct_demo1_03',
            link: 'https://example.com/contact',
            argument: '公司官网联系页写着总部位于高新区。',
            raw_key_text: ['高新区'],
            authority: true,
            feedback: 'unreviewed',
          },
        ],
      }),
      mk('demo1', 'N0004', 4, '该政策自 2025 年 1 月起实施。', 'verify_failed'),
      mk('demo2', 'N0001', 1, '该产品于 2023 年获得设计奖。', 'finish', {
        adoption_status: 'adopt',
        explanation: '奖项官网可查。',
        version: 1,
        evidence: [
          {
            content_id: 'ct_demo2_01',
            link: 'https://awards.example.com/2023',
            argument: '奖项官网 2023 年获奖名单中有该产品。',
            raw_key_text: ['获奖名单'],
            authority: true,
            feedback: 'unreviewed',
          },
        ],
      }),
      mk('demo2', 'N0002', 2, '该品牌创立于 2010 年。', 'finish', {
        adoption_status: 'rewrite',
        rewritten_claim: '该品牌创立于 2011 年。',
        explanation: '企业年报显示注册时间为 2011 年。',
        version: 1,
      }),
      mk('demo2', 'N0003', 3, '该活动每年举办一次。', 'ignore', {
        adoption_status: 'no_need',
        explanation: '陈述为常识性描述，无需查证。',
        version: 1,
      }),
      mk('demo2', 'N0004', 4, '该车型续航 700 公里。', 'finish', {
        adoption_status: 'undetermined',
        explanation: '不同测试标准下的续航差异较大，无法给出唯一结论。',
        version: 1,
      }),
    ];

    this.ledger = [
      {
        id: this.ledgerSeq++,
        type: 'grant',
        delta: 100,
        balance_after: 100,
        ref_type: 'admin',
        ref_id: 'ad_demo01',
        created_at: iso(this.base - 20 * day),
      },
      {
        id: this.ledgerSeq++,
        type: 'consume',
        delta: -5,
        balance_after: 95,
        ref_type: 'task',
        ref_id: 'at_demo0003',
        batch_id: 'demo1',
        rigor: 'full',
        created_at: iso(this.base - 2 * day),
      },
      {
        id: this.ledgerSeq++,
        type: 'recharge',
        delta: 40,
        balance_after: 135,
        ref_type: 'order',
        ref_id: 'od_demo01',
        created_at: iso(this.base - 1 * day),
      },
      {
        id: this.ledgerSeq++,
        type: 'consume',
        delta: -4,
        balance_after: 131,
        ref_type: 'task',
        ref_id: 'at_demo0006',
        batch_id: 'demo2',
        rigor: 'norm',
        created_at: iso(this.base - 7 * day),
      },
    ];
    // 余额对齐流水快照，保证演示数据自洽。
    this.user.balance = 128;
  }
}
