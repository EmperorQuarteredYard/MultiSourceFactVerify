/**
 * Tasks and items (05 §1.6). Only the four user states are displayed; the
 * `state=` filter goes to the server so cursor pages contain only matches.
 */
import { useEffect, useState } from 'react';
import { useApp, errorText } from '../context';
import { navigate } from '../router';
import {
  AdoptionBadge, Card, Empty, ErrorBanner, PageHead, StateBadge, Stat, TaskBadge,
  RIGOR_LABEL, relTime, userStateOf, useConfirmDialog,
} from '../../../shared/ui/kit';
import { QuotaNote } from './keys';

interface TaskCounts {
  total: number;
  queued: number;
  verifying: number;
  ready: number;
  blocked: number;
  failed: number;
  submitted: number;
  archived: number;
}

interface Task {
  task_id: string;
  external_task_id: string;
  source: string;
  status: string;
  rigor: string;
  total_items: number;
  progress?: number;
  counts?: TaskCounts;
  created_at: string;
  updated_at: string;
}

interface Item {
  item_id: string;
  task_id: string;
  fact_id: string;
  claim_text: string;
  status: string;
  state?: string;
  adoption_status: string;
  rewritten_claim: string;
  explanation: string;
  evidence_links: Array<{ url: string; raw_key_text: string[]; authority: boolean }>;
  illusion: { content?: Array<{ fact_point: string; verification_note: { head: string; content: Evidence[]; tail: string } }> } | null;
  version: number;
  row_seq?: number;
}

interface Evidence {
  content_id: string;
  link: string;
  raw_key_text: string[];
  authority: boolean;
  feedback: string;
}

const STATE_TABS = [
  { v: '', l: '全部' },
  { v: 'processing', l: '处理中' },
  { v: 'pending', l: '待处理' },
  { v: 'done', l: '已完成' },
  { v: 'archived', l: '已归档' },
];

