// 拓展打包与发布前校验（F27）：manifest/权限/版本一致性 + 泄漏扫描 + zip。
// 用法：node tools/pack-extension.js [--check] [--out=dist-packages]
import { existsSync, mkdirSync, readFileSync, readdirSync, statSync } from 'node:fs';
import { dirname, extname, join, relative, resolve } from 'node:path';
import AdmZip from 'adm-zip';
import { loadPromptKeywords, scanText } from './leak-scan.js';

export const ALLOWED_PERMISSIONS = [
  'downloads',
  'scripting',
  'sidePanel',
  'storage',
  'tabGroups',
  'tabs',
  'webNavigation',
];

const BINARY_EXT = new Set(['.png', '.jpg', '.jpeg', '.gif', '.webp', '.ico', '.woff', '.woff2', '.ttf', '.zip']);

export function validateManifest(manifest, pkg, extDir = 'extension') {
  const errors = [];
  if (manifest.manifest_version !== 3) errors.push('manifest_version 必须为 3');
  if (manifest.version !== pkg.version) {
    errors.push(`manifest.version（${manifest.version}）与 extension/package.json（${pkg.version}）不一致`);
  }
  const perms = [...(manifest.permissions ?? [])].sort();
  const allowed = [...ALLOWED_PERMISSIONS].sort();
  if (JSON.stringify(perms) !== JSON.stringify(allowed)) {
    errors.push(`permissions 与 03 §4.5 不一致：${perms.join(',')}`);
  }
  if (!(manifest.host_permissions ?? []).includes('<all_urls>')) {
    errors.push('host_permissions 必须包含 <all_urls>');
  }
  const referenced = [
    manifest.background?.service_worker,
    manifest.side_panel?.default_path,
    ...(manifest.content_scripts ?? []).flatMap((cs) => cs.js ?? []),
  ].filter(Boolean);
  for (const rel of referenced) {
    if (!existsSync(join(extDir, rel))) errors.push(`manifest 引用但文件不存在：${rel}`);
  }
  for (const rel of ['dist/content.js', 'dist/background.js', 'sidepanel/dist/index.html']) {
    if (!existsSync(join(extDir, rel))) errors.push(`构建产物缺失：${rel}（先跑 npm --prefix extension run build）`);
  }
  return errors;
}

/** 打包内容：manifest、dist、sidepanel/dist 与 demo 样例页。 */
export function collectEntries(extDir = 'extension') {
  const out = [{ path: 'manifest.json', abs: join(extDir, 'manifest.json') }];
  for (const rel of ['dist', 'sidepanel/dist', 'demo', 'icons']) {
    const absRoot = join(extDir, rel);
    if (!existsSync(absRoot)) continue;
    const walk = (dir) => {
      for (const entry of readdirSync(dir, { withFileTypes: true })) {
        const p = join(dir, entry.name);
        if (entry.isDirectory()) walk(p);
        else out.push({ path: relative(extDir, p).split('\\').join('/'), abs: p });
      }
    };
    if (statSync(absRoot).isDirectory()) walk(absRoot);
  }
  return out;
}

export function scanEntries(entries, keywords = loadPromptKeywords()) {
  const hits = [];
  for (const entry of entries) {
    if (BINARY_EXT.has(extname(entry.abs).toLowerCase())) continue;
    const text = readFileSync(entry.abs, 'utf8');
    const found = scanText(text, keywords);
    if (found.length) hits.push({ file: entry.path, hits: found });
  }
  return hits;
}

export function buildPackage(options = {}) {
  const extDir = options.extDir ?? 'extension';
  const outDir = options.outDir ?? 'dist-packages';
  const manifest = JSON.parse(readFileSync(join(extDir, 'manifest.json'), 'utf8'));
  const pkg = JSON.parse(readFileSync(join(extDir, 'package.json'), 'utf8'));
  const errors = validateManifest(manifest, pkg, extDir);
  if (errors.length) {
    const err = new Error(errors.join('\n'));
    err.errors = errors;
    throw err;
  }
  const entries = collectEntries(extDir);
  const leaks = scanEntries(entries, options.keywords);
  if (leaks.length) {
    const err = new Error(`泄漏扫描失败：${leaks.map((l) => l.file).join(', ')}`);
    err.leaks = leaks;
    throw err;
  }
  const zip = new AdmZip();
  for (const entry of entries) zip.addLocalFile(entry.abs, dirname(entry.path) === '.' ? '' : dirname(entry.path));
  const file = join(outDir, `msfv-extension-${manifest.version}.zip`);
  const buffer = zip.toBuffer();
  if (!options.check) {
    mkdirSync(outDir, { recursive: true });
    zip.writeZip(file);
  }
  return { file, bytes: buffer.length, entries: entries.map((e) => e.path), manifest, check: Boolean(options.check) };
}

const invoked = process.argv[1] && resolve(process.argv[1]).endsWith('pack-extension.js');
if (invoked) {
  const args = process.argv.slice(2);
  const check = args.includes('--check');
  const outArg = args.find((a) => a.startsWith('--out='));
  const outDir = outArg ? outArg.slice('--out='.length) : 'dist-packages';
  try {
    const result = buildPackage({ outDir, check });
    console.log(
      check
        ? `拓展校验通过（${result.entries.length} 个文件，未写 zip）`
        : `拓展打包完成：${result.file}（${(result.bytes / 1024).toFixed(1)} KB，${result.entries.length} 个文件）`,
    );
  } catch (err) {
    console.error(err instanceof Error ? err.message : String(err));
    process.exit(1);
  }
}
