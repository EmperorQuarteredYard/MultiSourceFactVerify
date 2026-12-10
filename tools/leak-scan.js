// 提示词泄漏扫描（08 §6）：从 server/prompts 提取句子，扫描构建产物与拓展包。
// 命中即失败，不设白名单——真有误报就改关键词。
import { readFileSync, readdirSync, statSync } from 'node:fs';
import { extname, join, resolve } from 'node:path';

const TEXT_EXT = new Set(['.js', '.mjs', '.cjs', '.ts', '.tsx', '.html', '.css', '.json', '.map', '.txt', '.md', '.yml', '.yaml']);
const MIN_KEYWORD = 12;

export const SECRET_PATTERNS = [
  { name: 'OPENCODE_API_KEY', re: /OPENCODE_API_KEY/g },
  { name: 'DEEPSEEK_API_KEY', re: /DEEPSEEK_API_KEY/g },
  { name: 'DS_WEBSEARCH_KEY', re: /DS_WEBSEARCH_KEY/g },
  { name: 'sk-* key', re: /sk-[A-Za-z0-9]{20,}/g },
  { name: 'ak_live_* key', re: /ak_live_[A-Za-z0-9]{16,}/g },
];

export function normalizeForScan(text) {
  return String(text ?? '').replace(/\s+/g, ' ').trim();
}

/** 从提示词 blocks 提取句子级关键词；按中文句号、分号、换行切分。 */
export function loadPromptKeywords(file = 'server/prompts/defaults.json') {
  const raw = JSON.parse(readFileSync(file, 'utf8'));
  const blocks = raw.blocks ?? raw;
  const texts = Object.values(blocks).flatMap((v) => (Array.isArray(v) ? v : [v])).filter((v) => typeof v === 'string');
  const keywords = new Set();
  for (const text of texts) {
    for (const part of text.split(/[。；\n]/)) {
      const s = normalizeForScan(part);
      if (s.length >= MIN_KEYWORD) keywords.add(s);
    }
  }
  return [...keywords];
}

/** 返回命中列表：{type: 'prompt'|'secret', match}。 */
export function scanText(text, keywords, secrets = SECRET_PATTERNS) {
  const haystack = normalizeForScan(text);
  const hits = [];
  for (const kw of keywords) {
    if (haystack.includes(kw)) hits.push({ type: 'prompt', match: kw });
  }
  for (const { name, re } of secrets) {
    re.lastIndex = 0;
    if (re.test(haystack)) hits.push({ type: 'secret', match: name });
  }
  return hits;
}

export function collectTextFiles(root) {
  const out = [];
  const walk = (dir) => {
    for (const entry of readdirSync(dir, { withFileTypes: true })) {
      const p = join(dir, entry.name);
      if (entry.isDirectory()) walk(p);
      else if (TEXT_EXT.has(extname(entry.name).toLowerCase())) out.push(p);
    }
  };
  const stat = statSync(root);
  if (stat.isDirectory()) walk(root);
  else if (TEXT_EXT.has(extname(root).toLowerCase())) out.push(root);
  return out;
}

export function scanPaths(paths, options = {}) {
  const keywords = options.keywords ?? loadPromptKeywords();
  const results = [];
  let checked = 0;
  for (const target of paths) {
    for (const file of collectTextFiles(resolve(target))) {
      const text = readFileSync(file, 'utf8');
      checked += 1;
      const hits = scanText(text, keywords, options.secrets);
      if (hits.length) results.push({ file, hits });
    }
  }
  return { checked, results };
}

if (import.meta.url === `file://${process.argv[1].replace(/\\/g, '/')}` || process.argv[1]?.endsWith('leak-scan.js')) {
  const args = process.argv.slice(2);
  const paths = args.filter((a) => !a.startsWith('--'));
  if (paths.length === 0) {
    console.error('用法：node tools/leak-scan.js <目录或文件…>');
    process.exit(2);
  }
  try {
    const { checked, results } = scanPaths(paths);
    if (results.length) {
      console.error(`提示词泄漏扫描失败：${results.length} 个文件命中`);
      for (const r of results) {
        console.error(`- ${r.file}`);
        for (const h of r.hits) console.error(`    [${h.type}] ${h.match.slice(0, 80)}`);
      }
      process.exit(1);
    }
    console.log(`提示词泄漏扫描通过：${checked} 个文本文件`);
  } catch (err) {
    console.error(`提示词泄漏扫描失败：${err instanceof Error ? err.message : String(err)}`);
    process.exit(1);
  }
}
