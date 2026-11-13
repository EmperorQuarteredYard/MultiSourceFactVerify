/**
 * Pluggable transport (ADR-045).
 *
 * The request layer owns mode, base URL, tokens and the idempotency rule; what
 * answers a call is one of these adapters. A component never knows which one is
 * installed, so the demo and the real backend stay interchangeable.
 *
 *   live.ts   real `fetch` to cmd/api
 *   mock.ts   in-page demo world, derived from the contract samples
 */
import type { ApiErrorBody } from './errors';

export interface RequestOptions {
  /** Extension traffic authenticates with a key instead of a bearer token. */
  apiKey?: string;
  headers?: Record<string, string>;
  /** 06 §1: writes on the listed paths must carry a key. */
  idempotencyKey?: string;
  timeoutMs?: number;
  /** Skip the one automatic refresh-and-retry (used by the refresh call itself). */
  skipRefresh?: boolean;
  /** Internal: marks the retried call so a second 401 does not loop. */
  retried?: boolean;
  /** Force one adapter regardless of the configured mode (tests, debug screens). */
  forceDemo?: boolean;
  forceLive?: boolean;
}

export interface TransportRequest {
  method: string;
  /** Path relative to the API root, e.g. `/tasks?limit=50`. */
  path: string;
  body?: unknown;
  headers: Record<string, string>;
  timeoutMs: number;
}

export interface Transport {
  /** Answers a request or rejects with ApiError. */
  send(req: TransportRequest): Promise<unknown>;
}

/** Shape the mock adapter returns, mirroring what a `fetch` answer would be. */
export interface MockResult {
  ok: boolean;
  status: number;
  body: unknown;
}

export type MockRoute = (
  method: string,
  path: string,
  query: URLSearchParams,
  headers: Record<string, string>,
  body: unknown,
) => MockResult;

// ---- Token store ---------------------------------------------------------

export interface Session {
  access_token: string;
  refresh_token: string;
  expires_in?: number;
  user_id?: string;
}

/**
 * A tiny observable store. Pages get one per app; tests create their own so two
 * clients can hold different sessions at once.
 */
export interface Store<T> {
  get(key: string, fallback?: T): T;
  set(key: string, value: T): void;
  remove(key: string): void;
  subscribe(listener: () => void): () => void;
}

export function createStore(initial: Record<string, unknown> = {}): Store<never> {
  const data: Record<string, unknown> = { ...initial };
  const listeners = new Set<() => void>();
  const notify = () => listeners.forEach((l) => l());
  return {
    get(key, fallback) {
      return (key in data ? data[key] : fallback) as never;
    },
    set(key, value) {
      data[key] = value;
      notify();
    },
    remove(key) {
      delete data[key];
      notify();
    },
    subscribe(listener) {
      listeners.add(listener);
      return () => listeners.delete(listener);
    },
  };
}

export type { ApiErrorBody };
