import { useState } from 'react';
import { useAction, useApiQuery, useApp } from '../../shared/ui/context';
import { Badge, Banner, Card, ConfirmButton, DataTable, DefinitionList, ErrorNote, Field, Loading, Stamp } from '../../shared/ui/components';
import { formatDateTime } from '../../shared/ui/format';
import { ADOPTION_LABELS, adoptionLabel, feedbackLabel, statusLabel } from '../../shared/domain/labels';
import { navigate } from '../../shared/ui/router';
import type { ApiBody, ApiData } from '../../shared/types/contracts';

type TaskView = ApiData['GET /api/v1/tasks/:task'];
type Evidence = TaskView['evidence_links'][number];
type VersionItem = ApiData['GET /api/v1/tasks/:task/versions']['items'][number];

export function TaskDetailPage({ taskId }: { taskId: string }) {
  const app = useApp();
  const task = useApiQuery(() => app.api.tasks.get(taskId), [taskId]);
  const versions = useApiQuery(() => app.api.tasks.versions(taskId), [taskId]);
  const feedback = useAction();
  const retry = useAction();
  const recheck = useAction();
  const remove = useAction();

  const data = task.data;

  const sendFeedback = (ev: Evidence, value: 'related' | 'unrelated') =>
    feedback.run(async () => {
      await app.api.feedback.submit([{ task_id: taskId, content_id: ev.content_id, feedback: value, source: 'human' }]);
      task.reload();
    });

  if (task.loading) return <Loading />;
  if (task.error) return <ErrorNote>{task.error}</ErrorNote>;
  if (!data) return null;

  return (
    <div className="stack">
      <div className="page-head">
        <div>
          <a href={`#/batches/${encodeURIComponent(data.batch_id)}`} className="muted">
            ← 返回批次 {data.batch_id}
          </a>
          <div className="list-item-title" style={{ marginTop: 6 }}>
            <h1>标注任务 {data.fact_id}</h1>
            <Stamp tone={stampTone(data.adoption_status)}>{adoptionLabel(data.adoption_status)}</Stamp>
            <Badge tone={data.status === 'finish' ? 'good' : data.status === 'verify_failed' ? 'bad' : 'neutral'}>{statusLabel(data.status)}</Badge>
          </div>
          <p className="page-sub mono">{data.task_id}</p>
        </div>
        <div className="inline-actions">
          <button
            type="button"
            className="btn btn-ghost"
            disabled={retry.pending}
            onClick={() =>
              retry.run(async () => {
                await app.api.tasks.retry(taskId);
                task.reload();
                versions.reload();
              })
            }
          >
            重试（不计费）
          </button>
          <ConfirmButton
            confirmLabel="确认重新核查（计费）"
            disabled={recheck.pending}
            onConfirm={async () => {
              await recheck.run(async () => {
                await app.api.tasks.recheck(taskId);
                task.reload();
                versions.reload();
              });
            }}
          >
            重新核查
          </ConfirmButton>
          <ConfirmButton
            confirmLabel="确认删除当前版本"
            disabled={remove.pending}
            onConfirm={async () => {
              await remove.run(async () => {
                const out = await app.api.tasks.remove(taskId);
                if (!out.restored) navigate(`/batches/${encodeURIComponent(data.batch_id)}`);
                else {
                  task.reload();
                  versions.reload();
                }
              });
            }}
          >
            删除
          </ConfirmButton>
        </div>
      </div>

      {(feedback.error || retry.error || recheck.error || remove.error) && (
        <ErrorNote>{feedback.error ?? retry.error ?? recheck.error ?? remove.error}</ErrorNote>
      )}

      <Banner kind="info">结论由模型与检索辅助生成，可能存在错误，请以来源原文为准并自行复核。</Banner>

      <div className="split">
        <div className="stack">
          <Card title="陈述">
            <p style={{ margin: 0 }}>{data.task_text}</p>
          </Card>

          <Card title="结论与说明">
            <DefinitionList
              items={[
                { term: '采纳情况', value: <Stamp tone={stampTone(data.adoption_status)}>{adoptionLabel(data.adoption_status)}</Stamp> },
                { term: '改写后陈述', value: data.rewritten_claim || <span className="muted">—</span> },
                { term: '查证说明', value: data.explanation || <span className="muted">—</span> },
              ]}
            />
            <p className="field-hint">
              查证说明概括结论与依据，不逐条标注「哪条链接支撑哪句话」；需要逐条核对时请打开证据原文。
            </p>
          </Card>

          <Card title={`证据链接（${data.evidence_links.length}）`}>
            {data.evidence_links.length === 0 && <p className="muted">这条任务还没有证据链接。</p>}
            <div className="evidence">
              {data.evidence_links.map((ev) => (
                <div key={ev.content_id} className={`evidence-item${ev.authority ? ' authority' : ''}`}>
                  <div className="evidence-head">
                    <a className="evidence-link" href={ev.link} target="_blank" rel="noreferrer noopener">
                      {ev.link}
                    </a>
                    {ev.authority ? <Badge tone="good">权威来源</Badge> : <Badge tone="muted">非权威</Badge>}
                    <Badge tone={ev.feedback === 'unrelated' ? 'bad' : ev.feedback === 'related' ? 'good' : 'neutral'}>
                      {feedbackLabel(ev.feedback)}
                    </Badge>
                  </div>
                  {ev.raw_key_text.length > 0 && (
                    <ul className="evidence-keys">
                      {ev.raw_key_text.map((t, i) => (
                        <li key={i}>{t}</li>
                      ))}
                    </ul>
                  )}
                  <div className="inline-actions" style={{ marginTop: 8 }}>
                    <button type="button" className="btn btn-ghost btn-sm" disabled={feedback.pending} onClick={() => sendFeedback(ev, 'related')}>
                      标记相关
                    </button>
                    <button type="button" className="btn btn-ghost btn-sm" disabled={feedback.pending} onClick={() => sendFeedback(ev, 'unrelated')}>
                      标记无关
                    </button>
                  </div>
                </div>
              ))}
            </div>
            <p className="field-hint" style={{ marginTop: 10 }}>
              标记「无关」的证据会从查证说明中剔除；已有明确证据项结论时，反馈不会覆盖它。
            </p>
          </Card>

          <TaskEditForm key={`${data.task_id}-${data.version}`} task={data} onSaved={() => { task.reload(); versions.reload(); }} />
        </div>

        <div className="stack">
          <Card title="任务信息">
            <DefinitionList
              items={[
                { term: '批次', value: <a href={`#/batches/${encodeURIComponent(data.batch_id)}`}>{data.batch_id}</a> },
                { term: '编号', value: <span className="mono">{data.fact_id}</span> },
                { term: '行序', value: data.row_seq ?? '—' },
                { term: '版本', value: `v${data.version}（attempt ${data.attempt}）` },
                { term: '创建时间', value: formatDateTime(data.created_at) },
                { term: '更新时间', value: formatDateTime(data.updated_at) },
              ]}
            />
          </Card>

          <Card title="历史版本">
            {versions.loading && <Loading />}
            {versions.error && <ErrorNote>{versions.error}</ErrorNote>}
            {versions.data && (
              <DataTable<VersionItem>
                rows={versions.data.items}
                getKey={(row) => `${row.task_id}-${row.attempt}`}
                empty="没有历史版本。"
                columns={[
                  { key: 'attempt', title: '版本', render: (row) => (row.current ? '当前' : `attempt ${row.attempt}`) },
                  { key: 'adoption', title: '结论', render: (row) => adoptionLabel(row.adoption_status) },
                  { key: 'status', title: '快照状态', render: (row) => <span className="mono">{row.status_snapshot}</span> },
                  { key: 'created', title: '时间', render: (row) => <span className="nowrap">{formatDateTime(row.created_at)}</span> },
                ]}
              />
            )}
            <p className="field-hint">历史版本只读；删除会把当前版本回退到上一历史版本。</p>
          </Card>
        </div>
      </div>
    </div>
  );
}

