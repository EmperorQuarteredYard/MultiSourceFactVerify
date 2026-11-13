#!/usr/bin/env node
/**
 * Generates the browser-loadable contract bundle and the TypeScript types for
 * the front-ends (ADR-043 / ADR-045).
 *
 * `server/testdata/contracts/` stays the single source of truth. This script
 * only copies and derives:
 *
 *   web/shared/types/contracts.ts  — the parsed contract documents, typed
 *   web/shared/types/api.ts        — DTO types inferred from `expected.body`
 *   web/shared/mock/contracts.ts   — the same documents as a TS module
 *
 * Both generated files are gitignored and must not be hand-edited (12 §6).
 *
 * Usage:
 *   node tools/build-web-types.js            # write
 *   node tools/build-web-types.js --check    # fail if a copy drifted
 */
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const CONTRACTS_DIR = path.join(ROOT, 'server', 'testdata', 'contracts');
const TYPES_DIR = path.join(ROOT, 'web', 'shared', 'types');

const BANNER = `/*
 * GENERATED FILE — do not edit.
 * Source: server/testdata/contracts/**  (the single source of truth)
 * Rebuild: npm run gen
 */`;

function walk(dir, out) {
  for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
    const full = path.join(dir, entry.name);
    if (entry.isDirectory()) walk(full, out);
    else if (entry.name.endsWith('.json')) out.push(full);
  }
  return out;
}

export function loadContracts() {
  const files = walk(CONTRACTS_DIR, []).sort();
  const byId = {};
  for (const file of files) {
    const raw = JSON.parse(fs.readFileSync(file, 'utf8'));
    if (!raw.id) throw new Error(`${file}: missing id`);
    if (byId[raw.id]) throw new Error(`duplicate contract id: ${raw.id}`);
    byId[raw.id] = raw;
  }
  return { contracts: byId, fileCount: files.length };
}

/** Contract ids that pin a response body. */
export function responseContracts(contracts) {
  return Object.keys(contracts)
    .filter((id) => {
      const c = contracts[id];
      return c.expected && c.expected.body && typeof c.expected.body === 'object' && !Array.isArray(c.expected.body);
    })
    .sort();
}

/** camelCase key for a contract id (`rest.tasks.export_data` → RestTasksExportData). */
function typeName(id) {
  return (
    'Contract' +
    id
      .split(/[^A-Za-z0-9]+/)
      .filter(Boolean)
      .map((part) => part.charAt(0).toUpperCase() + part.slice(1))
      .join('')
  );
}

/** A TS type literal for a JSON value; placeholders become their JSON type. */
function tsType(value) {
  if (value === null) return 'null';
  if (Array.isArray(value)) {
    const inner = value.length ? tsType(value[0]) : 'unknown';
    return `${inner}[]`;
  }
  switch (typeof value) {
    case 'string':
      return 'string';
    case 'number':
      return 'number';
    case 'boolean':
      return 'boolean';
    case 'object': {
      const fields = Object.entries(value)
        .map(([k, v]) => `${JSON.stringify(k)}: ${tsType(v)};`)
        .join(' ');
      return `{ ${fields} }`;
    }
    default:
      return 'unknown';
  }
}

function renderTypes({ contracts, fileCount }) {
  const ids = responseContracts(contracts);
  const blocks = ids.map((id) => {
    const c = contracts[id];
    return `/** ${c.id} — ${c.doc || ''} */\nexport type ${typeName(id)} = ${tsType(c.expected.body)};`;
  });
  return `${BANNER}
/* ${fileCount} contract files, ${ids.length} with a response body. */
${blocks.join('\n\n')}

/** 契约文件名 → 响应体类型的映射，便于按 id 取值。 */
export interface ResponseTypes {
${ids.map((id) => `  ${JSON.stringify(id)}: ${typeName(id)};`).join('\n')}
}
`;
}

function renderContractsTs({ contracts, fileCount }) {
  const body = JSON.stringify(contracts, null, 2);
  return `${BANNER}
/* ${fileCount} contract files, ${Object.keys(contracts).length} ids. */
export const CONTRACTS = ${body} as const;

export type ContractId = keyof typeof CONTRACTS;

/** 一个契约样本的通用形状（12 §3）。 */
export interface ContractDocument {
  id: string;
  doc: string;
  notes?: string;
  status?: string;
  request?: Record<string, unknown>;
  fixtures?: Record<string, unknown>;
  expected?: Record<string, unknown>;
}
`;
}

function main() {
  const check = process.argv.includes('--check');
  const loaded = loadContracts();
  const targets = [
    [path.join(TYPES_DIR, 'api.ts'), renderTypes(loaded)],
    [path.join(TYPES_DIR, 'contracts.ts'), renderContractsTs(loaded)],
  ];
  if (check) {
    const drifted = targets.filter(([file, want]) => !fs.existsSync(file) || fs.readFileSync(file, 'utf8') !== want);
    if (drifted.length) {
      console.error('generated types are stale; run `npm run gen`:');
      for (const [file] of drifted) console.error('  - ' + path.relative(ROOT, file));
      process.exit(1);
    }
    console.log(`generated types up to date (${targets.length} files)`);
    return;
  }
  fs.mkdirSync(TYPES_DIR, { recursive: true });
  for (const [file, content] of targets) fs.writeFileSync(file, content);
  console.log(`wrote ${targets.length} files to ${path.relative(ROOT, TYPES_DIR)}`);
}

if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) main();
