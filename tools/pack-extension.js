#!/usr/bin/env node
/**
 * Packages the loaded-extension folder into a zip for handing to a tester.
 *
 * Chrome loads `extension/` unpacked from a directory, and that directory holds
 * both the hand-written sources and the built side panel (`dist/`). This script
 * writes a zip that mirrors what the browser actually needs:
 *
 *   manifest.json  background.js  src/  demo/  lib/  dist/
 *
 * It is a packaging step, not a build step: run `npm run build` first.
 *
 * Usage:
 *   node tools/pack-extension.js                 # → dist-packages/msfv-extension-<version>.zip
 *   node tools/pack-extension.js --out <path>    # explicit output
 */
import fs from 'node:fs';
import path from 'node:path';
import { execFileSync } from 'node:child_process';
import { fileURLToPath } from 'node:url';

const ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const EXT = path.join(ROOT, 'extension');

/** Files and directories Chrome needs, relative to extension/. */
const INCLUDE = ['manifest.json', 'background.js', 'src', 'demo', 'lib', 'dist'];

/** True when a `zip` executable can be spawned. */
function hasZip() {
  try {
    execFileSync('zip', ['-v'], { stdio: 'ignore' });
    return true;
  } catch {
    return false;
  }
}

function fail(message) {
  console.error(`pack-extension: ${message}`);
  process.exit(1);
}

function readVersion() {
  const manifest = JSON.parse(fs.readFileSync(path.join(EXT, 'manifest.json'), 'utf8'));
  if (!manifest.version) fail('extension/manifest.json has no "version"');
  return manifest.version;
}

function main() {
  const args = process.argv.slice(2);
  const outIdx = args.indexOf('--out');
  const version = readVersion();
  const outPath =
    outIdx >= 0
      ? path.resolve(args[outIdx + 1])
      : path.join(ROOT, 'dist-packages', `msfv-extension-${version}.zip`);

  // The side panel is a build product; packaging a stale one is the usual
  // mistake, and Chrome shows a blank panel with no error when the bundle is
  // missing.
  const entry = path.join(EXT, 'dist', 'index.html');
  if (!fs.existsSync(entry)) fail('extension/dist/index.html is missing; run `npm run build:sidepanel` first');

  for (const rel of INCLUDE) {
    if (!fs.existsSync(path.join(EXT, rel))) fail(`extension/${rel} is missing`);
  }

  fs.mkdirSync(path.dirname(outPath), { recursive: true });
  if (fs.existsSync(outPath)) fs.rmSync(outPath);

  // Zip from inside extension/ so the archive root is the extension root: the
  // tester extracts it and points "Load unpacked" at that folder directly.
  if (hasZip()) {
    execFileSync('zip', ['-r', '-q', outPath, ...INCLUDE], { cwd: EXT, stdio: 'inherit' });
  } else if (process.platform === 'win32') {
    // Git Bash on Windows usually has no `zip`; Compress-Archive is built in.
    // It writes the archive root one level down (extension/manifest.json), so
    // -Path is the folder itself and -DestinationPath the file.
    const ps = [
      '-NoProfile',
      '-Command',
      `Compress-Archive -Force -Path ${INCLUDE.map((f) => `'${f}'`).join(',')} -DestinationPath '${outPath}'`,
    ];
    execFileSync('powershell.exe', ps, { cwd: EXT, stdio: 'inherit' });
  } else {
    fail('no zip binary on PATH');
  }

  const size = fs.statSync(outPath).size;
  console.log(`packed extension ${version} → ${path.relative(ROOT, outPath)} (${(size / 1024).toFixed(0)} KB)`);
  console.log('contents: ' + INCLUDE.join(', '));
}

main();
