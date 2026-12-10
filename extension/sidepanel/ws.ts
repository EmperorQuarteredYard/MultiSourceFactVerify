// sidepanel 持有的 WS 客户端：hello / 心跳 / 退避重连 / 游标（03 §5.5、06/05 §11）。
import { makeHello, nextReconnectDelay } from '../src/loop-core.js';

export type WsStatus = 'idle' | 'connecting' | 'online' | 'offline' | 'unauthorized';

export interface WsClientOptions {
  url: string;
  appKey: string;
  clientVersion?: string;
  cursorKey?: string;
  storage?: Storage | null;
  onStatus?: (status: WsStatus) => void;
  onMessage?: (msg: any) => void;
  demo?: boolean;
}

const HEARTBEAT_MS = 30_000;

export class WsClient {
  private socket: WebSocket | null = null;
  private attempt = 0;
  private pingTimer: ReturnType<typeof setInterval> | null = null;
  private missedPongs = 0;
  private closedByUser = false;
  private status: WsStatus = 'idle';
  private readonly storage: Storage | null;

  constructor(private options: WsClientOptions) {
    this.storage = options.storage ?? safeSessionStorage();
  }

  getStatus() {
    return this.status;
  }

  lastEventId(): number {
    const key = this.options.cursorKey;
    if (!key || !this.storage) return 0;
    return Number(this.storage.getItem(key)) || 0;
  }

  private saveEventId(id: number) {
    const key = this.options.cursorKey;
    if (!key || !this.storage || !id) return;
    try {
      this.storage.setItem(key, String(id));
    } catch {
      /* ignore */
    }
  }

  private setStatus(status: WsStatus) {
    this.status = status;
    this.options.onStatus?.(status);
  }

  connect() {
    this.closedByUser = false;
    if (this.options.demo) {
      this.setStatus('online');
      this.options.onMessage?.({ v: 1, type: 'hello_ack', payload: { user_id: 'u_demo', authority: 'cobuilder', rigors: ['full', 'norm', 'lite'], selectors_version: 5 } });
      return;
    }
    if (!this.options.appKey) {
      this.setStatus('unauthorized');
      return;
    }
    this.setStatus('connecting');
    try {
      this.socket = new WebSocket(this.options.url);
    } catch {
      this.scheduleReconnect();
      return;
    }
    this.socket.onopen = () => {
      this.attempt = 0;
      this.missedPongs = 0;
      this.socket?.send(JSON.stringify(makeHello({ appKey: this.options.appKey, lastEventId: this.lastEventId() })));
      this.setStatus('online');
      this.startHeartbeat();
    };
    this.socket.onmessage = (ev) => {
      let msg: any;
      try {
        msg = JSON.parse(String(ev.data));
      } catch {
        return;
      }
      if (msg?.type === 'pong') this.missedPongs = 0;
      if (msg?.event_id) this.saveEventId(Number(msg.event_id));
      if (msg?.type === 'error' && msg?.payload?.code === 'E_KEY_INVALID') {
        this.setStatus('unauthorized');
        this.stopHeartbeat();
        this.socket?.close();
        this.closedByUser = true;
        return;
      }
      this.options.onMessage?.(msg);
    };
    this.socket.onclose = () => {
      this.stopHeartbeat();
      if (!this.closedByUser) this.scheduleReconnect();
    };
    this.socket.onerror = () => {
      this.socket?.close();
    };
  }

  private scheduleReconnect() {
    this.setStatus('offline');
    const delay = nextReconnectDelay(this.attempt);
    this.attempt += 1;
    setTimeout(() => {
      if (!this.closedByUser) this.connect();
    }, delay);
  }

  private startHeartbeat() {
    this.stopHeartbeat();
    this.pingTimer = setInterval(() => {
      if (this.missedPongs >= 2) {
        this.socket?.close();
        return;
      }
      this.missedPongs += 1;
      this.send('ping', { ts: new Date().toISOString() });
    }, HEARTBEAT_MS);
  }

  private stopHeartbeat() {
    if (this.pingTimer) clearInterval(this.pingTimer);
    this.pingTimer = null;
  }

  send(type: string, payload: Record<string, unknown>) {
    if (this.options.demo) {
      this.demoReply(type, payload);
      return;
    }
    if (!this.socket || this.socket.readyState !== WebSocket.OPEN) {
      throw new Error('长连接未就绪');
    }
    this.socket.send(JSON.stringify({ v: 1, type, payload }));
  }

  /** 演示模式：本地回放最小事件集，便于无后端预览工作台。 */
  private demoReply(type: string, payload: Record<string, unknown>) {
    if (type !== 'task.submit') return;
    const task = (payload.annotation_tasks as Array<Record<string, unknown>>)?.[0] ?? {};
    setTimeout(() => {
      this.options.onMessage?.({
        v: 1,
        type: 'task.created',
        event_id: Date.now(),
        payload: {
          task: {
            task_id: `at_demo_${task.fact_id ?? 'N0021'}`,
            batch_id: task.batch_id ?? 'batch38',
            fact_id: task.fact_id,
            row_seq: 1,
            task_text: task.task_text,
            status: 'confirm_queued',
            stage: 'confirm',
            adoption_status: 'rewrite',
            rewritten_claim: '公司于 1999 年成立于深圳，2001 年设立分公司。',
            explanation: '官网记载成立于 1999 年。',
            evidence_links: [
              { content_id: 'ct_1_01', link: 'https://example.gov.cn/about', raw_key_text: ['1999'], authority: true, feedback: 'unreviewed' },
              { content_id: 'ct_1_02', link: 'https://news.example.com/a', raw_key_text: ['2001'], authority: false, feedback: 'unreviewed' },
            ],
            attempt: 0,
            version: 1,
          },
        },
      });
      this.options.onMessage?.({
        v: 1,
        type: 'batch.state',
        event_id: Date.now(),
        payload: { batch_id: task.batch_id ?? 'batch38', stage: 'running', progress: 0.25, counts: { total: 4, verify: 1, confirm: 1, finish: 1, ignore: 0, blocked: 0, failed: 1 } },
      });
    }, 150);
  }

  close() {
    this.closedByUser = true;
    this.stopHeartbeat();
    this.socket?.close();
    this.socket = null;
    this.setStatus('idle');
  }
}

function safeSessionStorage(): Storage | null {
  try {
    return globalThis.sessionStorage ?? null;
  } catch {
    return null;
  }
}
