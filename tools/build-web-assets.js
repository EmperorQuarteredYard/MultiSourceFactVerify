#!/usr/bin/env node
/**
 * Generates the browser-loadable demo bundle for the Vite front-ends (ADR-045).
 *
 * `server/testdata/contracts/` stays the single source of truth (12 §6). The
 * typed bundle in `web/shared/types/` is produced by `tools/build-web-types.js`;
 * this script only mirrors the files the MV3 extension must load from its own
 * package root, and checks that the generated types are current.
 *
 * Usage:
 *   node tools/build-web-assets.js            # write
 *   node tools/build-web-assets.js --check    # fail if a copy drifted
 */
import fs from 'node:fs';
import path from 'node:path';
import { execFileSync } from 'node:child_process';
import { fileURLToPath } from 'node:url';

const ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const VENDOR_DIR = path.join(ROOT, 'extension', 'vendor');

/** Files the extension loads as plain scripts (not part of the Vite bundle). */
const MIRROR = [
  'src/selectors.js',
  'src/evidence-probe.js',
  'src/claim-adapter.js',
];

function main() {
  const check = process.argv.includes('--check');
  // The contract bundle and its TS types come from the same generator.
  const args = [path.join(ROOT, 'tools', 'build-web-types.js')];
  if (check) args.push('--check');
  execFileSync(process.execPath, args, { stdio: 'inherit' });

  const targets = MIRROR.map((rel) => [path.join(VENDOR_DIR, rel), fs.readFileSync(path.join(ROOT, 'extension', rel), 'utf8')]);
  if (check) {
    const drifted = targets.filter(([file, want]) => !fs.existsSync(file) || fs.readFileSync(file, 'utf8') !== want);
    if (drifted.length) {
      console.error('extension vendor copies are stale; run `node tools/build-web-assets.js`:');
      for (const [file] of drifted) console.error('  - ' + path.relative(ROOT, file));
      process.exit(1);
    }
    console.log(`extension vendor up to date (${targets.length} files)`);
    return;
  }
  for (const [file, content] of targets) {
    fs.mkdirSync(path.dirname(file), { recursive: true });
    fs.writeFileSync(file, content);
  }
  console.log(`wrote ${targets.length} files to extension/vendor`);
}

main();