function TaskEditForm({ task, onSaved }: { task: TaskView; onSaved: () => void }) {
  const app = useApp();
  const action = useAction();
  const [adoption, setAdoption] = useState(task.adoption_status ?? '');
  const [rewritten, setRewritten] = useState(task.rewritten_claim ?? '');
  const [explanation, setExplanation] = useState(task.explanation ?? '');
  const [dropped, setDropped] = useState<Record<string, boolean>>({});
  const [newLink, setNewLink] = useState('');
  const [confirmFinish, setConfirmFinish] = useState(false);

  const save = async () => {
    const evidenceLinks: NonNullable<ApiBody['PATCH /api/v1/tasks/:task']>['evidence_links'] = [];
    for (const ev of task.evidence_links) {
      if (!dropped[ev.content_id]) evidenceLinks.push({ content_id: ev.content_id });
    }
    if (newLink.trim()) evidenceLinks.push({ link: newLink.trim(), raw_key_text: [], authority: false });

    const body: NonNullable<ApiBody['PATCH /api/v1/tasks/:task']> = {
      adoption_status: adoption || undefined,
      rewritten_claim: rewritten,
      explanation,
      evidence_links: evidenceLinks,
    };
    if (task.status === 'finish') body.confirm = confirmFinish;
    const ok = await action.run(() => app.api.tasks.patch(task.task_id, body));
    if (ok) onSaved();
  };

  return (
    <Card title="人工编辑">
      <div className="form-row">
        <Field label="采纳情况" hint="改为「改写」时，改写后陈述必填">
          <select value={adoption} onChange={(e) => setAdoption(e.target.value)}>
            <option value="">保持不变</option>
            {Object.entries(ADOPTION_LABELS).map(([value, label]) => (
              <option key={value} value={value}>
                {label}
              </option>
            ))}
          </select>
        </Field>
      </div>
      <Field label="改写后陈述">
        <textarea value={rewritten} onChange={(e) => setRewritten(e.target.value)} style={{ minHeight: 60 }} />
      </Field>
      <Field label="查证说明">
        <textarea value={explanation} onChange={(e) => setExplanation(e.target.value)} style={{ minHeight: 80 }} />
      </Field>

      <div className="field">
        <span className="field-label">证据链接</span>
        {task.evidence_links.map((ev) => (
          <label key={ev.content_id} className="checkbox">
            <input
              type="checkbox"
              checked={!dropped[ev.content_id]}
              onChange={(e) => setDropped((prev) => ({ ...prev, [ev.content_id]: !e.target.checked }))}
            />
            <span className="mono">{ev.link}</span>
          </label>
        ))}
        <input type="text" placeholder="新增证据链接 https://…" value={newLink} onChange={(e) => setNewLink(e.target.value)} style={{ marginTop: 6 }} />
        <span className="field-hint">取消勾选即从结果中移除该证据；新增链接默认非权威。</span>
      </div>

      {task.status === 'finish' && (
        <label className="checkbox" style={{ marginBottom: 10 }}>
          <input type="checkbox" checked={confirmFinish} onChange={(e) => setConfirmFinish(e.target.checked)} />
          我确认要修改已完成的结果（会写审计）
        </label>
      )}

      {action.error && <ErrorNote>{action.error}</ErrorNote>}
      <button type="button" className="btn" onClick={save} disabled={action.pending}>
        {action.pending ? '保存中…' : '保存人工版本'}
      </button>
      <p className="field-hint">保存会新建一条人工版本，旧版本转历史，不调用模型、不计费。</p>
    </Card>
  );
}

function stampTone(status: string | null | undefined): 'good' | 'warn' | 'signal' | 'muted' {
  switch (status) {
    case 'adopt':
      return 'good';
    case 'rewrite':
      return 'warn';
    case 'undetermined':
      return 'signal';
    default:
      return 'muted';
  }
}
