// 前端装配：模式解析 + 会话 + 请求层 + 演示适配器（04 §9）。
import { createClient, resolveClientConfig } from './client';
import { createApi } from './endpoints';
import { createSessionStore } from './session';
import { createDemoAdapter } from '../mock/adapter';
import type { AppRuntime } from '../ui/context';

export function bootstrapRuntime(search: string, origin: string): AppRuntime {
  const cfg = resolveClientConfig(search, origin);
  const session = createSessionStore();
  const client = createClient({
    mode: cfg.mode,
    baseUrl: cfg.baseUrl,
    session,
    demo: cfg.mode === 'demo' ? createDemoAdapter() : undefined,
    onSessionExpired: () => session.clear(),
  });
  return {
    api: createApi(client),
    mode: cfg.mode,
    baseUrl: cfg.baseUrl,
    session,
  };
}
