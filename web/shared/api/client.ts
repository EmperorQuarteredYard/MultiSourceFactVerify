// 请求层：模式切换（演示 / 真实）、base URL、refresh、幂等键、WS 工厂都在这里（04 §9）。
// 组件里不得另写 fetch。
import type { ApiBody, ApiData } from '../types/contracts';
import { ApiError, LOCAL_MESSAGES } from './errors';
import { createSessionStore, type SessionStore } from './session';

export type Mode = 'demo' | 'live';

export interface Envelope<T = unknown> {
  code: string;
  message: string;
  data: T | null;
  trace_id?: string;
  detail?: string;
}

export interface DemoRequest {
  method: string;
  path: string;
  query: Record<string, string>;
  headers: Record<string, string>;
  body: unknown;
}

export interface DemoResponse {
  status: number;
  body: Envelope;
}

export type DemoAdapter = (req: DemoRequest) => Promise<DemoResponse> | DemoResponse;

export type QueryValue = string | number | boolean | Array<string | number> | undefined | null;

export interface ClientConfig {
  mode: Mode;
  baseUrl: string;
  session?: SessionStore;
  fetchImpl?: FetchLike;
  demo?: DemoAdapter;
  /** 拓展端用：每次请求取当前 API Key（X-Api-Key）。 */
  apiKey?: () => string | null;
  onSessionExpired?: () => void;
}

export type FetchLike = (input: string, init?: RequestInit) => Promise<Response>;

export type CallOptions<K extends keyof ApiData> = {
  /** 路径模板里的 `:param` 取值。 */
  params?: Record<string, string>;
  query?: Record<string, QueryValue>;
  /** 只有契约里登记过请求体的接口才允许传。 */
  body?: K extends keyof ApiBody ? ApiBody[K] : unknown;
  /** 文档 §4 列出的必填幂等接口传 true。 */
  idempotent?: boolean;
  auth?: 'jwt' | 'key' | 'none';
  signal?: AbortSignal;
};

function viteEnv(): Record<string, string | boolean | undefined> {
  const meta = import.meta as ImportMeta & { env?: Record<string, string | boolean | undefined> };
  return meta.env ?? {};
}

/** 构建期默认模式：`VITE_API_MODE` 显式覆盖；生产构建默认 live，开发 / 测试默认 demo（D28）。 */
export function defaultClientMode(): Mode {
  const env = viteEnv();
  if (env.VITE_API_MODE === 'live') return 'live';
  if (env.VITE_API_MODE === 'demo') return 'demo';
  return env.PROD ? 'live' : 'demo';
}

/** 解析 `?api=live|demo&apiBase=...`；缺省按构建环境（04 §9、D28）。 */
export function resolveClientConfig(
  search: string,
  origin = '',
  defaultMode: Mode = defaultClientMode(),
): { mode: Mode; baseUrl: string } {
  const q = new URLSearchParams(search.startsWith('?') ? search.slice(1) : search);
  const api = q.get('api');
  const mode: Mode = api === 'live' ? 'live' : api === 'demo' ? 'demo' : defaultMode;
  const envBase = viteEnv().VITE_API_BASE;
  const raw = q.get('apiBase') ?? (mode === 'live' ? (typeof envBase === 'string' && envBase ? envBase : origin) : '');
  return { mode, baseUrl: raw.replace(/\/+$/, '') };
}

export function buildQuery(query?: Record<string, QueryValue>): string {
  if (!query) return '';
  const usp = new URLSearchParams();
  for (const [key, value] of Object.entries(query)) {
    if (value === undefined || value === null || value === '') continue;
    if (Array.isArray(value)) {
      if (value.length) usp.set(key, value.join(','));
    } else {
      usp.set(key, String(value));
    }
  }
  const s = usp.toString();
  return s ? `?${s}` : '';
}

export function newIdempotencyKey(): string {
  const c = globalThis.crypto as Crypto | undefined;
  if (c && typeof c.randomUUID === 'function') return c.randomUUID();
  return `idem-${Date.now().toString(36)}-${Math.random().toString(36).slice(2, 10)}`;
}

