/**
 * Demo transport: wraps the in-page router as a Transport (ADR-045).
 *
 * Everything stays in memory. The route is answered synchronously and returned
 * after a short delay, so the UI exercises the same loading states it will show
 * against the real backend.
 */
import { ApiError, type ApiErrorBody } from '../api/errors';
import type { Transport, TransportRequest } from '../api/transport';
import { createMockWorld, route } from './router';
import type { DemoWorld } from './world';

export interface MockOptions {
  world?: DemoWorld;
  /** Simulated round-trip, so spinners and skeletons are visible. */
  latencyMs?: number;
  /** Receives `METHOD /path → status` for the demo log panel. */
  log?: (line: string) => void;
}

export function createMockTransport(opts: MockOptions = {}): Transport & { world: DemoWorld } {
  const world = opts.world ?? createMockWorld();
  const latency = opts.latencyMs ?? 120;

  return {
    world,
    async send(req: TransportRequest) {
      const parsed = new URL(req.path, 'http://demo.local');
      const res = route(world, req.method, parsed.pathname, parsed.searchParams, req.headers, req.body);
      opts.log?.(`${req.method} ${parsed.pathname} → ${res.status}`);
      if (latency > 0) await new Promise((r) => setTimeout(r, latency));
      if (!res.ok) throw new ApiError(res.status, res.body as ApiErrorBody);
      return res.body;
    },
  };
}
