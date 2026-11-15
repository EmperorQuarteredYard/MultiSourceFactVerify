/**
 * Demo WebSocket: an in-memory socket that speaks the 06 §3 protocol to a
 * scripted server. The side panel uses the same surface as production
 * (`onopen` / `send` / `onmessage` / `close`), so swapping in a real socket is a
 * one-line change in the client factory.
 *
 * Implemented: hello/hello_ack (with `last_event_id` replay), claim.submit →
 * item.created/updated, item.result, task.state, task.done, error, ping/pong and
 * `replay_truncated`.
 */
import { userState, buildWorld, type DemoWorld } from './world';

const BACKOFF_MS = [1000, 2000, 4000, 8000, 16000, 30000];

type Handler<T> = ((ev: T) => void) | null;

export interface Step {
  at: number;
  status: string;
  type?: string;
  adoption_status?: string;
  rewritten_claim?: string;
  explanation?: string;
  illusion?: unknown;
  evidence_links?: unknown[];
}

export function progressOf(task: { counts: TaskCounts }): number {
  const c = task.counts;
  if (!c.total) return 0;
  return (c.submitted + c.archived) / c.total;
}

export interface TaskCounts {
  total: number; queued: number; verifying: number; ready: number;
  blocked: number; failed: number; submitted: number; archived: number;
  [status: string]: number;
}

export function recount(world: DemoWorld, task: { external_task_id: string }): TaskCounts {
  const mine = world.items.filter((x) => x.task_id === task.external_task_id);
  const c: TaskCounts = { total: mine.length, queued: 0, verifying: 0, ready: 0, blocked: 0, failed: 0, submitted: 0, archived: 0 };
  for (const x of mine) {
    if (x.status === 'retry_wait') c.queued += 1;
    else if (c[x.status] !== undefined) c[x.status] += 1;
  }
  return c;
}

function defaultProgress(_item: unknown, _world: DemoWorld): Step[] {
  const sample = buildWorld().itemDetail['it_u_DEMO0001_208272_N0021'];
  return [
    { at: 500, status: 'verifying', type: 'item.updated' },
    {
      at: 1400, status: 'ready', type: 'item.result',
      adoption_status: sample.adoption_status,
      rewritten_claim: sample.rewritten_claim,
      explanation: sample.explanation,
      illusion: sample.illusion,
      evidence_links: sample.evidence_links,
    },
  ];
}

export interface SocketMessage {
  data: string;
}

export interface SocketClose {
  code: number;
  reason: string;
}

export interface SocketOptions {
  script?: Step[] | null;
}

/** The subset of the browser WebSocket surface the pages use. */
export interface SocketLike {
  readyState: number;
  onopen: Handler<unknown>;
  onmessage: Handler<SocketMessage>;
  onclose: Handler<SocketClose>;
  onerror: Handler<unknown>;
  send(data: string): void;
  close(code?: number, reason?: string): void;
}

export class MockWebSocket implements SocketLike {
  readyState = 0;
  onopen: Handler<unknown> = null;
  onmessage: Handler<SocketMessage> = null;
  onclose: Handler<SocketClose> = null;
  onerror: Handler<unknown> = null;

  readonly world: DemoWorld;
  readonly sent: any[] = [];
  lastSeen: unknown = null;
  helloAck: unknown = null;
  closedByUser = false;
  heartbeatOk = true;

  private eventId = 0;
  private timers: ReturnType<typeof setTimeout>[] = [];
  private script: Step[] | null;

  constructor(world: DemoWorld, options: SocketOptions = {}) {
    this.world = world;
    this.script = options.script ?? null;
    this.later(() => {
      if (this.readyState !== 0) return;
      this.readyState = 1;
      this.onopen?.({});
    }, 150);
  }

  private later(fn: () => void, ms: number): void {
    this.timers.push(setTimeout(fn, ms));
  }

