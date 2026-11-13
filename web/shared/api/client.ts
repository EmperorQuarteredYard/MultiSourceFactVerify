/**
 * The single request layer for all three front-ends (ADR-045, ALPHA-PLAN H-1–H-4).
 *
 * What lives here and nowhere else:
 *   - the mode (demo / live) and the base URL,
 *   - the bearer token and the one automatic refresh-then-retry on 401,
 *   - `Idempotency-Key` for the writes 06 §1 requires it on,
 *   - one error shape, so components catch the same object in both modes,
 *   - the WebSocket factory the side panel needs.
 *
 * Components never call `fetch`; they call `client.request(...)`.
 */
import { ApiError, type ApiErrorBody } from './errors';
import type { RequestOptions, Session, Store, Transport, TransportRequest } from './transport';

const DEFAULT_BASE = 'http://127.0.0.1:18080';
export const DEMO = 'demo';
export const LIVE = 'live';
export type Mode = typeof DEMO | typeof LIVE;

/** Writes that 06 §1 marks as requiring an Idempotency-Key. */
const IDEMPOTENT_PATHS: RegExp[] = [
  /^\/tasks$/,
  /^\/upload\/xlsx$/,
  /^\/feedback$/,
  /^\/items\/[^/]+\/retry$/,
  /^\/items\/[^/]+\/recheck$/,
  /^\/credits\/recharge$/,
];

const WRITE_METHODS = new Set(['POST', 'PATCH', 'PUT', 'DELETE']);

export function normalizeBase(url: string | undefined): string {
  const base = String(url || '').trim().replace(/\/+$/, '');
  if (!base) return `${DEFAULT_BASE}/api/v1`;
  return /\/api\/v1$/i.test(base) ? base : `${base}/api/v1`;
}

/** The origin half of a base, i.e. what `/admin/v1/...` hangs off. */
function originOf(url: string | undefined): string {
  return normalizeBase(url).replace(/\/api\/v1$/i, '');
}

export function needsIdempotencyKey(method: string, path: string): boolean {
  if (!WRITE_METHODS.has(String(method || 'GET').toUpperCase())) return false;
  const bare = String(path).split('?')[0];
  return IDEMPOTENT_PATHS.some((re) => re.test(bare));
}

export function uuid(): string {
  const c = globalThis.crypto;
  if (c && typeof c.randomUUID === 'function') {
    try {
      return c.randomUUID();
    } catch {
      // insecure context (file://): fall through to getRandomValues
    }
  }
  if (c && typeof c.getRandomValues === 'function') {
    const b = new Uint8Array(16);
    c.getRandomValues(b);
    b[6] = (b[6] & 0x0f) | 0x40;
    b[8] = (b[8] & 0x3f) | 0x80;
    const hex = Array.from(b, (x) => (x + 0x100).toString(16).slice(1));
    return `${hex.slice(0, 4).join('')}-${hex.slice(4, 6).join('')}-${hex.slice(6, 8).join('')}-${hex
      .slice(8, 10)
      .join('')}-${hex.slice(10, 16).join('')}`;
  }
  return `idem-${Date.now().toString(36)}-${Math.random().toString(36).slice(2, 10)}`;
}

function queryParams(): URLSearchParams {
  if (typeof location === 'undefined') return new URLSearchParams('');
  return new URLSearchParams(location.search || '');
}

export interface ClientConfig {
  mode?: Mode;
  baseUrl?: string;
  /** The demo adapter. Required in demo mode. */
  mock?: Transport;
  session?: Store<unknown>;
}

/** What `configure()` returns: the resolved settings, not the input shape. */
export interface ResolvedConfig extends Required<Omit<ClientConfig, 'mock' | 'session'>> {
  live: boolean;
  origin: string;
  wsUrl: string;
}

export interface Client {
  readonly mode: Mode;
  readonly live: boolean;
  readonly baseUrl: string;
  readonly origin: string;
  readonly wsUrl: string;
  configure(next: ClientConfig): ResolvedConfig;
  request<T = unknown>(method: string, path: string, body?: unknown, options?: RequestOptions): Promise<T>;
  token(): string | null;
  refreshToken(): string | null;
  clearSession(): void;
  refresh(): Promise<Session>;
  /** Same client, different session store (tests, screens acting as two users). */
  scoped(store: Store<unknown>): ScopedClient;
}