function splitKey(key: string): [string, string] {
  const i = key.indexOf(' ');
  return [key.slice(0, i), key.slice(i + 1)];
}

export interface Client {
  readonly mode: Mode;
  readonly baseUrl: string;
  readonly session: SessionStore;
  /** 按契约 key 调用：`"GET /api/v1/me"`。 */
  call<K extends keyof ApiData>(key: K, opts?: CallOptions<K>): Promise<ApiData[K]>;
  /** 尚无契约样本的接口（会带一个显式类型参数）。 */
  raw<T>(method: string, path: string, opts?: Omit<CallOptions<keyof ApiData>, 'body'> & { body?: unknown }): Promise<T>;
  /** 打开事件通道（真实模式）；演示模式返回内存桩。 */
  openSocket(path?: string): SocketLike;
}

export interface SocketLike {
  readonly readyState: number;
  send(data: string): void;
  close(): void;
  onopen: ((ev: unknown) => void) | null;
  onmessage: ((ev: { data: string }) => void) | null;
  onclose: ((ev: unknown) => void) | null;
  onerror: ((ev: unknown) => void) | null;
}

export function createClient(config: ClientConfig): Client {
  const session = config.session ?? createSessionStore();
  const fetchImpl: FetchLike = config.fetchImpl ?? ((input, init) => fetch(input, init));
  let refreshing: Promise<void> | null = null;

  interface Sent {
    status: number;
    body: Envelope;
  }

  async function send(
    method: string,
    template: string,
    opts: { params?: Record<string, string>; query?: Record<string, QueryValue>; body?: unknown; idempotent?: boolean; auth?: 'jwt' | 'key' | 'none'; signal?: AbortSignal },
  ): Promise<Sent> {
    const path = fillParams(template, opts.params);
    if (config.mode === 'demo') {
      if (!config.demo) throw new ApiError({ code: LOCAL_MESSAGES.E_UNKNOWN, message: '演示适配器未装配', status: 0 });
      const res = await config.demo({
        method,
        path,
        query: flattenQuery(opts.query),
        headers: {},
        body: opts.body ?? null,
      });
      return { status: res.status, body: res.body };
    }

    const url = `${config.baseUrl}${path}${buildQuery(opts.query)}`;
    const headers: Record<string, string> = {};
    if (method !== 'GET') headers['Content-Type'] = 'application/json; charset=utf-8';
    const auth = opts.auth ?? 'jwt';
    if (auth === 'jwt' && session.get().accessToken) {
      headers.Authorization = `Bearer ${session.get().accessToken}`;
    }
    if (auth === 'key') {
      const key = config.apiKey?.() ?? null;
      if (!key) throw new ApiError({ code: 'E_KEY_INVALID', message: '请先填入应用 key', status: 401 });
      headers['X-Api-Key'] = key;
    }
    if (opts.idempotent) headers['Idempotency-Key'] = newIdempotencyKey();

    let response: Response;
    try {
      response = await fetchImpl(url, {
        method,
        headers,
        body: opts.body === undefined ? undefined : JSON.stringify(opts.body),
        signal: opts.signal,
        credentials: 'omit',
      });
    } catch (err) {
      const aborted = err instanceof Error && err.name === 'AbortError';
      throw new ApiError({
        code: aborted ? 'E_TIMEOUT' : 'E_NETWORK',
        message: aborted ? LOCAL_MESSAGES.E_TIMEOUT : LOCAL_MESSAGES.E_NETWORK,
        status: 0,
      });
    }

    let body: Envelope;
    try {
      body = (await response.json()) as Envelope;
    } catch {
      throw new ApiError({ code: 'E_INTERNAL', message: LOCAL_MESSAGES.E_UNKNOWN, status: response.status });
    }
    return { status: response.status, body };
  }

  async function refreshSession(): Promise<void> {
    const token = session.get().refreshToken;
    if (!token) throw new ApiError({ code: 'E_UNAUTHORIZED', message: '登录状态已失效，请重新登录', status: 401 });
    const sent = await send('POST', '/api/v1/auth/refresh', { body: { refresh_token: token }, auth: 'none' });
    if (sent.body.code !== 'OK') {
      session.clear();
      config.onSessionExpired?.();
      throw new ApiError({
        code: sent.body.code,
        message: sent.body.message || '登录状态已失效，请重新登录',
        status: sent.status,
      });
    }
    const data = sent.body.data as { access_token?: string; refresh_token?: string } | null;
    session.setAuth({ accessToken: data?.access_token ?? null, refreshToken: data?.refresh_token ?? null });
  }

  async function execute(
    method: string,
    template: string,
    opts: { params?: Record<string, string>; query?: Record<string, QueryValue>; body?: unknown; idempotent?: boolean; auth?: 'jwt' | 'key' | 'none'; signal?: AbortSignal },
  ): Promise<unknown> {
    const auth = opts.auth ?? 'jwt';
    let sent = await send(method, template, opts);

    if (sent.status === 401 && auth === 'jwt' && session.get().refreshToken && template !== '/api/v1/auth/refresh') {
      refreshing ??= refreshSession().finally(() => {
        refreshing = null;
      });
      await refreshing;
      sent = await send(method, template, opts);
    }

    if (sent.body.code !== 'OK') {
      throw new ApiError({
        code: sent.body.code,
        message: sent.body.message,
        status: sent.status,
        data: sent.body.data,
        traceId: sent.body.trace_id,
        detail: sent.body.detail,
      });
    }
    return sent.body.data;
  }

  return {
    mode: config.mode,
    baseUrl: config.baseUrl,
    session,
    async call(key, opts) {
      const [method, template] = splitKey(key as string);
      const data = await execute(method, template, (opts ?? {}) as never);
      return data as ApiData[typeof key];
    },
    async raw<T>(method: string, path: string, opts?: Omit<CallOptions<keyof ApiData>, 'body'> & { body?: unknown }) {
      return (await execute(method, path, (opts ?? {}) as never)) as T;
    },
    openSocket(path = '/ws') {
      if (config.mode === 'demo') return createDemoSocket();
      const base = config.baseUrl || (globalThis.location ? globalThis.location.origin : '');
      const url = `${base.replace(/^http/, 'ws')}${path}`;
      return new WebSocket(url) as unknown as SocketLike;
    },
  };
}

