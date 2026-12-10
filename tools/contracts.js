// 契约样本的加载、路由匹配与 TS 类型推导。供 tools/build-web-types.js 与测试共用。
import { readdirSync, readFileSync } from 'node:fs';
import { join, relative } from 'node:path';

const CONTRACTS_DIR = 'server/testdata/contracts';

/** 递归读入全部契约 JSON，按文件路径排序，保证生成结果可复现。 */
export function loadContracts(dir = CONTRACTS_DIR) {
  const files = [];
  const walk = (d) => {
    for (const entry of readdirSync(d, { withFileTypes: true })) {
      const p = join(d, entry.name);
      if (entry.isDirectory()) walk(p);
      else if (entry.name.endsWith('.json')) files.push(p);
    }
  };
  walk(dir);
  files.sort();
  return files.map((file) => ({
    file,
    rel: relative(dir, file).split('\\').join('/'),
    contract: JSON.parse(readFileSync(file, 'utf8')),
  }));
}

/** `$BASE_URL$/api/v1/x?y=1` → `/api/v1/x`。 */
export function normalizeRequestPath(raw) {
  let p = String(raw).replace(/^\$BASE_URL\$/, '');
  const q = p.indexOf('?');
  if (q >= 0) p = p.slice(0, q);
  return p;
}

/** 按 method + 路径段匹配路由表；静态段全等、`:param` 段通配。 */
export function matchRoute(routes, method, path) {
  const segs = path.split('/').filter(Boolean);
  for (const route of routes) {
    if (route.method !== method) continue;
    const rs = route.path.split('/').filter(Boolean);
    if (rs.length !== segs.length) continue;
    let ok = true;
    for (let i = 0; i < rs.length; i += 1) {
      if (rs[i].startsWith(':')) continue;
      if (rs[i] !== segs[i]) {
        ok = false;
        break;
      }
    }
    if (ok) return route;
  }
  return null;
}

export function routeKey(route) {
  return `${route.method} ${route.path}`;
}

// ---------------------------------------------------------------- 类型推导

const PLACEHOLDER_PRIMS = {
  number: 'number',
  int: 'number',
  bool: 'boolean',
  boolean: 'boolean',
  uuid: 'string',
  iso8601: 'string',
  string: 'string',
};

/** 把契约里的样本值推导成类型 AST。`<number>` / `<bool>` 这类占位符按类型还原。 */
export function inferType(value) {
  if (value === null || value === undefined) return { kind: 'null' };
  if (typeof value === 'string') {
    const m = /^<([a-z_]+)>$/.exec(value);
    if (m) return { kind: 'prim', name: PLACEHOLDER_PRIMS[m[1]] ?? 'string' };
    return { kind: 'prim', name: 'string' };
  }
  if (typeof value === 'number') return { kind: 'prim', name: 'number' };
  if (typeof value === 'boolean') return { kind: 'prim', name: 'boolean' };
  if (Array.isArray(value)) {
    if (value.length === 0) return { kind: 'arr', item: { kind: 'unknown' } };
    return { kind: 'arr', item: value.map(inferType).reduce(merge) };
  }
  return {
    kind: 'obj',
    props: Object.entries(value).map(([name, v]) => ({ name, type: inferType(v), optional: false })),
  };
}

/** 合并同一接口多个样本的类型：对象按键合并、数组并元素、其余取联合。 */
export function merge(a, b) {
  if (!a) return b;
  if (!b) return a;
  if (a.kind === 'unknown') return b;
  if (b.kind === 'unknown') return a;
  if (a.kind === 'prim' && b.kind === 'prim' && a.name === b.name) return a;
  if (a.kind === 'null' && b.kind === 'null') return a;
  if (a.kind === 'arr' && b.kind === 'arr') return { kind: 'arr', item: merge(a.item, b.item) };
  if (a.kind === 'obj' && b.kind === 'obj') {
    const props = [];
    const rest = new Map(b.props.map((p) => [p.name, p]));
    for (const p of a.props) {
      const q = rest.get(p.name);
      if (q) {
        props.push({ name: p.name, type: merge(p.type, q.type), optional: p.optional || q.optional });
        rest.delete(p.name);
      } else {
        props.push({ ...p, optional: true });
      }
    }
    for (const q of b.props) {
      if (rest.has(q.name)) props.push({ ...q, optional: true });
    }
    return { kind: 'obj', props };
  }
  return unionOf([a, b]);
}

function unionOf(list) {
  const flat = list.flatMap((t) => (t.kind === 'union' ? t.options : [t]));
  const seen = new Map();
  for (const t of flat) {
    const key = emitType(t, 0);
    if (!seen.has(key)) seen.set(key, t);
  }
  const options = [...seen.entries()].sort(([x], [y]) => (x < y ? -1 : x > y ? 1 : 0)).map(([, t]) => t);
  return options.length === 1 ? options[0] : { kind: 'union', options };
}

/** 请求体样本只证明「字段可以这样传」，不证明必填；生成时统一标成可选。 */
export function optionalize(t) {
  if (t.kind === 'obj') {
    return { kind: 'obj', props: t.props.map((p) => ({ ...p, optional: true, type: optionalize(p.type) })) };
  }
  if (t.kind === 'arr') return { kind: 'arr', item: optionalize(t.item) };
  if (t.kind === 'union') return { kind: 'union', options: t.options.map(optionalize) };
  return t;
}

/** 输出 TS 类型文本。缩进为 2 空格，稳定可复现。 */
export function emitType(t, indent = 0) {
  const pad = '  '.repeat(indent);
  switch (t.kind) {
    case 'unknown':
      return 'unknown';
    case 'null':
      return 'null';
    case 'prim':
      return t.name;
    case 'arr':
      return `Array<${emitType(t.item, indent)}>`;
    case 'union':
      return t.options.map((o) => emitType(o, indent)).join(' | ');
    case 'obj': {
      if (t.props.length === 0) return 'Record<string, unknown>';
      const lines = t.props.map(
        (p) => `${'  '.repeat(indent + 1)}${JSON.stringify(p.name)}${p.optional ? '?' : ''}: ${emitType(p.type, indent + 1)};`,
      );
      return `{\n${lines.join('\n')}\n${pad}}`;
    }
    default:
      throw new Error(`未知类型节点：${t.kind}`);
  }
}