export interface ScopedClient
  extends Pick<Client, 'token' | 'refreshToken' | 'clearSession' | 'refresh' | 'request'> {}

/**
 * Resolve the initial mode without caller involvement: `<body data-msfv-mode>`
 * pins it, `?api=` overrides the default, and demo is the default so opening a
 * built page from disk never depends on a running server.
 */
function detectMode(): Mode {
  try {
    if (typeof document !== 'undefined' && document.body) {
      const pinned = document.body.getAttribute('data-msfv-mode');
      if (pinned === LIVE || pinned === DEMO) return pinned;
    }
    const q = queryParams();
    if (q.get('api') === LIVE) return LIVE;
    if (q.get('api') === DEMO) return DEMO;
  } catch {
    // no location in a test harness
  }
  return DEMO;
}

function detectedBase(): string {
  try {
    const fromQuery = queryParams().get('apiBase');
    if (fromQuery) return normalizeBase(fromQuery);
  } catch {
    // ignore
  }
  return DEFAULT_BASE;
}

export interface ClientDeps {
  /** Injectable for tests: replaces the ambient fetch. */
  fetchImpl?: typeof fetch;
  /** Injectable for tests: replaces the ambient WebSocket constructor. */
  webSocketImpl?: typeof WebSocket;
}

export function createClient(opts: { live: Transport; mock: Transport; session?: Store<unknown>; deps?: ClientDeps }): Client {
  const state = {
    mode: detectMode() as Mode,
    baseUrl: detectedBase(),
    live: opts.live,
    mock: opts.mock,
    session: opts.session ?? null,
    fetchImpl: opts.deps?.fetchImpl,
  };

  const sessionOf = (store?: Store<unknown> | null): Session | null =>
    ((store ?? state.session)?.get('session') as Session | undefined) || null;
  const tokenOf = (store?: Store<unknown> | null): string | null => sessionOf(store)?.access_token ?? null;
  const refreshTokenOf = (store?: Store<unknown> | null): string | null =>
    sessionOf(store)?.refresh_token ?? null;

  function clearSessionOf(store?: Store<unknown> | null): void {
    const bound = store ?? state.session;
    if (!bound) return;
    bound.remove('session');
    bound.remove('me');
  }

  const originBase = (): string => originOf(state.baseUrl);

  function config(): ResolvedConfig {
    return {
      mode: state.mode,
      live: state.mode === LIVE,
      baseUrl: normalizeBase(state.baseUrl),
      origin: originBase(),
      wsUrl: `${originBase().replace(/^http/i, 'ws')}/api/v1/ws`,
    };
  }

  function buildHeaders(method: string, path: string, options: RequestOptions, store: Store<unknown> | null): Record<string, string> {
    const headers: Record<string, string> = { 'Content-Type': 'application/json', ...(options.headers || {}) };
    const tok = tokenOf(store);
    if (tok) headers.Authorization = `Bearer ${tok}`;
    if (options.apiKey) headers['X-Api-Key'] = options.apiKey;
    if (needsIdempotencyKey(method, path) && !headers['Idempotency-Key']) {
      headers['Idempotency-Key'] = options.idempotencyKey || uuid();
    }
    return headers;
  }

  async function refreshWith(store: Store<unknown> | null): Promise<Session> {
    const bound = store ?? state.session;
    // One exchange per session: the server retires the old refresh token on
    // first use, so two concurrent 401s would make the second fail.
    const pending = (bound as unknown as { __refresh?: Promise<Session> })?.__refresh;
    if (pending) return pending;
    const rt = refreshTokenOf(bound);
    if (!rt) throw new ApiError(401, { code: 'E_UNAUTHORIZED', message: '登录已过期，请重新登录' });

    const p = requestAs(bound, 'POST', '/auth/refresh', { refresh_token: rt }, { skipRefresh: true })
      .then((res) => {
        bound?.set('session', res as never);
        if (bound) (bound as unknown as { __refresh?: Promise<Session> }).__refresh = undefined;
        return res as Session;
      })
      .catch((err) => {
        clearSessionOf(bound);
        if (bound) (bound as unknown as { __refresh?: Promise<Session> }).__refresh = undefined;
        throw err;
      });
    if (bound) (bound as unknown as { __refresh?: Promise<Session> }).__refresh = p;
    return p;
  }

  async function sendLive(req: TransportRequest): Promise<unknown> {
    return state.live.send(req);
  }

  function requestAs(
    store: Store<unknown> | null,
    method: string,
    path: string,
    body?: unknown,
    options: RequestOptions = {},
  ): Promise<unknown> {
    const methodU = String(method || 'GET').toUpperCase();
    const fullPath = String(path).charAt(0) === '/' ? path : `/${path}`;
    const useDemo =
      options.forceDemo || (!options.forceLive && (options.forceDemo !== false && state.mode === DEMO));

    const headers = buildHeaders(methodU, fullPath, options, store);
    if (useDemo) {
      return state.mock.send({ method: methodU, path: fullPath, body, headers, timeoutMs: options.timeoutMs || 30000 });
    }

    const isAuth = /^\/auth\//.test(fullPath);
    return sendLive({ method: methodU, path: fullPath, body, headers, timeoutMs: options.timeoutMs || 30000 }).then(
      (res) => res,
      (err: unknown) => {
        const e = err as ApiError;
        if (e?.status === 401 && !isAuth && !options.skipRefresh && !options.retried && refreshTokenOf(store)) {
          return refreshWith(store).then(() =>
            requestAs(store, methodU, fullPath, body, { ...options, retried: true }),
          );
        }
        if (e?.status === 401 && !isAuth) clearSessionOf(store);
        throw err;
      },
    );
  }

  const client: Client = {
    get mode() {
      return state.mode;
    },
    get live() {
      return state.mode === LIVE;
    },
    get baseUrl() {
      return normalizeBase(state.baseUrl);
    },
    get origin() {
      return originBase();
    },
    get wsUrl() {
      return config().wsUrl;
    },
    configure(next) {
      if (next.mode === LIVE || next.mode === DEMO) state.mode = next.mode;
      if (next.baseUrl) state.baseUrl = normalizeBase(next.baseUrl);
      if (next.mock) state.mock = next.mock;
      if (next.session) state.session = next.session;
      return config();
    },
    request<T>(method: string, path: string, body?: unknown, options?: RequestOptions) {
      return requestAs(state.session, method, path, body, options) as Promise<T>;
    },
    token: () => tokenOf(state.session),
    refreshToken: () => refreshTokenOf(state.session),
    clearSession: () => clearSessionOf(state.session),
    refresh: () => refreshWith(state.session),
    scoped(store) {
      return {
        token: () => tokenOf(store),
        refreshToken: () => refreshTokenOf(store),
        clearSession: () => clearSessionOf(store),
        refresh: () => refreshWith(store),
        request: <T>(method: string, path: string, body?: unknown, options?: RequestOptions) =>
          requestAs(store, method, path, body, options) as Promise<T>,
      };
    },
  };
  return client;
}

export { ApiError };
export type { ApiErrorBody };

// ---- WebSocket factory (H-3) --------------------------------------------

import type { SocketLike } from '../mock/socket';

export interface SocketDeps {
  /** Demo adapter: returns the scripted in-page socket. */
  mockSocket?: (options: { script?: unknown }) => SocketLike;
  /** Test/injected constructor; defaults to the ambient WebSocket. */
  webSocketImpl?: new (url: string) => SocketLike;
}

/**
 * openSocket(cfg) returns the same surface the side panel uses: the scripted
 * mock socket in demo mode, a real `WebSocket` in live mode.
 */
export function openSocket(
  cfg: { mode: Mode; wsUrl: string; script?: unknown },
  deps: SocketDeps,
): SocketLike {
  if (cfg.mode === DEMO) {
    if (!deps.mockSocket) throw new Error('演示 WebSocket 未装配');
    return deps.mockSocket({ script: cfg.script });
  }
  const Ctor = deps.webSocketImpl ?? (globalThis.WebSocket as unknown as new (url: string) => SocketLike);
  if (typeof Ctor !== 'function') throw new Error('当前环境没有 WebSocket');
  return new Ctor(cfg.wsUrl);
}
