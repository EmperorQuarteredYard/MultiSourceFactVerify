import { useState } from 'react';
import { useAction, useApiQuery, useApp } from '../../shared/ui/context';
import { Badge, Card, ConfirmButton, DataTable, DefinitionList, ErrorNote, Field, Loading, Pager, Stamp } from '../../shared/ui/components';
import { formatDateTime, formatPercent, parseTaskLines, truncate } from '../../shared/ui/format';
import { RIGOR_LABELS, STATE_LABELS, adoptionLabel, rigorsFor, stageLabel, statusLabel, type Rigor, type UserState } from '../../shared/domain/labels';
import { useRoute, useSetQuery } from '../../shared/ui/router';
import type { ApiData } from '../../shared/types/contracts';

type TaskView = ApiData['GET /api/v1/batches/:batch/tasks']['items'][number];

const STATE_TABS: Array<{ value: string; label: string }> = [
  { value: '', label: '全部' },
  { value: 'processing', label: STATE_LABELS.processing },
  { value: 'pending', label: STATE_LABELS.pending },
  { value: 'done', label: STATE_LABELS.done },
  { value: 'archived', label: STATE_LABELS.archived },
];

export function BatchDetailPage({ batchRef }: { batchRef: string }) {
  const app = useApp();
  const route = useRoute();
  const setQuery = useSetQuery();
  const state = (route.query.get('state') ?? '') as '' | UserState;
  const cursor = route.query.get('cursor') ?? undefined;

  const detail = useApiQuery(() => app.api.batches.detail(batchRef), [batchRef]);
  const stats = useApiQuery(() => app.api.batches.stats(batchRef), [batchRef]);
  const tasks = useApiQuery(
    () => app.api.batches.tasks(batchRef, { state: state || undefined, cursor }),
    [batchRef, state, cursor],
  );

  const [renaming, setRenaming] = useState(false);
  const [newName, setNewName] = useState('');
  const [newRigor, setNewRigor] = useState<Rigor | ''>('');
  const [rawText, setRawText] = useState('');
  const [intakeNote, setIntakeNote] = useState<string | null>(null);
  const action = useAction();

  const batch = detail.data;
  const rigors = rigorsFor(undefined, ['full', 'norm', 'lite']);

  const refresh = () => {
    detail.reload();
    stats.reload();
    tasks.reload();
  };

  const savePatch = async () => {
    const body: { batch_name?: string; rigor?: Rigor } = {};
    if (newName.trim()) body.batch_name = newName.trim();
    if (newRigor) body.rigor = newRigor;
    const ok = await action.run(() => app.api.batches.patch(batchRef, body));
    if (ok) {
      setRenaming(false);
      setNewName('');
      setNewRigor('');
      refresh();
    }
  };

  const submitIntake = async () => {
    const rows = parseTaskLines(rawText);
    setIntakeNote(null);
    if (!rows.length) {
      setIntakeNote('没有可入库的陈述：每行一条，空行会被忽略。');
      return;
    }
    await action.run(async () => {
      const out = await app.api.batches.intake(batchRef, rows);
      setIntakeNote(`已受理 ${out.accepted_rows} 条，跳过 ${out.skipped_rows} 条。`);
      setRawText('');
      refresh();
    });
  };

  return (
    <div className="stack">
      <div className="page-head">
        <div>
          <a href="#/batches" className="muted">
            ← 返回批次列表
          </a>
          <h1>{batch?.batch_name ?? batchRef}</h1>
          <p className="page-sub mono">{batch?.batch_id ?? batchRef}</p>
        </div>
        <div className="inline-actions">
          {batch?.stage === 'paused' ? (
            <button type="button" className="btn" disabled={action.pending} onClick={() => action.run(async () => { await app.api.batches.resume(batchRef); refresh(); })}>
              恢复批次
            </button>
          ) : (
            <button type="button" className="btn btn-ghost" disabled={action.pending || batch?.stage !== 'running'} onClick={() => action.run(async () => { await app.api.batches.pause(batchRef); refresh(); })}>
              暂停批次
            </button>
          )}
          <ConfirmButton confirmLabel="确认停止" disabled={action.pending || !batch || !['running', 'paused'].includes(batch.stage)} onConfirm={async () => { await app.api.batches.stop(batchRef); refresh(); }}>
            停止批次
          </ConfirmButton>
          <button type="button" className="btn btn-ghost" onClick={() => { setRenaming((v) => !v); setNewName(batch?.batch_name ?? ''); }}>
            改名 / 切档
          </button>
        </div>
      </div>

      {detail.loading && <Loading />}
      {detail.error && <ErrorNote>{detail.error}</ErrorNote>}
      {action.error && <ErrorNote>{action.error}</ErrorNote>}

      {batch && (
        <div className="split">
          <div className="stack">
            {renaming && (
              <Card title="修改批次">
                <div className="form-row" style={{ alignItems: 'end' }}>
                  <Field label="批次名称">
                    <input type="text" value={newName} onChange={(e) => setNewName(e.target.value)} />
                  </Field>
                  <Field label="档位">
                    <select value={newRigor} onChange={(e) => setNewRigor(e.target.value as Rigor | '')}>
                      <option value="">保持不变</option>
                      {rigors.map((r) => (
                        <option key={r} value={r}>
                          {RIGOR_LABELS[r]}
                        </option>
                      ))}
                    </select>
                  </Field>
                  <div className="field">
                    <button type="button" className="btn" onClick={savePatch} disabled={action.pending}>
                      保存修改
                    </button>
                  </div>
                </div>
                <p className="field-hint">切档后新入库的标注任务按新档计费；已完成的结果不受影响。</p>
              </Card>
            )}

            <Card title="批量入库" actions={<span className="muted">每行一条陈述，自动编号 N0001…</span>}>
              <textarea
                value={rawText}
                onChange={(e) => setRawText(e.target.value)}
                placeholder={'星海市于 2001 年成立，是首批沿海开放城市之一。\n该市 2024 年 GDP 增速为 7.8%。'}
                aria-label="待入库陈述"
              />
              <div className="inline-actions" style={{ marginTop: 8 }}>
                <button type="button" className="btn" onClick={submitIntake} disabled={action.pending || !rawText.trim()}>
                  入库 {parseTaskLines(rawText).length} 条陈述
                </button>
                <span className="muted">整请求全有或全无：任一行非法则整批不入库。</span>
              </div>
              {intakeNote && <p className="muted">{intakeNote}</p>}
            </Card>

            <Card
              title="标注任务"
              actions={
                <div className="tabs tabs-inline">
                  {STATE_TABS.map((tab) => (
                    <button
                      key={tab.value || 'all'}
                      type="button"
                      className={state === tab.value ? 'tab active' : 'tab'}
                      onClick={() => setQuery({ state: tab.value, cursor: null })}
                    >
                      {tab.label}
                    </button>
                  ))}
                </div>
              }
            >
              {tasks.loading && <Loading />}
              {tasks.error && <ErrorNote>{tasks.error}</ErrorNote>}
              {tasks.data && (
                <>
                  <DataTable<TaskView>
                    rows={tasks.data.items}
                    getKey={(row) => row.task_id}
                    empty="这个筛选下没有标注任务。"
                    columns={[
                      { key: 'fact', title: '编号', render: (row) => <span className="mono">{row.fact_id}</span> },
                      {
                        key: 'text',
                        title: '陈述',
                        render: (row) => <a href={`#/tasks/${encodeURIComponent(row.task_id)}`}>{truncate(row.task_text, 46)}</a>,
                      },
                      { key: 'status', title: '状态', render: (row) => <Badge tone={row.status === 'finish' ? 'good' : row.status === 'verify_failed' ? 'bad' : 'neutral'}>{statusLabel(row.status)}</Badge> },
                      { key: 'adoption', title: '结论', render: (row) => <Stamp tone={stampTone(row.adoption_status)}>{adoptionLabel(row.adoption_status)}</Stamp> },
                      { key: 'evidence', title: '证据', numeric: true, render: (row) => row.evidence_links.length },
                      { key: 'updated', title: '更新时间', render: (row) => <span className="nowrap">{formatDateTime(row.updated_at)}</span> },
                    ]}
                  />
                  <Pager
                    hasMore={Boolean(tasks.data.next_cursor)}
                    busy={tasks.loading}
                    onMore={() => setQuery({ cursor: tasks.data?.next_cursor })}
                    onReset={() => setQuery({ cursor: null })}
                  />
                </>
              )}
            </Card>
          </div>

          <div className="stack">
            <Card title="批次概况">
              <DefinitionList
                items={[
                  { term: '阶段', value: <Badge tone={batch.stage === 'running' ? 'signal' : 'neutral'}>{stageLabel(batch.stage)}</Badge> },
                  { term: '档位', value: RIGOR_LABELS[batch.rigor as Rigor] ?? batch.rigor },
                  { term: '进度', value: `${formatPercent(batch.progress)}（${batch.counts.finish}/${batch.counts.total}）` },
                  { term: '待处理', value: batch.counts.confirm },
                  { term: '失败', value: batch.counts.failed },
                  { term: '创建时间', value: formatDateTime(batch.created_at) },
                  { term: '暂停原因', value: batch.last_pause_reason ?? '—' },
                ]}
              />
            </Card>
            <Card title="今日统计">
              {stats.loading && <Loading />}
              {stats.error && <ErrorNote>{stats.error}</ErrorNote>}
              {stats.data && (
                <DefinitionList
                  items={[
                    { term: '日期', value: stats.data.date },
                    { term: '今日提交', value: stats.data.submitted_today },
                    { term: '今日完成', value: stats.data.finished_today },
                    { term: '今日失败', value: stats.data.failed_today },
                    { term: '总任务数', value: stats.data.total_tasks },
                  ]}
                />
              )}
            </Card>
            <Card title="导出">
              <p className="muted" style={{ marginTop: 0 }}>
                导出按 row_seq 有序分页返回，字段只增不减。可先确认 seq_ok 为真再生成表格。
              </p>
              <ExportPreview batchRef={batchRef} />
            </Card>
          </div>
        </div>
      )}
    </div>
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

function ExportPreview({ batchRef }: { batchRef: string }) {
  const app = useApp();
  const [page, setPage] = useState(0);
  const out = useApiQuery(() => app.api.batches.exportData(batchRef, page, 20), [batchRef, page]);
  return (
    <div>
      {out.loading && <Loading />}
      {out.error && <ErrorNote>{out.error}</ErrorNote>}
      {out.data && (
        <>
          <DefinitionList
            items={[
              { term: '总行数', value: out.data.total },
              { term: '行序完整', value: out.data.seq_ok ? '是' : '否' },
              { term: '当前页', value: `${page} → ${page + out.data.rows.length}` },
            ]}
          />
          <div className="inline-actions" style={{ marginTop: 8 }}>
            <button type="button" className="btn btn-ghost btn-sm" disabled={page === 0} onClick={() => setPage((p) => Math.max(0, p - 20))}>
              上一页
            </button>
            <button type="button" className="btn btn-ghost btn-sm" disabled={out.data.next_cursor === null} onClick={() => setPage(Number(out.data?.next_cursor ?? page))}>
              下一页
            </button>
          </div>
        </>
      )}
    </div>
  );
}