  private emit(type: string, payload?: unknown, eventId?: number): void {
    if (this.readyState !== 1) return;
    const frame: Record<string, unknown> = { v: 1, type, ts: this.world.now };
    if (eventId !== undefined && eventId !== null) frame.event_id = eventId;
    if (payload !== undefined) frame.payload = payload;
    this.sent.push(frame);
    this.onmessage?.({ data: JSON.stringify(frame) });
  }

  private nextEvent(): number {
    this.eventId += 1;
    return this.eventId;
  }

  send(raw: string): void {
    let frame: any;
    try {
      frame = JSON.parse(raw);
    } catch {
      return;
    }
    if (frame.type === 'ping') {
      this.later(() => this.emit('pong', { ts: this.world.now }), 20);
      return;
    }
    if (frame.type === 'hello') {
      this.later(() => this.handleHello(frame.payload || {}), 80);
      return;
    }
    if (frame.type === 'claim.submit') {
      this.later(() => this.handleClaim(frame.payload || {}), 200);
      return;
    }
    if (frame.type === 'task.stop') {
      const task = this.world.tasks.find((t) => t.task_id === frame.payload?.task_id);
      if (task) {
        // 03 §7.1 / D9: stop only halts scheduling; in-flight items finish.
        task.status = 'cancelling';
        this.emit('task.state', this.taskStatePayload(task), this.nextEvent());
      }
      return;
    }
    if (frame.type === 'item.review') {
      this.later(() => this.handleReview(frame.payload || {}), 120);
      return;
    }
    if (frame.type === 'feedback.submit') return; // handled over REST
    this.emit('error', { code: 'E_VALIDATION', message: '未知消息类型' }, this.nextEvent());
  }

  /**
   * `task.state` as the server sends it (06 §3.3): `task_id` is the internal id
   * and `external_task_id` is the platform id the panel scopes on. Both are
   * present so the demo exercises the same shape as the live stream.
   */
  private taskStatePayload(task: { task_id: string; external_task_id?: string; status: string; progress: number; counts: TaskCounts }): Record<string, unknown> {
    return {
      task_id: task.task_id,
      external_task_id: task.external_task_id,
      status: task.status,
      progress: task.progress,
      counts: task.counts,
    };
  }

  private handleHello(p: any): void {
    const key = String(p.app_key || '');
    if (!key.startsWith('ak_live_')) {
      this.emit('error', { code: 'E_KEY_INVALID', message: 'app_key 无效或已禁用' });
      this.close(4001, 'invalid key');
      return;
    }
    const lastEventId = p.last_event_id || 0;
    // 06 §3.2: the replay window holds the last 1000 events.
    const truncated = lastEventId > 0 && lastEventId < Math.max(1, this.world.storedEventId - 1000);
    this.helloAck = {
      session_id: 's_demo_1',
      user_id: this.world.user.user_id,
      authority: this.world.user.authority,
      rigors: [...this.world.user.rigors],
      replay_truncated: truncated,
    };
    this.emit('hello_ack', this.helloAck, this.world.storedEventId || 1);
    this.eventId = Math.max(this.eventId, this.world.storedEventId || 1);

    // Task state is pushed right after the handshake so the workbench restores.
    const task = this.world.tasks[0];
    if (task) {
      this.later(() => {
        this.emit('task.state', this.taskStatePayload(task), this.nextEvent());
      }, 120);
    }
  }

