import { Badge, Card, DataTable, DefinitionList, ErrorNote, Loading, Stamp } from '../../shared/ui/components';
import { formatMicros, formatPercent } from '../../shared/ui/format';
import { adoptionLabel, statusLabel } from '../../shared/domain/labels';
import { useApiQuery, useApp } from '../../shared/ui/context';
import type { ApiData } from '../../shared/types/contracts';

type Detail = ApiData['GET /admin/v1/tasks/:task_id'];
type Version = Detail['versions'][number];

export function AdminTaskDetailPage({ taskId }: { taskId: string }) {
  const app = useApp();
  const task = useApiQuery(() => app.api.admin.task(taskId), [taskId]);

  if (task.loading) return <Loading />;
  if (task.error) return <ErrorNote>{task.error}</ErrorNote>;
  if (!task.data) return null;
  const d = task.data;

  return (
    <div className="stack">
      <div className="page-head">
        <div>
          <a href="#/tasks" className="muted">
            ← 返回任务列表
          </a>
          <div className="list-item-title" style={{ marginTop: 6 }}>
            <h1>标注任务 {d.fact_id}</h1>
            <Stamp tone={d.adoption_status === 'adopt' ? 'good' : d.adoption_status === 'rewrite' ? 'warn' : 'muted'}>
              {adoptionLabel(d.adoption_status)}
            </Stamp>
            <Badge tone={d.status === 'finish' ? 'good' : 'neutral'}>{statusLabel(d.status)}</Badge>
          </div>
          <p className="page-sub mono">{d.task_id}</p>
        </div>
      </div>

      <div className="split">
        <div className="stack">
          <Card title="陈述">
            <p style={{ margin: 0 }}>{d.task_text}</p>
          </Card>

          <Card title="结论与归因">
            <DefinitionList
              items={[
                { term: '采纳情况', value: adoptionLabel(d.adoption_status) },
                { term: '改写后陈述', value: d.rewritten_claim || '—' },
                { term: '查证说明', value: d.explanation || '—' },
                { term: '提供商 / 模型', value: <span className="mono">{d.provider} · {d.model}</span> },
                { term: '提示词版本', value: <span className="mono">{d.prompt_version}</span> },
                { term: '档位', value: d.rigor },
                { term: 'attempt / version', value: `${d.attempt} / v${d.version}` },
              ]}
            />
            <p className="field-hint">
              管理端可见 `argument`、`provider`、`prompt_version`、成本与资源计数；用户端这些字段被 DTO 层剔除。
            </p>
          </Card>

          <Card title="证据（含 argument）">
            {d.evidence_links.length === 0 && <p className="muted">没有证据链接。</p>}
            <div className="evidence">
              {d.evidence_links.map((ev) => (
                <div key={ev.content_id} className={`evidence-item${ev.authority ? ' authority' : ''}`}>
                  <div className="evidence-head">
                    <a className="evidence-link" href={ev.link} target="_blank" rel="noreferrer noopener">
                      {ev.link}
                    </a>
                    <Badge tone={ev.authority ? 'good' : 'muted'}>{ev.authority ? '权威' : '非权威'}</Badge>
                    <Badge tone="neutral">{ev.authority_basis}</Badge>
                    <Badge tone={ev.feedback === 'unrelated' ? 'bad' : 'neutral'}>{ev.feedback}</Badge>
                    <Badge tone="muted">{ev.feedback_source}</Badge>
                    <Badge tone={ev.page_state === 'ok' ? 'good' : 'warn'}>页面 {ev.page_state}</Badge>
                    <Badge tone={ev.hit_result === 'all' ? 'good' : 'warn'}>命中 {ev.hit_result}</Badge>
                  </div>
                  <p style={{ margin: '8px 0 0', fontSize: 13 }}>{ev.argument}</p>
                </div>
              ))}
            </div>
          </Card>

          <Card title="模型原始响应（截断）">
            <pre className="mono" style={{ whiteSpace: 'pre-wrap', margin: 0, fontSize: 12 }}>{d.raw_response || '—'}</pre>
          </Card>
        </div>

        <div className="stack">
          <Card title="资源与预算">
            <DefinitionList
              items={[
                { term: '检索次数', value: d.resources.search_calls },
                { term: '抓取次数', value: d.resources.fetch_calls },
                { term: 'token 总数', value: d.resources.tokens_total },
                { term: '预算触顶', value: d.resources.budget_exhausted ? <Badge tone="bad">是</Badge> : '否' },
                { term: '模型调用行', value: d.model_calls },
                { term: '工具调用行', value: d.tool_calls },
              ]}
            />
          </Card>

          <Card title="流式性能">
            <DefinitionList
              items={[
                { term: 'TTFT', value: d.stream_metrics.ttft_ms ?? '—' },
                { term: 'TTAFT', value: d.stream_metrics.ttaft_ms ?? '—' },
                { term: 'token/s', value: d.stream_metrics.tokens_per_sec ?? '—' },
                { term: '总耗时', value: d.stream_metrics.duration_ms ?? '—' },
              ]}
            />
            <p className="field-hint">当前实现未返回逐轮 turns；单轮明细见「工具与成本 → 模型调用」。</p>
          </Card>

          <Card title="成本拆分">
            <DefinitionList
              items={[
                { term: '工具成本', value: formatMicros(d.cost.tool_cost_micros) },
                { term: '模型成本', value: formatMicros(d.cost.model_cost_micros) },
                { term: '合计', value: <strong>{formatMicros(d.cost.total_micros)}</strong> },
                { term: '占比', value: d.cost.total_micros ? formatPercent(d.cost.tool_cost_micros / d.cost.total_micros) : '—' },
              ]}
            />
          </Card>

          <Card title="版本">
            <DataTable<Version>
              rows={d.versions}
              getKey={(v) => `${v.task_id}-${v.attempt}`}
              empty="没有版本。"
              columns={[
                { key: 'attempt', title: '版本', render: (v) => (v.current ? '当前' : `attempt ${v.attempt}`) },
                { key: 'task', title: '标识', render: (v) => <span className="mono">{v.task_id}</span> },
              ]}
            />
            <p className="field-hint">当前版本的 task_id 是任务 id；历史版本用独立结果 id。</p>
          </Card>

          <Card title="归因入口">
            <a className="btn btn-ghost btn-sm" href={`#/tools?tab=calls&task_id=${encodeURIComponent(d.task_id)}`}>
              查看工具调用明细
            </a>
          </Card>
        </div>
      </div>
    </div>
  );
}