function fillParams(template: string, params?: Record<string, string>): string {
  return template.replace(/:([A-Za-z_][A-Za-z0-9_]*)/g, (_, name: string) => {
    const value = params?.[name];
    if (value === undefined) throw new Error(`缺少路径参数 :${name}（${template}）`);
    return encodeURIComponent(value);
  });
}

function flattenQuery(query?: Record<string, QueryValue>): Record<string, string> {
  const out: Record<string, string> = {};
  for (const [key, value] of Object.entries(query ?? {})) {
    if (value === undefined || value === null || value === '') continue;
    out[key] = Array.isArray(value) ? value.join(',') : String(value);
  }
  return out;
}

/** 演示模式的假 socket：只保证接口形状，页面不依赖它推进状态。 */
class DemoSocket implements SocketLike {
  readyState = 1;
  onopen: ((ev: unknown) => void) | null = null;
  onmessage: ((ev: { data: string }) => void) | null = null;
  onclose: ((ev: unknown) => void) | null = null;
  onerror: ((ev: unknown) => void) | null = null;

  send(data: string) {
    const msg = safeParse(data) as { type?: string } | null;
    if (msg?.type !== 'hello') return;
    const reply = JSON.stringify({
      type: 'hello_ack',
      user_id: 'u_demo',
      authority: 'cobuilder',
      rigors: ['full', 'norm', 'lite'],
      replay_truncated: false,
      selectors_version: 1,
    });
    queueMicrotask(() => this.onmessage?.({ data: reply }));
  }

  close() {
    this.readyState = 3;
    this.onclose?.(new Event('close'));
  }
}

function createDemoSocket(): SocketLike {
  return new DemoSocket();
}

function safeParse(text: string): unknown {
  try {
    return JSON.parse(text);
  } catch {
    return null;
  }
}
