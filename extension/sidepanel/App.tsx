import { useEffect, useRef, useState } from 'react';
import * as XLSX from 'xlsx';
import { createClient } from '../../web/shared/api/client';
import { createApi, type Api } from '../../web/shared/api/endpoints';
import { createDemoAdapter } from '../../web/shared/mock/adapter';
import { Badge, Banner, Card, Field, Loading, Stamp } from '../../web/shared/ui/components';
import { adoptionLabel, feedbackLabel, stateForStatus } from '../../web/shared/domain/labels';
import {
  applyEvent,
  canWrite,
  clientMsgId,
  initialState,
  makeFeedback,
  makeProbeReport,
  makeReview,
  makeTaskSubmit,
  reviewActionFor,
} from '../src/loop-core.js';

type LoopState = { connected: boolean; authorized: boolean; currentTask: LoopTask | null; queue: LoopTask[]; batch: { batch_id?: string; stage?: string; progress?: number; counts?: Record<string, number> } | null };
import { judgeEvidence } from '../src/judge.js';
import { buildExportWorkbook, exportFileName, parseWorkbookRows, workbookToBuffer } from '../src/xlsx.js';
import { chromeAvailable, createPageBridge, type PageBridge, type PageRead } from './bridge';
import { WsClient } from './ws';
import { DEFAULT_CONFIG, clearLocalData, loadConfig, saveConfig, type ExtConfig } from './config';
import '../../web/shared/ui/app.css';
import './sidepanel.css';

interface Evidence {
  content_id: string;
  link: string;
  raw_key_text: string[];
  authority: boolean;
  feedback: string;
}

interface LoopTask {
  task_id: string;
  batch_id?: string;
  fact_id?: string;
  row_seq?: number | null;
  task_text?: string;
  status?: string;
  stage?: string;
  adoption_status?: string | null;
  rewritten_claim?: string;
  explanation?: string;
  evidence_links?: Evidence[];
  attempt?: number;
  version?: number;
}

type Task = LoopTask;
type LogEntry = { at: string; level: 'info' | 'warn' | 'error'; msg: string };
type Verdict = { prefix: string; body: string; label: string };
type ImportedRow = { row_seq: number; fact_id: string; task_text: string; workflow: string; original: string[] };

const MAX_LOGS = 800;

