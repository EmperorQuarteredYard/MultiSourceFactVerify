/**
 * Live transport: a real `fetch` against cmd/api (ADR-045).
 *
 * It only moves bytes and maps failures onto ApiError; mode, tokens and the
 * idempotency header are decided by `client.ts`, which built the request.
 */
import { ApiError, type ApiErrorBody } from './errors';
import type { Transport, TransportRequest } from './transport';

export interface LiveOptions {
  baseUrl: () => string;
  fetchImpl?: () => typeof fetch | undefined;
}

export function createLiveTransport(opts: LiveOptions): Transport {
  function resolve(path: string): string {
    const base = opts.baseUrl();
    if (/^\/admin\/v1\//.test(path)) return base.replace(/\/api\/v1$/i, '') + path;
    return base + path;
  }

  return {
    async send(req: TransportRequest) {
      const fetchImpl = opts.fetchImpl?.() ?? globalThis.fetch;
      if (typeof fetchImpl !== 'function') {
        throw new ApiError(0, { code: 'E_NO_FETCH', message: '当前环境没有 fetch' });
      }
      const url = resolve(req.path);
      const init: RequestInit = { method: req.method, headers: req.headers };
      if (req.body !== undefined) init.body = JSON.stringify(req.body);

      // Fail fast instead of hanging when nothing is listening on the base.
      const controller = typeof AbortController === 'function' ? new AbortController() : null;
      let timer: ReturnType<typeof setTimeout> | undefined;
      if (controller) {
        init.signal = controller.signal;
        timer = setTimeout(() => controller.abort(), req.timeoutMs);
      }

      let res: Response;
      try {
        res = await fetchImpl(url, init);
      } catch (err) {
        const detail = err instanceof Error ? err.message : '网络错误';
        throw new ApiError(0, { code: 'E_NETWORK', message: `无法连接服务端（${url}）：${detail}` });
      } finally {
        if (timer) clearTimeout(timer);
      }

      const text = await res.text();
      let data: unknown = null;
      if (text) {
        try {
          data = JSON.parse(text);
        } catch {
          data = { message: text };
        }
      }
      if (res.ok) return data;
      throw new ApiError(res.status, (data as ApiErrorBody) || null);
    },
  };
}
