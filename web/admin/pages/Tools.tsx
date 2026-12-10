import { Badge, Card, DataTable, DefinitionList, ErrorNote, Loading, Pager, Stat } from '../../shared/ui/components';
import { formatDateTime, formatMicros, formatPercent } from '../../shared/ui/format';
import { useApiQuery, useApp } from '../../shared/ui/context';
import { useRoute, useSetQuery } from '../../shared/ui/router';
import type { ApiData } from '../../shared/types/contracts';

type ToolCallRow = ApiData['GET /admin/v1/tool-calls']['items'][number];
type ModelCallRow = ApiData['GET /admin/v1/model-calls']['items'][number];
type CostGroup = ApiData['GET /admin/v1/cost-summary']['groups'][number];

const TABS = [
  { key: 'usage', label: '工具用量' },
  { key: 'calls', label: '调用明细' },
  { key: 'models', label: '模型调用' },
  { key: 'cost', label: '成本归集' },
] as const;

export function ToolsPage() {
  const app = useApp();
  const route = useRoute();
  const setQuery = useSetQuery();
  const tab = (route.query.get('tab') ?? 'usage') as (typeof TABS)[number]['key'];
  const kind = route.query.get('kind') ?? '';
  const provider = route.query.get('provider') ?? '';
  const promptVersion = route.query.get('prompt_version') ?? '';
  const taskId = route.query.get('task_id') ?? '';
  const cursor = Number(route.query.get('cursor')) || undefined;

  const usage = useApiQuery(() => app.api.admin.toolUsage(), []);
  const calls = useApiQuery(
    () => app.api.admin.toolCalls({ kind: kind || undefined, task_id: taskId || undefined, cursor }),
    [kind, taskId, cursor],
  );
  const models = useApiQuery(
    () => app.api.admin.modelCalls({ provider: provider || undefined, prompt_version: promptVersion || undefined, cursor }),
    [provider, promptVersion, cursor],
  );
  const cost = useApiQuery(() => app.api.admin.costSummary('7d'), []);

  return (
    <div className="stack">
      <div className="page-head">
        <div>
          <h1>工具与成本</h1>
          <p className="page-sub">工具按调用次数、模型按 token 计价；成本分列，缓存命中也要记录。</p>
        </div>
        <div className="tabs tabs-inline">
          {TABS.map((t) => (
            <button key={t.key} type="button" className={tab === t.key ? 'tab active' : 'tab'} onClick={() => setQuery({ tab: t.key, cursor: null })}>
              {t.label}
            </button>
          ))}
        </div>
      </div>

      {tab === 'usage' && (
        <>
          {usage.loading && <Loading />}
          {usage.error && <ErrorNote>{usage.error}</ErrorNote>}
          {usage.data && (
            <>
              <div className="stat-row">
                <Stat label="调用总数" value={usage.data.totals.calls} hint={`失败 ${usage.data.totals.failures}`} />
                <Stat label="缓存命中率" value={formatPercent(usage.data.totals.cache_hit_rate)} hint={`命中 ${usage.data.totals.cache_hits}`} />
                <Stat label="交给模型的字符数" value={usage.data.totals.chars_out.toLocaleString('zh-CN')} />
                <Stat label="成本合计" value={formatMicros(usage.data.cost.total_micros)} hint="工具 + 模型" />
              </div>

              <div className="grid-2">
                <Card title="按类型">
                  <DataTable
                    rows={usage.data.by_kind}
                    getKey={(row) => row.kind}
                    empty="窗口内没有调用。"
                    columns={[
                      { key: 'kind', title: '类型', render: (row) => row.kind },
                      { key: 'calls', title: '调用', numeric: true, render: (row) => row.calls },
                      { key: 'hits', title: '缓存命中', numeric: true, render: (row) => row.cache_hits },
                      { key: 'fail', title: '失败', numeric: true, render: (row) => row.failures },
                    ]}
                  />
                  <p className="field-hint">按次单价：search ¥{usage.data.rates.web_search_per_call} / fetch ¥{usage.data.rates.web_fetch_per_call}（无峰谷）。</p>
                </Card>

                <Card title="成本与 RAG 命中">
                  <DefinitionList
                    items={[
                      { term: '工具成本', value: formatMicros(usage.data.cost.tool_micros) },
                      { term: '模型成本', value: formatMicros(usage.data.cost.model_micros) },
                      { term: 'L1 / L2 / L3', value: `${usage.data.rag.l1 ?? 0} / ${usage.data.rag.l2 ?? 0} / ${usage.data.rag.l3 ?? 0}` },
                      { term: '未命中', value: usage.data.rag.miss ?? 0 },
                    ]}
                  />
                  <div className="sep" />
                  <p className="list-item-meta">抓取最多的域名</p>
                  <DataTable
                    rows={usage.data.top_domains}
                    getKey={(row) => row.domain}
                    empty="没有域名数据。"
                    columns={[
                      { key: 'domain', title: '域名', render: (row) => row.domain },
                      { key: 'calls', title: '调用', numeric: true, render: (row) => row.calls },
                      { key: 'hits', title: '命中', numeric: true, render: (row) => row.cache_hits },
                    ]}
                  />
                </Card>
              </div>
            </>
          )}
        </>
      )}

      {tab === 'calls' && (
        <Card
          title="工具调用明细"
          actions={
            <label className="inline-actions">
              <span className="muted">类型</span>
              <select value={kind} onChange={(e) => setQuery({ kind: e.target.value, cursor: null })} style={{ width: 140 }}>
                <option value="">全部</option>
                <option value="web_search">web_search</option>
                <option value="web_fetch">web_fetch</option>
                <option value="rag_search">rag_search</option>
              </select>
            </label>
          }
        >
          {calls.loading && <Loading />}
          {calls.error && <ErrorNote>{calls.error}</ErrorNote>}
          {calls.data && (
            <>
              {taskId && <p className="field-hint">按 task_id 过滤：<span className="mono">{taskId}</span>（清除：点「回到第一页」后再改筛选）</p>}
              <DataTable<ToolCallRow>
                rows={calls.data.items}
                getKey={(row) => String(row.id)}
                empty="没有调用记录。"
                columns={[
                  { key: 'id', title: '#', numeric: true, render: (row) => row.id },
                  { key: 'kind', title: '类型', render: (row) => row.kind },
                  { key: 'target', title: '目标', render: (row) => <span className="mono">{row.target}</span> },
                  { key: 'domain', title: '域名', render: (row) => row.domain || '—' },
                  { key: 'cache', title: '缓存', render: (row) => (row.from_cache ? <Badge tone="good">命中</Badge> : '未命中') },
                  { key: 'result', title: '结果数', numeric: true, render: (row) => row.result_count },
                  { key: 'chars', title: '字符', numeric: true, render: (row) => row.chars_out },
                  { key: 'latency', title: '耗时', numeric: true, render: (row) => `${row.latency_ms} ms` },
                  { key: 'rag', title: 'RAG', render: (row) => row.rag_level ?? '—' },
                  { key: 'time', title: '时间', render: (row) => <span className="nowrap">{formatDateTime(row.created_at)}</span> },
                ]}
              />
              <Pager
                hasMore={Boolean(calls.data.next_cursor)}
                busy={calls.loading}
                onMore={() => setQuery({ cursor: calls.data?.next_cursor ?? undefined })}
                onReset={() => setQuery({ cursor: null })}
              />
            </>
          )}
        </Card>
      )}

      {tab === 'models' && (
        <Card
          title="模型调用明细"
          actions={
            <div className="inline-actions">
              <span className="muted">提供商</span>
              <select value={provider} onChange={(e) => setQuery({ provider: e.target.value, cursor: null })} style={{ width: 130 }}>
                <option value="">全部</option>
                <option value="opencode-go">opencode-go</option>
                <option value="deepseek">deepseek</option>
              </select>
              <span className="muted">提示词</span>
              <input
                type="text"
                defaultValue={promptVersion}
                placeholder="pv_…"
                style={{ width: 120 }}
                onKeyDown={(e) => {
                  if (e.key === 'Enter') setQuery({ prompt_version: (e.target as HTMLInputElement).value, cursor: null });
                }}
              />
            </div>
          }
        >
          {models.loading && <Loading />}
          {models.error && <ErrorNote>{models.error}</ErrorNote>}
          {models.data && (
            <>
              <DataTable<ModelCallRow>
                rows={models.data.items}
                getKey={(row) => String(row.id)}
                empty="没有模型调用。"
                columns={[
                  { key: 'turn', title: '轮次', render: (row) => (row.turn_index === 0 ? '首轮' : `工具后 #${row.turn_index}`) },
                  { key: 'provider', title: '提供商', render: (row) => `${row.provider} · ${row.model}` },
                  { key: 'pv', title: '提示词', render: (row) => <span className="mono">{row.prompt_version}</span> },
                  { key: 'ttft', title: 'TTFT', numeric: true, render: (row) => (row.ttft_ms === null ? '—' : `${row.ttft_ms} ms`) },
                  { key: 'ttaft', title: 'TTAFT', numeric: true, render: (row) => (row.ttaft_ms === null ? '—' : `${row.ttaft_ms} ms`) },
                  { key: 'tps', title: 'token/s', numeric: true, render: (row) => (row.tokens_per_sec === null ? '—' : row.tokens_per_sec) },
                  { key: 'tokens', title: '入 / 缓存 / 出', numeric: true, render: (row) => `${row.tokens_in} / ${row.tokens_cached} / ${row.tokens_out}` },
                  { key: 'latency', title: '耗时', numeric: true, render: (row) => `${row.latency_ms} ms` },
                  { key: 'time', title: '时间', render: (row) => <span className="nowrap">{formatDateTime(row.created_at)}</span> },
                ]}
              />
              <Pager
                hasMore={Boolean(models.data.next_cursor)}
                busy={models.loading}
                onMore={() => setQuery({ cursor: models.data?.next_cursor ?? undefined })}
                onReset={() => setQuery({ cursor: null })}
              />
            </>
          )}
        </Card>
      )}

      {tab === 'cost' && (
        <Card title="成本归集（7 天）">
          {cost.loading && <Loading />}
          {cost.error && <ErrorNote>{cost.error}</ErrorNote>}
          {cost.data && (
            <DataTable<CostGroup>
              rows={cost.data.groups}
              getKey={(row) => `${row.provider}-${row.model}-${row.prompt_version}`}
              empty="窗口内没有成本记录。"
              columns={[
                { key: 'provider', title: '提供商 / 模型', render: (row) => `${row.provider} · ${row.model}` },
                { key: 'pv', title: '提示词版本', render: (row) => <span className="mono">{row.prompt_version}</span> },
                { key: 'sv', title: '服务版本', render: (row) => row.server_version || '—' },
                { key: 'tasks', title: '任务数', numeric: true, render: (row) => row.annotation_tasks },
                { key: 'tool', title: '工具成本', numeric: true, render: (row) => formatMicros(row.tool_micros) },
                { key: 'model', title: '模型成本', numeric: true, render: (row) => formatMicros(row.model_micros) },
                { key: 'p50', title: 'P50', numeric: true, render: (row) => formatMicros(row.p50_cost_micros) },
                { key: 'p90', title: 'P90', numeric: true, render: (row) => formatMicros(row.p90_cost_micros) },
                { key: 'p99', title: 'P99', numeric: true, render: (row) => formatMicros(row.p99_cost_micros) },
              ]}
            />
          )}
          <p className="field-hint">当前实现未返回 success_rate / parse_rate / retry_rate；成功率请到仪表盘按窗口查看。</p>
        </Card>
      )}
    </div>
  );
}
