/**
 * Error shape shared by every request, in both modes.
 *
 * A component catches exactly one object whether the answer came from the real
 * API or from the demo adapter, so error handling never branches on mode.
 * Field names follow 06 §1: `code`, `message`, `trace_id`, plus `scope` on the
 * retry-limit errors (09 §3.2).
 */
export interface ApiErrorBody {
  code: string;
  message: string;
  trace_id?: string;
  scope?: 'item' | 'user' | string;
  [key: string]: unknown;
}

export class ApiError extends Error {
  readonly code: string;
  readonly status: number;
  readonly body: ApiErrorBody | null;
  readonly traceId?: string;

  constructor(status: number, body: ApiErrorBody | null, fallback?: string) {
    super(body?.message || fallback || `HTTP ${status}`);
    this.name = 'ApiError';
    this.code = body?.code || 'E_HTTP';
    this.status = status;
    this.body = body;
    this.traceId = body?.trace_id;
  }

  /** Errors the user can act on keep their business code (B2 / ADR-032). */
  get isUserActionable(): boolean {
    return this.code !== 'E_INTERNAL' && this.status !== 0;
  }
}

export function isApiError(e: unknown): e is ApiError {
  return e instanceof ApiError;
}
