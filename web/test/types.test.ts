// 生成物守护：web/shared/types/ 与 web/shared/mock/contracts.js 必须能从契约重新生成（08 §3.4）。
import { execFileSync } from 'node:child_process';
import { describe, expect, it } from 'vitest';

function runCheck(script: string) {
  try {
    execFileSync(process.execPath, [script, '--check'], { cwd: process.cwd(), stdio: 'pipe', encoding: 'utf8' });
  } catch (err) {
    const e = err as { stdout?: string; stderr?: string };
    throw new Error(`${script} --check 失败：${e.stderr || e.stdout || String(err)}`);
  }
}

describe('生成物与契约同步', () => {
  it('TS 类型与契约一致（不手改 web/shared/types）', () => {
    runCheck('tools/build-web-types.js');
  });

  it('演示夹具与契约一致（不手改 web/shared/mock/contracts.js）', () => {
    runCheck('tools/build-web-assets.js');
  });

  it('契约样本 id 全局唯一且都有 doc', async () => {
    const { loadContracts } = await import('../../tools/contracts.js');
    const seen = new Set<string>();
    for (const { rel, contract } of loadContracts()) {
      expect(contract.id, rel).toBeTruthy();
      expect(contract.doc, rel).toBeTruthy();
      expect(seen.has(contract.id), `重复 id：${contract.id}`).toBe(false);
      seen.add(contract.id);
    }
    expect(seen.size).toBeGreaterThan(70);
  });
});
