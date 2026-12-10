import type { DemoAdapter } from '../api/client';
import { DemoWorld } from './world';

/** 演示适配器：一个客户端一份世界状态（登录 / 建批次等操作会推进它）。 */
export function createDemoAdapter(world: DemoWorld = new DemoWorld()): DemoAdapter {
  return (req) => world.handle(req);
}

export { DemoWorld };
