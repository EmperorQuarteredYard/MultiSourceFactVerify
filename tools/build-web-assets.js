#!/usr/bin/env node
'use strict';

/**
 * Generates the browser-loadable asset bundle for the Alpha static front-ends.
 *
 * Two kinds of output, both mechanical copies:
 *   1. `web/shared/mock/contracts.js` — the contract samples as a plain script.
 *   2. `extension/vendor/**` — copies of `web/shared/**`, because an MV3 side
 *      panel can only load files from inside its own package root.
 *
 * `server/testdata/contracts/` stays the single source of truth (CLAUDE.md:
 * "契约样本是唯一来源"). Nothing here may add or change data.
 *
 * Usage:
 *   node tools/build-web-assets.js            # write
 *   node tools/build-web-assets.js --check    # fail if a committed copy drifted
 */

const fs = require('node:fs');
const path = require('node:path');

const ROOT = path.resolve(__dirname, '..');
const CONTRACTS_DIR = path.join(ROOT, 'server', 'testdata', 'contracts');
const SHARED_DIR = path.join(ROOT, 'web', 'shared');
const VENDOR_DIR = path.join(ROOT, 'extension', 'vendor');

const GENERATED = path.join(SHARED_DIR, 'mock', 'contracts.js');

/** Files mirrored verbatim into the extension package. */
const MIRROR = [
  'api/client.js',
  'mock/scenario.js',
  'mock/api.js',
  'mock/ws.js',
  'ui/ui.js',
  'ui/base.css',
];

/**
 * Files the user site needs but must not reach outside `web/` for (a statically
 * deployed `web/` would break otherwise). `from` is repo-relative.
 */
const WEB_VENDOR = [
  { from: 'extension/src/export.js', to: 'shared/vendor/export.js' },
  { from: 'extension/lib/xlsx.full.min.js', to: 'shared/vendor/xlsx.full.min.js' },
];

const BANNER = `/*
 * GENERATED FILE — do not edit.
 * Source: server/testdata/contracts/**  (the single source of truth)
 * Rebuild: node tools/build-web-assets.js
 */`;

function walk(dir, out) {
  for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
    const full = path.join(dir, entry.name);
    if (entry.isDirectory()) walk(full, out);
    else if (entry.name.endsWith('.json')) out.push(full);
  }
  return out;
}

function loadContracts() {
  const files = walk(CONTRACTS_DIR, []).sort();
  const byId = {};
  const dupes = [];
  for (const file of files) {
    const raw = JSON.parse(fs.readFileSync(file, 'utf8'));
    if (!raw.id) throw new Error(`${file}: missing id`);
    if (byId[raw.id]) dupes.push(raw.id);
    byId[raw.id] = raw;
  }
  if (dupes.length) throw new Error(`duplicate contract ids: ${dupes.join(', ')}`);
  const ids = Object.keys(byId).sort();
  const sorted = {};
  for (const id of ids) sorted[id] = byId[id];
  return { contracts: sorted, fileCount: files.length };
}

function renderContracts() {
  const { contracts, fileCount } = loadContracts();
  const body = JSON.stringify(contracts, null, 2);
  return `${BANNER}
/* ${fileCount} contract files, ${Object.keys(contracts).length} ids. */
(function (global, factory) {
  if (typeof module === 'object' && module.exports) module.exports = factory();
  else global.MSFV_CONTRACTS = factory();
})(typeof self !== 'undefined' ? self : this, function () {
  return ${body};
});
`;
}

function main() {
  const check = process.argv.includes('--check');
  const generated = renderContracts();
  const targets = [[GENERATED, generated]];
  for (const rel of MIRROR) {
    targets.push([path.join(VENDOR_DIR, rel), fs.readFileSync(path.join(SHARED_DIR, rel), 'utf8')]);
  }
  // The extension needs the contract bundle too, under its own root.
  targets.push([path.join(VENDOR_DIR, 'mock', 'contracts.js'), generated]);
  for (const entry of WEB_VENDOR) {
    targets.push([path.join(ROOT, 'web', entry.to), fs.readFileSync(path.join(ROOT, entry.from), 'utf8')]);
  }

  if (check) {
    const drifted = targets.filter(([file, want]) => {
      if (!fs.existsSync(file)) return true;
      return fs.readFileSync(file, 'utf8') !== want;
    });
    if (drifted.length) {
      console.error('web assets are stale; run `node tools/build-web-assets.js`:');
      for (const [file] of drifted) console.error('  - ' + path.relative(ROOT, file));
      process.exit(1);
    }
    console.log(`web assets up to date (${targets.length} files)`);
    return;
  }

  fs.mkdirSync(SHARED_DIR, { recursive: true });
  fs.mkdirSync(VENDOR_DIR, { recursive: true });
  for (const [file, content] of targets) {
    fs.mkdirSync(path.dirname(file), { recursive: true });
    fs.writeFileSync(file, content);
    console.log('wrote ' + path.relative(ROOT, file));
  }
}

main();