export function App() {
  const [config, setConfig] = useState<ExtConfig>(DEFAULT_CONFIG);
  const [draft, setDraft] = useState<ExtConfig>(DEFAULT_CONFIG);
  const [tab, setTab] = useState<'work' | 'config' | 'logs'>('work');
  const [logs, setLogs] = useState<LogEntry[]>([]);
  const [status, setStatus] = useState<'idle' | 'connecting' | 'online' | 'offline' | 'unauthorized'>('idle');
  const [state, setState] = useState<LoopState>(initialState() as unknown as LoopState);
  const [page, setPage] = useState<PageRead | null>(null);
  const [verdicts, setVerdicts] = useState<Record<string, Verdict>>({});
  const [adoption, setAdoption] = useState('adopt');
  const [rewritten, setRewritten] = useState('');
  const [explanation, setExplanation] = useState('');
  const [droppedLinks, setDroppedLinks] = useState<Record<string, boolean>>({});
  const [busy, setBusy] = useState(false);
  const [stats, setStats] = useState<{ submitted_today: number; total_tasks: number } | null>(null);
  const [imported, setImported] = useState<{ batchId: string; rows: ImportedRow[] } | null>(null);

  const bridge = useRef<PageBridge | null>(null);
  const ws = useRef<WsClient | null>(null);
  const api = useRef<Api | null>(null);
  const stateRef = useRef(state);
  const running = useRef(false);
  const batchRef = useRef<string | null>(null);
  stateRef.current = state;

  const log = (level: LogEntry['level'], msg: string) => {
    setLogs((prev) => {
      const next = [...prev, { at: new Date().toLocaleTimeString('zh-CN'), level, msg }];
      return next.length > MAX_LOGS ? next.slice(next.length - MAX_LOGS) : next;
    });
  };

  useEffect(() => {
    bridge.current = createPageBridge();
    loadConfig().then((cfg) => {
      setConfig(cfg);
      setDraft(cfg);
    });
    log('info', chromeAvailable() ? '拓展端已启动（真实 content script 可用）' : '预览模式：未检测到 chrome runtime，使用内置样例页');
  }, []);

  useEffect(() => {
    if (!config.appKey && !chromeAvailable()) {
      // 预览模式仍允许用演示 API，便于查看工作台
    }
    const fetchImpl = async (input: string, init?: RequestInit) => {
      if (bridge.current?.proxy) {
        const path = input.startsWith('http') ? new URL(input).pathname + new URL(input).search : input;
        const res = await bridge.current.proxy({
          method: init?.method ?? 'GET',
          path,
          body: init?.body ? JSON.parse(String(init.body)) : undefined,
          apiKey: config.appKey,
        });
        return { status: res.status, json: async () => res.body } as Response;
      }
      return fetch(input, init);
    };
    const client = createClient({
      mode: chromeAvailable() ? 'live' : 'demo',
      baseUrl: chromeAvailable() ? config.apiBase : '',
      apiKey: () => config.appKey,
      fetchImpl,
      demo: !chromeAvailable() ? createDemoAdapter() : undefined,
    });
    api.current = createApi(client);
  }, [config.apiBase, config.appKey]);

  const applyTask = (task: Task | null) => {
    setVerdicts({});
    setDroppedLinks({});
    if (task) {
      setAdoption(task.adoption_status ?? 'adopt');
      setRewritten(task.rewritten_claim ?? '');
      setExplanation(task.explanation ?? '');
      const judges: Record<string, Verdict> = {};
      for (const ev of task.evidence_links ?? []) {
        const v = judgeEvidence({ pageState: 'unchecked', hitResult: 'n/a', authority: ev.authority });
        judges[ev.content_id] = { prefix: v.prefix, body: v.body, label: '未探测' };
      }
      setVerdicts(judges);
      if (config.copilot) void probeEvidence(task);
    }
  };

  const setTask = (task: Task | null) => {
    stateRef.current = { ...stateRef.current, currentTask: task };
    setState(stateRef.current);
    applyTask(task);
  };

  const probeEvidence = async (task: Task) => {
    const b = bridge.current;
    if (!b) return;
    for (const ev of task.evidence_links ?? []) {
      try {
        const res = await b.judge(ev.raw_key_text ?? []);
        const v = judgeEvidence({ pageState: 'ok', hitResult: res.hitResult, authority: ev.authority });
        setVerdicts((prev) => ({
          ...prev,
          [ev.content_id]: { prefix: v.prefix, body: v.body, label: res.hitResult === 'n/a' ? '无 key' : `命中 ${res.hitResult}` },
        }));
        if (ws.current) {
          ws.current.send(
            'probe.report',
            makeProbeReport({
              taskId: task.task_id,
              clientMsgId: clientMsgId('cm_probe'),
              results: [{ content_id: ev.content_id, page_state: '', hit_result: res.hitResult }],
            }).payload,
          );
        }
        if (v.autoUnrelated && ev.feedback !== 'unrelated' && ws.current) {
          ws.current.send('feedback.submit', makeFeedback([{ task_id: task.task_id, content_id: ev.content_id, feedback: 'unrelated', source: 'copilot', reason: v.reason }]).payload);
          log('warn', `自动置无关：${ev.link}（${v.reason}）`);
        }
      } catch (err) {
        log('warn', `探测失败：${ev.link}（${err instanceof Error ? err.message : String(err)}）`);
      }
    }
  };

  const connectWs = (batchId: string) => {
    ws.current?.close();
    const url = config.apiBase.replace(/^http/, 'ws').replace(/\/+$/, '') + '/ws';
    const client = new WsClient({
      url,
      appKey: config.appKey,
      cursorKey: `msfv:cursor:${batchId}`,
      demo: !chromeAvailable(),
      onStatus: setStatus,
      onMessage: (msg) => {
        const result = applyEvent(stateRef.current, msg, batchId);
        setState(result.state as unknown as LoopState);
        if (result.otherWindow) log('info', '收到其他窗口事件，已忽略');
        if ((msg.type === 'task.created' || msg.type === 'task.updated') && result.applied) {
          setTask((msg.payload?.task ?? msg.payload) as Task);
        }
      },
    });
    client.connect();
    ws.current = client;
  };

  const submitTask = (batchId: string, read: PageRead) => {
    const payload = makeTaskSubmit({
      batchId,
      batchName: batchId,
      factId: read.factId ?? '',
      taskText: read.text ?? '',
      rigor: config.rigor,
      clientMsgId: clientMsgId(),
    });
    try {
      ws.current?.send(payload.type, payload.payload);
      log('info', `已提交 ${read.factId}（${batchId}）`);
    } catch (err) {
      void restSubmit(batchId, read, err);
    }
  };

  const restSubmit = async (batchId: string, read: PageRead, reason: unknown) => {
    if (!api.current) return;
    log('warn', `长连接不可用，改用 REST 提交：${reason instanceof Error ? reason.message : String(reason)}`);
    try {
      await api.current.batches.create({ batch_id: batchId, batch_name: batchId, rigor: config.rigor });
      await api.current.batches.intake(batchId, [{ fact_id: read.factId ?? '', task_text: read.text ?? '', row_seq: 1, workflow_raw: 'pending' }]);
      for (let i = 0; i < 20; i += 1) {
        const task = await api.current.tasks.byFact(batchId, read.factId ?? '');
        if (task.status === 'confirm_queued' || task.status === 'finish') {
          setTask(task as Task);
          return;
        }
        await new Promise((r) => setTimeout(r, 1500));
      }
      log('warn', 'REST 提交后 30 秒内未看到结果');
    } catch (err) {
      log('error', `REST 提交失败：${err instanceof Error ? err.message : String(err)}`);
    }
  };

  const start = async () => {
    if (!config.appKey && chromeAvailable()) {
      log('error', '请先在配置里填入应用 key');
      return;
    }
    setBusy(true);
    try {
      const read = await bridge.current!.read();
      setPage(read);
      if (!read.batchId) {
        log('error', '无法识别批次，请确认页面（页面标题应包含 _batch<id>_）');
        running.current = false;
        return;
      }
      batchRef.current = read.batchId;
      running.current = true;
      connectWs(read.batchId);
      submitTask(read.batchId, read);
      void refreshStats(read.batchId);
    } catch (err) {
      log('error', `读取页面失败：${err instanceof Error ? err.message : String(err)}`);
    } finally {
      setBusy(false);
    }
  };

  const stopOrResume = (type: 'batch.stop' | 'batch.resume') => {
    if (!batchRef.current || !ws.current) return;
    try {
      ws.current.send(type, { task: { batch_id: batchRef.current } });
      log('info', type === 'batch.stop' ? '已请求停止批次' : '已请求恢复批次');
    } catch (err) {
      log('error', `批次操作失败：${err instanceof Error ? err.message : String(err)}`);
    }
  };

  const refreshStats = async (batchId: string) => {
    if (!api.current) return;
    try {
      const out = await api.current.batches.stats(batchId);
      setStats({ submitted_today: out.submitted_today, total_tasks: out.total_tasks });
    } catch {
      /* 统计失败不打断工作台 */
    }
  };

  const submitReview = async (action: 'continue' | 'stop') => {
    const task = state.currentTask as Task | null;
    if (!task) return;
    setBusy(true);
    try {
      const keptLinks = (task.evidence_links ?? []).filter((ev) => !droppedLinks[ev.content_id]).map((ev) => ev.link);
      const write = await bridge.current!.write({
        adoptionStatus: adoption,
        rewrittenText: rewritten,
        explanation,
        evidenceLinks: keptLinks,
      });
      if (!write.ok) log('warn', `回填未完全通过：${write.failed.join('、')}`);
      const submit = await bridge.current!.submit(action);
      const { externalAction } = reviewActionFor({ action, accepted: submit.accepted });
      ws.current?.send('task.review', makeReview({ taskId: task.task_id, action: 'confirm', externalAction }).payload);
      if (submit.accepted) log('info', `提交成功：${task.fact_id}`);
      else log('warn', `提交未生效，标注任务落 confirm_retry：${task.fact_id}`);
      setState((prev) => ({ ...prev, currentTask: null, queue: prev.queue.filter((t) => t.task_id !== task.task_id) }));
      if (action === 'stop') running.current = false;
      else if (running.current) {
        const read = await bridge.current!.read();
        setPage(read);
        if (read.batchId && read.ready) submitTask(read.batchId, read);
      }
      if (batchRef.current) void refreshStats(batchRef.current);
    } catch (err) {
      log('error', `提交失败：${err instanceof Error ? err.message : String(err)}`);
    } finally {
      setBusy(false);
    }
  };

  const sendFeedback = (contentId: string, feedback: 'related' | 'unrelated', source: 'human' | 'copilot' = 'human') => {
    const task = state.currentTask as Task | null;
    if (!task || !ws.current) return;
    try {
      ws.current.send('feedback.submit', makeFeedback([{ task_id: task.task_id, content_id: contentId, feedback, source }]).payload);
      setVerdicts((prev) => ({ ...prev, [contentId]: { ...(prev[contentId] ?? { prefix: 'gray', body: 'gray', label: '' }), label: `${feedbackLabel(feedback)}（${source}）` } }));
    } catch (err) {
      log('error', `反馈失败：${err instanceof Error ? err.message : String(err)}`);
    }
  };

  const onFile = async (file: File) => {
    try {
      const wb = XLSX.read(await file.arrayBuffer(), { type: 'array' });
      const parsed = parseWorkbookRows(wb, {});
      setImported({ batchId: file.name.replace(/\.[^.]+$/, ''), rows: parsed.rows });
      log('info', `已解析 ${parsed.rows.length} 行（表头：${parsed.headers.join(' / ')}）`);
    } catch (err) {
      log('error', `解析失败：${err instanceof Error ? err.message : String(err)}`);
    }
  };

  const importToServer = async () => {
    if (!imported || !api.current) return;
    setBusy(true);
    try {
      await api.current.batches.create({
        batch_id: imported.batchId,
        batch_name: imported.batchId,
        rigor: config.rigor,
        queue_length: config.queueLength,
        preload_size: config.preloadSize,
      });
      const out = await api.current.batches.intake(
        imported.batchId,
        imported.rows.map((row) => ({ row_seq: row.row_seq, fact_id: row.fact_id, task_text: row.task_text, workflow_raw: row.workflow })),
      );
      batchRef.current = imported.batchId;
      log('info', `已入库 ${out.accepted_rows} 条到 ${out.batch_name}`);
    } catch (err) {
      log('error', `入库失败：${err instanceof Error ? err.message : String(err)}`);
    } finally {
      setBusy(false);
    }
  };

  const exportBatch = async () => {
    if (!api.current || !imported) return;
    setBusy(true);
    try {
      const after: Array<Record<string, unknown>> = [];
      let cursor = 0;
      for (;;) {
        const pageOut = await api.current.batches.exportData(imported.batchId, cursor, config.exportPageSize);
        if (!pageOut.seq_ok) throw new Error('seq_ok=false，拒绝生成');
        after.push(...pageOut.rows);
        if (pageOut.next_cursor === null) break;
        cursor = Number(pageOut.next_cursor);
      }
      const before = imported.rows.map((row) => ({
        row_seq: row.row_seq,
        fact_id: row.fact_id,
        task_text: row.task_text,
        adoption_status_display: '',
        explanation: '',
        rewritten_claim: '',
        evidence_links: [],
        workflow: row.workflow,
      }));
      const workbook = buildExportWorkbook({ beforeRows: before, afterRows: after });
      const blob = new Blob([workbookToBuffer(workbook)], { type: 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet' });
      const url = URL.createObjectURL(blob);
      const a = document.createElement('a');
      a.href = url;
      a.download = `${exportFileName()}.xlsx`;
      a.click();
      URL.revokeObjectURL(url);
      log('info', `已导出 ${after.length} 行`);
    } catch (err) {
      log('error', `导出失败：${err instanceof Error ? err.message : String(err)}`);
    } finally {
      setBusy(false);
    }
  };

  useEffect(() => {
    if (!chromeAvailable()) return;
    const listener = (msg: { __broker?: boolean; kind?: string; channel?: string; payload?: { action?: string } }) => {
      if (msg?.__broker && msg.kind === 'evt' && msg.channel === 'page' && msg.payload?.action === 'task.changed' && running.current) {
        void bridge.current!.read().then((read) => {
          setPage(read);
          if (read.batchId && read.ready) {
            batchRef.current = read.batchId;
            submitTask(read.batchId, read);
          }
        });
      }
    };
    chrome.runtime.onMessage.addListener(listener);
    return () => chrome.runtime.onMessage.removeListener(listener);
  }, [config.rigor]);

  const task = state.currentTask as Task | null;
  const progress = state.batch?.progress ?? 0;
  const writable = canWrite(state) || !chromeAvailable();
  const queuePreview = state.queue.slice(0, config.preloadSize);
  const evidence = task?.evidence_links ?? [];

  const statusLabel = {
    idle: '未连接',
    connecting: '连接中',
    online: '已连接',
    offline: '断线（只读）',
    unauthorized: 'key 无效',
  }[status];

  return (
    <div className="sp">
      <div className="sp-top">
        <h1 className="sp-title">多源事实核验</h1>
        <span className="sp-small">
          <span className={`dot dot-${status === 'online' ? 'online' : status === 'unauthorized' ? 'unauthorized' : status === 'connecting' ? 'connecting' : 'offline'}`} />
          {statusLabel}
        </span>
        {batchRef.current && <Badge tone="signal">{batchRef.current}</Badge>}
        <span style={{ flex: 1 }} />
        <Badge tone="muted">{config.source === 'page' ? '页面模式' : 'xlsx 模式'}</Badge>
      </div>

      <div className="sp-tabs">
        {(['work', 'config', 'logs'] as const).map((t) => (
          <button key={t} type="button" className={`sp-tab${tab === t ? ' active' : ''}`} onClick={() => setTab(t)}>
            {t === 'work' ? '工作台' : t === 'config' ? '配置' : '日志'}
          </button>
        ))}
      </div>

      {!writable && <Banner kind="warn">断线中：只读，提交与批次操作已禁用；重连后自动解除。</Banner>}
      {status === 'unauthorized' && <Banner kind="error">key 无效或已禁用，请在配置里重新填入应用 key。</Banner>}

      {tab === 'work' && (
        <>
          <div className="sp-actions">
            <button type="button" className="btn" onClick={start} disabled={busy || (config.source === 'page' && !writable)}>
              开始
            </button>
            <button type="button" className="btn btn-ghost" onClick={() => stopOrResume('batch.stop')} disabled={!writable}>
              停止
            </button>
            <button type="button" className="btn btn-ghost" onClick={() => stopOrResume('batch.resume')} disabled={!writable}>
              恢复
            </button>
            <span style={{ flex: 1 }} />
            <span className="sp-small">今日提交 {stats?.submitted_today ?? 0}</span>
          </div>

          <div className="stat-row">
            <div className="stat">
              <span className="stat-label">进度</span>
              <span className="stat-value">{Math.round(progress * 100)}%</span>
              <span className="stat-hint">
                完成 {state.batch?.counts?.finish ?? 0} / {state.batch?.counts?.total ?? stats?.total_tasks ?? 0} · 失败 {state.batch?.counts?.failed ?? 0}
              </span>
            </div>
            <div className="stat">
              <span className="stat-label">队列</span>
              <span className="stat-value">{state.queue.length}</span>
              <span className="stat-hint">预览 {queuePreview.length} / {config.preloadSize}</span>
            </div>
          </div>

          {config.source === 'xlsx' && (
            <Card title="xlsx 导入导出">
              <input type="file" accept=".xlsx,.xls,.csv" onChange={(e) => e.target.files?.[0] && void onFile(e.target.files[0])} />
              {imported && (
                <p className="sp-small">
                  {imported.batchId} · {imported.rows.length} 行
                </p>
              )}
              <div className="sp-actions">
                <button type="button" className="btn" onClick={importToServer} disabled={!imported || busy}>
                  导入到批次
                </button>
                <button type="button" className="btn btn-ghost" onClick={exportBatch} disabled={!imported || busy}>
                  导出双 sheet
                </button>
              </div>
              {!imported && <p className="sp-small">支持表头自动匹配；空陈述与筛选外的行不会入库。</p>}
            </Card>
          )}

          {!task && <p className="sp-small">还没有标注任务。{config.source === 'page' ? '在作业页点「开始」读取当前题目。' : '先导入 xlsx。'}</p>}

          {task && (
            <Card title={`${task.fact_id}${task.row_seq != null ? ` · 行 ${task.row_seq}` : ''}`}>
              <div className="sp-top" style={{ marginBottom: 6 }}>
                <Stamp tone={task.adoption_status === 'adopt' ? 'good' : task.adoption_status === 'rewrite' ? 'warn' : 'muted'}>{adoptionLabel(task.adoption_status)}</Stamp>
                <Badge tone="neutral">{stateForStatus(task.status ?? '') === 'pending' ? '待处理' : task.status}</Badge>
              </div>
              <p className="sp-task-text">{task.task_text}</p>

              <div className="sp-small" style={{ marginTop: 8 }}>证据（前缀=来源，正文=命中）</div>
              {evidence.map((ev) => (
                <div key={ev.content_id} className={`evidence-row prefix-${verdicts[ev.content_id]?.prefix ?? 'gray'}`}>
                  <div className="sp-top">
                    <a className="evidence-link" href={ev.link} target="_blank" rel="noreferrer noopener">
                      {ev.link}
                    </a>
                    <Badge tone={ev.authority ? 'good' : 'muted'}>{ev.authority ? '权威（辅助）' : '非权威'}</Badge>
                    <span className={`evidence-body body-${verdicts[ev.content_id]?.body ?? 'gray'}`}>{verdicts[ev.content_id]?.label ?? '未探测'}</span>
                  </div>
                  <div className="sp-actions">
                    <button type="button" className="btn btn-ghost btn-sm" onClick={() => sendFeedback(ev.content_id, 'related')}>
                      相关
                    </button>
                    <button type="button" className="btn btn-ghost btn-sm" onClick={() => sendFeedback(ev.content_id, 'unrelated')}>
                      无关
                    </button>
                    <label className="sp-small">
                      <input
                        type="checkbox"
                        checked={!droppedLinks[ev.content_id]}
                        onChange={(e) => setDroppedLinks((prev) => ({ ...prev, [ev.content_id]: !e.target.checked }))}
                      />
                      写入平台
                    </label>
                  </div>
                </div>
              ))}

              <div className="sep" />
              <Field label="采纳情况">
                <select value={adoption} onChange={(e) => setAdoption(e.target.value)}>
                  <option value="adopt">采纳</option>
                  <option value="rewrite">改写</option>
                  <option value="undetermined">无法确定</option>
                  <option value="no_need">无需查证</option>
                  <option value="ambiguous">语义不明</option>
                </select>
              </Field>
              <Field label="改写后陈述（仅改写时写入平台）">
                <textarea value={rewritten} onChange={(e) => setRewritten(e.target.value)} />
              </Field>
              <Field label="查证说明">
                <textarea value={explanation} onChange={(e) => setExplanation(e.target.value)} />
              </Field>
              <div className="sp-actions">
                <button type="button" className="btn" onClick={() => void submitReview('continue')} disabled={busy || !writable}>
                  回填并提交继续
                </button>
                <button type="button" className="btn btn-ghost" onClick={() => void submitReview('stop')} disabled={busy || !writable}>
                  回填并提交停止
                </button>
              </div>
            </Card>
          )}

          {queuePreview.length > 1 && (
            <Card title="预览队列">
              <ul className="prose-list">
                {queuePreview.map((item) => (
                  <li key={item.task_id}>
                    {item.fact_id} · {String(item.task_text ?? '').slice(0, 40)}
                  </li>
                ))}
              </ul>
            </Card>
          )}

          {page && (
            <p className="sp-small">
              页面读取：batch {page.batchId ?? '未识别'} · fact {page.factId ?? '未识别'} · {page.ready ? '三张卡片就绪' : '卡片不完整'}
            </p>
          )}
        </>
      )}

      {tab === 'config' && (
        <ConfigPanel
          draft={draft}
          setDraft={setDraft}
          onSave={async () => {
            setConfig(draft);
            await saveConfig(draft);
            log('info', '配置已保存');
          }}
          onClear={async () => {
            await clearLocalData();
            setDraft(DEFAULT_CONFIG);
            setConfig(DEFAULT_CONFIG);
            log('warn', '已清除本地数据（key 与偏好）');
          }}
        />
      )}

      {tab === 'logs' && (
        <>
          <div className="sp-actions">
            <button type="button" className="btn btn-ghost btn-sm" onClick={() => setLogs([])}>
              清空
            </button>
            <button type="button" className="btn btn-ghost btn-sm" onClick={() => void navigator.clipboard?.writeText(logs.map((l) => `[${l.at}] ${l.level} ${l.msg}`).join('\n')).catch(() => {})}>
              复制
            </button>
            <span className="sp-small">上限 {MAX_LOGS} 条</span>
          </div>
          <div className="sp-log">
            {logs.length === 0 && <span className="sp-small">暂无日志</span>}
            {logs.map((l, i) => (
              <span key={i} className={l.level}>
                [{l.at}] {l.msg}
              </span>
            ))}
          </div>
        </>
      )}
    </div>
  );
}

function ConfigPanel({
  draft,
  setDraft,
  onSave,
  onClear,
}: {
  draft: ExtConfig;
  setDraft: (next: ExtConfig) => void;
  onSave: () => void;
  onClear: () => void;
}) {
  const set = <K extends keyof ExtConfig>(key: K, value: ExtConfig[K]) => setDraft({ ...draft, [key]: value });
  return (
    <>
      <Card title="连接">
        <Field label="后端地址" hint="拓展只持有用户 key，模型调用一律走后端">
          <input type="text" value={draft.apiBase} onChange={(e) => set('apiBase', e.target.value)} />
        </Field>
        <Field label="应用 key" hint="存 chrome.storage.local，不跨设备同步">
          <input type="password" value={draft.appKey} onChange={(e) => set('appKey', e.target.value)} placeholder="ak_live_…" />
        </Field>
        <Field label="数据源">
          <select value={draft.source} onChange={(e) => set('source', e.target.value as ExtConfig['source'])}>
            <option value="page">页面采集</option>
            <option value="xlsx">xlsx 表格</option>
          </select>
        </Field>
        <Field label="严谨档">
          <select value={draft.rigor} onChange={(e) => set('rigor', e.target.value as ExtConfig['rigor'])}>
            <option value="full">严谨</option>
            <option value="norm">标准</option>
            <option value="lite">简洁</option>
          </select>
        </Field>
      </Card>

      <Card title="队列参数（随批次保存，服务端据此调度）">
        <div className="sp-grid">
          <Field label="queueLength">
            <input type="number" min={1} max={200} value={draft.queueLength} onChange={(e) => set('queueLength', Number(e.target.value))} />
          </Field>
          <Field label="preloadSize">
            <input type="number" min={1} max={20} value={draft.preloadSize} onChange={(e) => set('preloadSize', Number(e.target.value))} />
          </Field>
          <Field label="exportPageSize">
            <input type="number" min={100} max={2000} value={draft.exportPageSize} onChange={(e) => set('exportPageSize', Number(e.target.value))} />
          </Field>
          <Field label="选择器版本" hint="只读；服务端下发生效">
            <input type="text" value={String(draft.selectorsVersion)} readOnly />
          </Field>
        </div>
      </Card>

      <Card title="辅助判定">
        <label className="checkbox">
          <input type="checkbox" checked={draft.copilot} onChange={(e) => set('copilot', e.target.checked)} />
          开启 copilot 探测（只读 DOM，不上报整页）
        </label>
        <label className="checkbox">
          <input type="checkbox" checked={draft.autoSubmit} onChange={(e) => set('autoSubmit', e.target.checked)} />
          自动提交间隔（默认关闭）
        </label>
        <p className="sp-small">人工反馈优先，自动判定不覆盖人工结论；下载类、登录页与无 key 的证据不自动置无关。</p>
      </Card>

      <div className="sp-actions">
        <button type="button" className="btn" onClick={onSave}>
          保存配置
        </button>
        <button type="button" className="btn btn-danger-ghost" onClick={onClear}>
          清除本地数据
        </button>
      </div>
      {!chromeAvailable() && <Loading label="预览模式：无 chrome runtime，使用样例页与演示 API" />}
    </>
  );
}
