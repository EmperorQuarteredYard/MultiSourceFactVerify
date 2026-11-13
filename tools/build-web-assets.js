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

/**
 * The extension loads its content scripts from `extension/src/` in place
 * (manifest + demo/platform.html both use `../src/...`), so there is nothing to
 * mirror into the package any more. Kept as an empty list so the check below
 * still reports drift if someone re-adds a mirror without a source.
 */
const MIRROR = [];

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
    console.log(targets.length ? `extension vendor up to date (${targets.length} files)` : 'extension vendor: nothing to mirror');
    return;
  }
  if (!targets.length) {
    console.log('extension vendor: nothing to mirror');
    return;
  }
  for (const [file, content] of targets) {
    fs.mkdirSync(path.dirname(file), { recursive: true });
    fs.writeFileSync(file, content);
  }
  console.log(`wrote ${targets.length} files to extension/vendor`);
}

main();
