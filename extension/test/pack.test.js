import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { validateManifest, buildPackage, collectEntries, scanEntries } from '../../tools/pack-extension.js';
import { loadPromptKeywords, scanText } from '../../tools/leak-scan.js';

const manifest = JSON.parse(readFileSync('manifest.json', 'utf8'));
const pkg = JSON.parse(readFileSync('package.json', 'utf8'));
const keywords = loadPromptKeywords('../server/prompts/defaults.json');

test('manifest / 版本 / 权限与 03 §4.5 一致', () => {
  assert.deepEqual(validateManifest(manifest, pkg, '.'), []);
  const badVersion = validateManifest({ ...manifest, version: '9.9.9' }, pkg, '.');
  assert.ok(badVersion.some((e) => e.includes('不一致')));
  const badPerm = validateManifest({ ...manifest, permissions: [...manifest.permissions, 'cookies'] }, pkg, '.');
  assert.ok(badPerm.some((e) => e.includes('permissions')));
  assert.ok(validateManifest({ ...manifest, manifest_version: 2 }, pkg, '.').some((e) => e.includes('manifest_version')));
});

test('提示词关键词：从 blocks 提取句子，能扫出泄漏', () => {
  assert.ok(keywords.length >= 5);
  const leaked = `普通前缀 ${keywords[0]} 普通后缀`;
  const hits = scanText(leaked, keywords);
  assert.ok(hits.some((h) => h.type === 'prompt'));
  assert.deepEqual(scanText('普通业务文案，没有提示词内容', keywords), []);
  assert.ok(scanText('const key = "sk-abcdefghijklmnopqrstuvwxyz123456"', keywords).some((h) => h.type === 'secret'));
});

test('打包内容包含 manifest、content/background 与 sidepanel 页面，且无泄漏', () => {
  const entries = collectEntries('.');
  const paths = entries.map((e) => e.path);
  for (const required of ['manifest.json', 'dist/content.js', 'dist/background.js', 'sidepanel/dist/index.html']) {
    assert.ok(paths.includes(required), required);
  }
  assert.deepEqual(scanEntries(entries, keywords), []);
  const result = buildPackage({ extDir: '.', outDir: 'dist-packages-test', check: true, keywords });
  assert.ok(result.bytes > 0);
  assert.ok(result.entries.length === paths.length);
});
