// 前端装配：模式解析 + 会话 + 请求层 + 演示适配器（04 §9）。
import { createClient, resolveClientConfig } from './client';
import { createApi } from './endpoints';
import { createSessionStore } from './session';
import { createDemoAdapter, DemoWorld } from '../mock/adapter';
import type { AppRuntime } from '../ui/context';

export function bootstrapRuntime(search: string, origin: string): AppRuntime {
  const cfg = resolveClientConfig(search, origin);
  const session = createSessionStore();
  const client = createClient({
    mode: cfg.mode,
    baseUrl: cfg.baseUrl,
    session,
    // 演示模式没有服务端：用本地会话里的角色恢复演示世界，避免多标签页权限漂移。
    demo: cfg.mode === 'demo' ? createDemoAdapter(new DemoWorld({ role: session.get().me?.role })) : undefined,
    onSessionExpired: () => session.clear(),
  });
  return {
    api: createApi(client),
    mode: cfg.mode,
    baseUrl: cfg.baseUrl,
    session,
  };
}