  private handleClaim(p: any): void {
    const claims = p.claims || [];
    const source = p.source || 'page';
    if (!claims.length) {
      this.emit('error', { code: 'E_VALIDATION', message: 'claims 不能为空' }, this.nextEvent());
      return;
    }
    const claim = claims[0];
    const rigor = claim.rigor || this.world.user.preferences.default_rigor;
    if (rigor === 'lite' && this.world.user.authority !== 'cobuilder') {
      this.emit('error', { code: 'E_FORBIDDEN', message: '当前账号不可使用该档位', fact_id: claim.fact_id }, this.nextEvent());
      return;
    }

    let task = this.world.tasks.find((t) => t.external_task_id === claim.task_id);
    if (!task) {
      task = {
        task_id: `t_DEMO${claim.task_id}`, external_task_id: claim.task_id, source, status: 'running',
        rigor, total_items: 0, progress: 0,
        counts: { total: 0, queued: 0, verifying: 0, ready: 0, blocked: 0, failed: 0, submitted: 0, archived: 0 },
        created_at: this.world.now, updated_at: this.world.now,
      } as never;
      this.world.tasks.unshift(task);
    }

    const existing = this.world.itemDetail[`it_${claim.task_id}_${claim.fact_id}`];
    if (existing) {
      // 06 §3.3: an idempotent hit sends item.updated, never item.created.
      this.emit('item.updated', { item: existing }, this.nextEvent());
      return;
    }

    const item = {
      item_id: `it_${claim.task_id}_${claim.fact_id}`, task_id: claim.task_id, fact_id: claim.fact_id,
      status: 'queued', adoption_status: '', rewritten_claim: '', illusion: null, explanation: '',
      evidence_links: [], version: 1, claim_text: claim.text || '',
      row_seq: this.world.items.length + 1, state: 'processing',
    };
    this.world.itemDetail[item.item_id] = item;
    this.world.items.push(item as never);
    task.total_items = (task.total_items || 0) + 1;

    this.emit('item.created', { item }, this.nextEvent());

    // 03 §7.2 puts evidence marking between creation and review, so the demo
    // keeps that order rather than jumping straight to a result.
    const script = this.script || defaultProgress(item, this.world);
    for (const step of script) {
      this.later(() => {
        item.status = step.status;
        const st = userState(step.status);
        item.state = st ? st.key : 'processing';
        if (step.adoption_status !== undefined) item.adoption_status = step.adoption_status;
        if (step.rewritten_claim !== undefined) item.rewritten_claim = step.rewritten_claim;
        if (step.explanation !== undefined) item.explanation = step.explanation;
        if (step.illusion !== undefined) item.illusion = step.illusion as never;
        if (step.evidence_links !== undefined) item.evidence_links = step.evidence_links as never;
        item.version += 1;
        this.emit(step.type || 'item.updated', { item }, this.nextEvent());
        task!.counts = recount(this.world, task!);
        task!.progress = progressOf(task!);
        this.emit('task.state', this.taskStatePayload(task!), this.nextEvent());
      }, step.at);
    }
  }

  private handleReview(p: any): void {
    const item = this.world.itemDetail[p.item_id];
    if (!item) return;
    if (p.action === 'confirm') {
      item.status = 'confirmed';
      item.state = 'done';
    } else if (p.action === 'skip') {
      item.status = 'archived';
      item.state = 'archived';
    } else {
      item.status = 'editing';
      item.state = 'done';
    }
    item.version += 1;
    this.emit('item.updated', { item }, this.nextEvent());
    const task = this.world.tasks[0];
    if (task) {
      task.counts = recount(this.world, task);
      task.progress = progressOf(task);
      this.emit('task.state', this.taskStatePayload(task), this.nextEvent());
      if (task.counts.queued + task.counts.verifying + task.counts.ready + task.counts.blocked === 0) {
        task.status = 'completed';
        this.emit('task.done', {
          task_id: task.task_id,
          summary: { total: task.counts.total, failed: task.counts.failed, submitted: task.counts.submitted, archived: task.counts.archived },
        }, this.nextEvent());
      }
    }
  }

  close(code?: number, reason?: string): void {
    this.readyState = 3;
    this.timers.forEach((t) => clearTimeout(t));
    this.timers = [];
    this.closedByUser = true;
    this.onclose?.({ code: code || 1000, reason: reason || '' });
  }

  /** Demo control: drop the connection as if the network failed. */
  simulateDrop(): void {
    this.readyState = 3;
    this.timers.forEach((t) => clearTimeout(t));
    this.timers = [];
    this.onclose?.({ code: 1006, reason: 'simulated drop' });
  }
}

export function connect(world: DemoWorld, options?: SocketOptions): MockWebSocket {
  return new MockWebSocket(world, options);
}

export { BACKOFF_MS };
