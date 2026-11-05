'use strict';

/**
 * Summarises a replay report into the tables that go into
 * manual/replay-report.md. Run after `cmd/replay -claims ...`:
 *
 *   node tools/replay-summary.js server/testdata/samples/replay-claims-lite.json
 *
 * Prints markdown. Nothing is written to disk: the report is prose around
 * measured numbers, and the numbers must be copied from a real run.
 */

const fs = require('node:fs');
const path = require('node:path');

function pct(n, d) {
  return d > 0 ? ((n / d) * 100).toFixed(1) + '%' : '—';
}

function main() {
  const file = process.argv[2];
  if (!file) {
    console.error('usage: node tools/replay-summary.js <report.json>');
    process.exit(2);
  }
  const rep = JSON.parse(fs.readFileSync(file, 'utf8'));
  const s = rep.summary;
  const items = rep.items || [];

  console.log('## 运行概况\n');
  console.log(`| 项 | 值 |`);
  console.log(`|---|---|`);
  console.log(`| 生成时间 | ${rep.generated_at} |`);
  console.log(`| 来源 | \`${path.basename(rep.source || '')}\`（${rep.has_reference ? '含人工参考' : '纯陈述，无参考'}） |`);
  console.log(`| provider | ${rep.provider} |`);
  console.log(`| prompt_version | ${rep.prompt_version} |`);
  console.log(`| 条数 | ${rep.rows} |`);
  console.log(`| 总耗时 | ${rep.elapsed_seconds.toFixed(1)} s |`);
  console.log(`| 失败 | ${s.failed} |`);
  console.log('');

  console.log('## 耗时与成本\n');
  console.log(`| 指标 | 值 |`);
  console.log(`|---|---|`);
  console.log(`| 每条耗时 均值 / P50 / P95 | ${(s.avg_latency_ms / 1000).toFixed(1)} s / ${(s.p50_latency_ms / 1000).toFixed(1)} s / ${(s.p95_latency_ms / 1000).toFixed(1)} s |`);
  console.log(`| 每条 token | ${s.tokens_per_item.toFixed(0)} |`);
  console.log(`| 模型调用次数 | ${s.model_calls} |`);
  console.log(`| 缓存命中 / 未命中 / 输出 | ${s.cache_hit_tokens} / ${s.cache_miss_tokens} / ${s.output_tokens} |`);
  console.log(`| 缓存命中率 | ${(s.cache_hit_ratio * 100).toFixed(1)}% |`);
  console.log(`| search / fetch | ${s.total_searches} / ${s.total_fetches} |`);
  console.log(`| 扣费 | ${s.credits_charged} 积分 |`);
  console.log(`| 成本（${s.price_tier}） | ¥${s.cost_yuan.toFixed(4)} / 每条 ¥${s.cost_per_item_yuan.toFixed(4)} |`);
  console.log('');

  console.log('## 逐条结果\n');
  console.log('| # | fact_id | 状态 | 采纳情况 | 说明字数 | 证据数 | token | search/fetch | 耗时 |');
  console.log('|---|---|---|---|---|---|---|---|---|');
  for (const r of items) {
    console.log(`| ${r.line} | ${r.fact_id} | ${r.status} | ${r.actual_adoption || '—'} | ${r.explanation_len} | ${(r.evidence_domains || []).length} | ${r.tokens} | ${r.searches}/${r.fetches} | ${(r.latency_ms / 1000).toFixed(1)} s |`);
  }
  console.log('');

  const byStatus = {};
  for (const r of items) byStatus[r.actual_adoption || '(空)'] = (byStatus[r.actual_adoption || '(空)'] || 0) + 1;
  console.log('## 采纳情况分布\n');
  console.log('| 值 | 条数 |');
  console.log('|---|---|');
  for (const [k, v] of Object.entries(byStatus).sort((a, b) => b[1] - a[1])) {
    console.log(`| ${k} | ${v} (${pct(v, items.length)}) |`);
  }
  console.log('');

  const errors = items.filter((r) => r.error_code);
  if (errors.length) {
    console.log('## 错误\n');
    for (const r of errors) console.log(`- ${r.fact_id}: ${r.error_code}`);
    console.log('');
  }
}

main();