export function TasksPage({ stateFilter }: { stateFilter: string }) {
  const { app, balance } = useApp();
  const [tasks, setTasks] = useState<Task[] | null>(null);
  const [error, setError] = useState<unknown>(null);

  useEffect(() => {
    let cancelled = false;
    (async () => {
      try {
        const data = await app.client.request<{ tasks: Task[] }>('GET', '/tasks?limit=50');
        // `GET /tasks` returns summary fields only; progress and counts live on
        // the detail endpoint (06 §2.3).
        const full = await Promise.all(
          data.tasks.map((t) =>
            app.client.request<Task>('GET', `/tasks/${encodeURIComponent(t.task_id)}`).catch(() => t),
          ),
        );
        if (!cancelled) {
          setTasks(full);
          setError(null);
        }
      } catch (err) {
        if (!cancelled) setError(err);
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [app]);

  const rows = (tasks || []).filter((t) => (stateFilter ? taskStateMatches(t, stateFilter) : true));

  /** 05 §1.5 critical rule needs the task's remaining rows, so it is per-task. */
  function moneyRisk(t: Task): boolean {
    if (!balance || !t.counts) return false;
    const remaining = t.counts.queued + t.counts.verifying + t.counts.ready;
    return remaining > 0 && balance.balance < remaining * balance.thresholds.critical_estimated;
  }

  return (
    <>
      <PageHead title="任务与条目" sub={tasks ? `共 ${tasks.length} 个任务` : '加载中…'} />
      <ErrorBanner error={error} />
      <QuotaNote />
      <div className="row" style={{ marginBottom: 10 }}>
        <span className="small muted">筛选：</span>
        <div className="segmented">
          {STATE_TABS.slice(0, 4).map((opt) => (
            <button
              key={opt.v}
              className={stateFilter === opt.v ? 'on' : ''}
              onClick={() => navigate(`#/tasks${opt.v ? `?state=${opt.v}` : ''}`)}
            >
              {opt.l}
            </button>
          ))}
        </div>
        <span className="spacer" />
        <a className="btn" href="#/upload">
          上传 xlsx
        </a>
      </div>
      {rows.length ? (
        <Card flush>
          <table>
            <thead>
              <tr>
                <th>外部任务</th>
                <th>来源</th>
                <th>状态</th>
                <th>档位</th>
                <th>进度</th>
                <th className="num">条目</th>
                <th>失败/待处理</th>
                <th>更新</th>
              </tr>
            </thead>
            <tbody>
              {rows.map((t) => (
                <tr key={t.task_id} style={{ cursor: 'pointer' }} onClick={() => navigate(`#/tasks/${t.task_id}`)}>
                  <td>
                    <div className="mono">{t.external_task_id || t.task_id}</div>
                    {moneyRisk(t) && (
                      <BadgeLike>可能中断</BadgeLike>
                    )}
                  </td>
                  <td>
                    <span className="chip">{t.source === 'xlsx' ? 'xlsx' : 'page'}</span>
                  </td>
                  <td>
                    <TaskBadge status={t.status} />
                  </td>
                  <td>{RIGOR_LABEL[t.rigor] || t.rigor}</td>
                  <td style={{ minWidth: 120 }}>
                    <div className="progress">
                      <i style={{ width: `${Math.round((t.progress || 0) * 100)}%` }} />
                    </div>
                    <span className="small faint">{Math.round((t.progress || 0) * 100)}%</span>
                  </td>
                  <td className="num">{t.total_items || 0}</td>
                  <td>
                    {t.counts ? (
                      <span className="small">
                        {t.counts.failed} 失败 · {t.counts.blocked} 阻塞
                      </span>
                    ) : (
                      <span className="faint">—</span>
                    )}
                  </td>
                  <td className="small">{relTime(t.updated_at)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </Card>
      ) : (
        <Card>
          <Empty>没有符合条件的任务</Empty>
        </Card>
      )}
    </>
  );
}

function BadgeLike({ children }: { children: React.ReactNode }) {
  return <span className="badge warn" style={{ marginTop: 3 }}>{children}</span>;
}

function taskStateMatches(task: Task, state: string): boolean {
  if (!task.counts) return false;
  if (state === 'processing') return task.counts.queued + task.counts.verifying > 0;
  if (state === 'pending') return task.counts.blocked + task.counts.failed > 0;
  if (state === 'done') return task.counts.total > 0 && task.counts.submitted + task.counts.archived === task.counts.total;
  return false;
}

// ---- Task detail --------------------------------------------------------

export function TaskDetailPage({ taskId, stateFilter }: { taskId: string; stateFilter: string }) {
  const { app, toast } = useApp();
  const [task, setTask] = useState<Task | null>(null);
  const [stats, setStats] = useState<{ submitted_today: number; total_items: number } | null>(null);
  const [items, setItems] = useState<Item[] | null>(null);
  const [error, setError] = useState<unknown>(null);

  useEffect(() => {
    let cancelled = false;
    (async () => {
      try {
        const enc = encodeURIComponent(taskId);
        const [t, s, page] = await Promise.all([
          app.client.request<Task>('GET', `/tasks/${enc}`),
          app.client.request<{ submitted_today: number; total_items: number }>('GET', `/tasks/${enc}/stats`),
          // The four-state filter goes to the server (05 §1.6, 06 §2.3).
          app.client.request<{ items: Item[] }>(
            'GET',
            `/tasks/${enc}/items?limit=200${stateFilter ? `&state=${encodeURIComponent(stateFilter)}` : ''}`,
          ),
        ]);
        if (cancelled) return;
        setTask(t);
        setStats(s);
        setItems(page.items || []);
        setError(null);
      } catch (err) {
        if (!cancelled) setError(err);
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [app, taskId, stateFilter]);

  const shown = (items || []).filter((it) => (stateFilter ? userStateOf(it) === stateFilter : true));

  return (
    <>
      <PageHead
        title={`任务 ${task?.external_task_id || taskId}`}
        sub={task ? `来源 ${task.source} · 档位 ${RIGOR_LABEL[task.rigor] || task.rigor}` : '加载中…'}
      />
      <ErrorBanner error={error} />
      {task && (
        <div className="grid cols-4" style={{ marginBottom: 14 }}>
          <Stat label="进度" value={`${Math.round((task.progress || 0) * 100)}%`} hint="submitted+archived / total" />
          <Stat label="今日提交" value={String(stats?.submitted_today ?? '—')} hint="GET /tasks/{id}/stats" />
          <Stat label="条目总数" value={String(task.counts ? task.counts.total : stats?.total_items ?? 0)} />
          <Stat
            label="待处理"
            value={String(task.counts ? task.counts.failed + task.counts.blocked : 0)}
            hint="失败 + 阻塞，不计入进度"
          />
        </div>
      )}
      <div className="row" style={{ marginBottom: 10 }}>
        <span className="small muted">按用户态筛选：</span>
        <div className="segmented">
          {STATE_TABS.map((opt) => (
            <button
              key={opt.v}
              className={stateFilter === opt.v ? 'on' : ''}
              onClick={() => navigate(`#/tasks/${taskId}${opt.v ? `?state=${opt.v}` : ''}`)}
            >
              {opt.l}
            </button>
          ))}
        </div>
        <span className="spacer" />
        <button
          className="small"
          onClick={() => {
            if (task?.source !== 'xlsx') {
              toast('page 模式没有导出（02 §1.6）', 'error');
              return;
            }
            toast('已在客户端生成 xlsx（演示不落盘）', 'ok');
          }}
        >
          {task?.source === 'xlsx' ? '导出 xlsx' : '导出（仅 xlsx 模式）'}
        </button>
      </div>
      <Card flush>
        {shown.length ? (
          <table>
            <thead>
              <tr>
                <th>row</th>
                <th>Fact ID</th>
                <th>陈述</th>
                <th>用户态</th>
                <th>采纳情况</th>
                <th>证据</th>
                <th>更新</th>
              </tr>
            </thead>
            <tbody>
              {shown.map((it) => (
                <tr key={it.item_id} style={{ cursor: 'pointer' }} onClick={() => navigate(`#/items/${it.item_id}`)}>
                  <td className="num">{it.row_seq ?? '—'}</td>
                  <td className="mono">{it.fact_id}</td>
                  <td>
                    <div style={{ maxWidth: 420 }}>{it.claim_text || <span className="faint">（详情页可见）</span>}</div>
                  </td>
                  <td>
                    <StateBadge item={it} />
                  </td>
                  <td>
                    <AdoptionBadge value={it.adoption_status} />
                  </td>
                  <td className="num">{(it.evidence_links || []).length}</td>
                  <td className="small">{it.version ? `v${it.version}` : '—'}</td>
                </tr>
              ))}
            </tbody>
          </table>
        ) : (
          <Empty>该筛选下没有条目</Empty>
        )}
      </Card>
    </>
  );
}

// ---- Item detail --------------------------------------------------------

export function ItemPage({ itemId }: { itemId: string }) {
  const { app, toast } = useApp();
  const [item, setItem] = useState<Item | null>(null);
  const [error, setError] = useState<unknown>(null);
  const [adoption, setAdoption] = useState('');
  const [rewritten, setRewritten] = useState('');
  const [explanation, setExplanation] = useState('');
  const [links, setLinks] = useState('');
  const { confirm, dialog } = useConfirmDialog();

  async function load() {
    try {
      const got = await app.client.request<Item>('GET', `/items/${encodeURIComponent(itemId)}`);
      setItem(got);
      setAdoption(got.adoption_status || '');
      setRewritten(got.rewritten_claim || '');
      setExplanation(got.explanation || '');
      setLinks((got.evidence_links || []).map((l) => l.url).join('\n'));
      setError(null);
    } catch (err) {
      setError(err);
    }
  }

  useEffect(() => {
    void load();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [itemId]);

  if (!item) {
    return (
      <>
        <PageHead title="条目" sub={itemId} />
        <ErrorBanner error={error} />
        {!error && <Card>加载中…</Card>}
      </>
    );
  }

  async function save() {
    if (adoption === 'rewrite' && !rewritten.trim()) {
      toast('改写结论必须填写改写后的陈述', 'error');
      return;
    }
    const body: Record<string, unknown> = {
      rewritten_claim: rewritten,
      explanation,
      evidence_links: links.split('\n').map((s) => s.trim()).filter(Boolean),
    };
    if (adoption) body.adoption_status = adoption;
    try {
      await app.client.request('PATCH', `/items/${encodeURIComponent(item!.item_id)}`, body);
      toast('已保存，所有读取路径立即生效', 'ok');
      await load();
    } catch (err) {
      toast(errorText(err), 'error');
    }
  }

  async function retry() {
    try {
      await app.client.request('POST', `/items/${encodeURIComponent(item!.item_id)}/retry`);
      toast('已重新入队（不重复计费）', 'ok');
      await load();
    } catch (err) {
      toast(errorText(err), 'error');
    }
  }

  async function recheck() {
    const ok = await confirm({
      title: '重新核查',
      message: '会生成新的当前版本并重新计费，原条目转为历史版本保留，便于对比。继续？',
      okLabel: '重新核查',
      danger: false,
    });
    if (!ok) return;
    try {
      const res = await app.client.request<{ item_id: string }>('POST', `/items/${encodeURIComponent(item!.item_id)}/recheck`);
      toast(`已创建 ${res.item_id}`, 'ok');
      navigate(`#/items/${res.item_id}`);
    } catch (err) {
      toast(errorText(err), 'error');
    }
  }

  async function remove() {
    const ok = await confirm({
      title: '删除条目',
      message: '删除后条目不再出现在任务里；若存在历史版本，会自动恢复上一版。',
      okLabel: '删除',
    });
    if (!ok) return;
    try {
      await app.client.request('DELETE', `/items/${encodeURIComponent(item!.item_id)}`);
      toast('已删除', 'ok');
      navigate(`#/tasks/${item!.task_id}`);
    } catch (err) {
      toast(errorText(err), 'error');
    }
  }

  return (
    <>
      <PageHead title={`条目 ${item.fact_id}`} sub={`任务 ${item.task_id} · 版本 v${item.version}`} />
      <ErrorBanner error={error} />
      <Card>
        <div className="row">
          <StateBadge item={item} />
          <AdoptionBadge value={item.adoption_status} />
          <span className="spacer" />
          <button className="small" onClick={() => navigate(`#/tasks/${item.task_id}`)}>
            返回任务
          </button>
        </div>
        <p className="claim-text" style={{ marginTop: 10 }}>
          {item.claim_text || '（无陈述原文）'}
        </p>
        {item.rewritten_claim && (
          <div>
            <div className="small muted">改写后陈述</div>
            <p>{item.rewritten_claim}</p>
          </div>
        )}
      </Card>

      <Card title="查证说明">
        <p className="small faint">说明由论证拼装，但不建立「哪条链接支撑哪句话」的逐条对应（B5）。</p>
        <div className="explanation">{item.explanation || '（暂无）'}</div>
      </Card>

      <Card title="证据">
        <p className="small faint">
          页面可达性与 raw_key_text 命中在拓展端校验；此处只展示服务端给出的权威性，且它只作辅助判断（B3、B8）。
        </p>
        <EvidenceBlock item={item} onOpen={(ev) => toast(`演示：真实环境会打开 ${ev.link}`)} />
      </Card>

      <Card title="人工编辑">
        <p className="small faint">保存会写入人工版本并记审计；说明文本会经过一次免费润色（Q2）。</p>
        <label className="field">
          <span>采纳情况</span>
          <select value={adoption} onChange={(e) => setAdoption(e.target.value)}>
            <option value="">（不修改）</option>
            {['adopt', 'rewrite', 'undetermined', 'no_need', 'ambiguous'].map((v) => (
              <option key={v} value={v}>
                {v}
              </option>
            ))}
          </select>
        </label>
        <label className="field">
          <span>改写后陈述（仅「改写」时必填）</span>
          <textarea value={rewritten} onChange={(e) => setRewritten(e.target.value)} />
        </label>
        <label className="field">
          <span>查证说明</span>
          <textarea value={explanation} onChange={(e) => setExplanation(e.target.value)} style={{ minHeight: 120 }} />
        </label>
        <label className="field">
          <span>证据链接（每行一条）</span>
          <textarea value={links} onChange={(e) => setLinks(e.target.value)} placeholder="每行一条" />
        </label>
        <div className="row">
          <button className="primary" onClick={save}>
            保存修改
          </button>
        </div>
      </Card>

      <Card title="其它操作">
        <div className="row">
          <button onClick={retry}>重试</button>
          <button onClick={recheck}>重新核查</button>
          <button className="danger" onClick={remove}>
            删除
          </button>
        </div>
      </Card>
      {dialog}
    </>
  );
}

function EvidenceBlock({ item, onOpen }: { item: Item; onOpen: (ev: Evidence) => void }) {
  const sections = item.illusion?.content || [];
  if (!sections.length) return <p className="faint small">没有证据项。</p>;
  return (
    <div>
      {sections.map((section, i) => (
        <div key={i}>
          <div className="fact-point">子事实点：{section.fact_point}</div>
          <div className="note-block">
            {section.verification_note.head && <div className="note-head">{section.verification_note.head}</div>}
            {(section.verification_note.content || []).map((ev) => (
              <div key={ev.content_id} className="evidence-line">
                <span className={`auth ${ev.authority ? 'true' : 'false'}`}>{ev.authority ? '权威' : '非权威'}</span>{' '}
                <a href={ev.link} target="_blank" rel="noreferrer" onClick={(e) => { e.preventDefault(); onOpen(ev); }}>
                  {ev.link}
                </a>{' '}
                {ev.raw_key_text.length ? (
                  <span className="evidence-raw">{ev.raw_key_text.join(' / ')}</span>
                ) : (
                  <span className="faint">无原文锚点</span>
                )}
              </div>
            ))}
            {section.verification_note.tail && <div className="note-tail">{section.verification_note.tail}</div>}
          </div>
        </div>
      ))}
      <p className="small faint" style={{ marginTop: 8 }}>
        证据 {item.evidence_links.length} 条
      </p>
    </div>
  );
}
