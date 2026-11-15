/**
 * Side panel views (03 §1): workbench, sample page, config, logs.
 *
 * The panel is narrow, so these are plain stacked sections rather than the
 * user site's tables. Every display rule (user states, evidence tones, read-only
 * when offline) comes from the shared kit.
 */
import { useEffect, useRef, useState } from 'react';
import { ADOPTION } from '../../../web/shared/mock/world';
import type { PanelApi, PanelItem } from './panel';
import {
  AdoptionBadge, Badge, Card, Empty, ErrorBanner, StateBadge, RIGOR_LABEL, fmtTime,
} from '../../../web/shared/ui/kit';
import type { ProbeResult } from './bridge';

function PhaseLabel({ phase }: { phase: string }) {
  return <>{({ idle: '未开始', connecting: '连接中', online: '在线', offline: '离线' } as Record<string, string>)[phase] || phase}</>;
}

function StatusBar({ panel }: { panel: PanelApi }) {
  const tone = panel.phase === 'online' ? 'ok' : panel.phase === 'connecting' ? 'warn' : 'danger';
  return (
    <div className="status-bar">
      <span className="breath" />
      <span>
        <PhaseLabel phase={panel.phase} />
      </span>
      <span className="faint small">{panel.detail}</span>
      <span className="spacer" />
      {panel.phase !== 'online' && <Badge tone="warn">只读</Badge>}
      {tone === 'ok' ? null : null}
    </div>
  );
}

/** One evidence row: reachability prefix, raw_key_text body, manual feedback. */
function EvidenceLine({
  ev, probe, onFeedback, onOpen,
}: {
  ev: any;
  probe?: ProbeResult;
  onFeedback: (ev: any, feedback: string) => void;
  onOpen: (ev: any) => void;
}) {
  // 03 §4.5: colour is never the only carrier — every tone has a label.
  const state = probe?.state || 'opening';
  const hit = probe?.hit?.result || 'n/a';
  const stateText: Record<string, string> = {
    opening: '打开中',
    ok: '可达',
    error: '打不开',
    error_custom: '自定义 502',
    redirect_home: '跳首页',
    download: '下载页',
    login_required: '需登录',
  };
  const hitText: Record<string, string> = { all: '全部命中', partial: '部分命中', none: '未命中', 'n/a': '无锚点' };
  const tone = state !== 'ok' && state !== 'opening' ? 'danger' : hit === 'none' ? 'danger' : hit === 'partial' ? 'warn' : 'ok';

  return (
    <div className="evidence-line">
      <span className={`auth ${ev.authority ? 'true' : 'false'}`}>{ev.authority ? '权威' : '非权威'}</span>{' '}
      <Badge tone={tone}>{stateText[state] || state}</Badge>{' '}
      <a href={ev.link} target="_blank" rel="noreferrer" onClick={(e) => { e.preventDefault(); onOpen(ev); }}>
        {ev.link}
      </a>{' '}
      <span className="small faint">{hitText[hit] || hit}</span>
      {ev.raw_key_text?.length ? <span className="evidence-raw">{ev.raw_key_text.join(' / ')}</span> : null}
      <span className="spacer" />
      <button className="small ghost" onClick={() => onFeedback(ev, 'related')}>
        相关
      </button>
      <button className="small ghost" onClick={() => onFeedback(ev, 'unrelated')}>
        无关
      </button>
    </div>
  );
}

function ItemCard({ panel }: { panel: PanelApi }) {
  const it = panel.currentItem();
  if (!it) {
    return (
      <Card>
        <p className="muted">还没有条目</p>
        <p className="small faint">
          {panel.app.client.live
            ? '点「绑定当前标签页」绑定作业平台，再点「开始 / 抢下一题」。'
            : '点击「开始 / 抢下一题」从样例页读取题目并提交。'}
        </p>
      </Card>
    );
  }
  const editing = panel.editing === it.item_id;
  const lines = (it.illusion?.content || []).flatMap((sec: any) =>
    (sec.verification_note?.content || []).map((ev: any) => ({ ev, section: sec })),
  );

  return (
    <div className="item-card">
      <div className="ic-head">
        <Badge tone="info">Fact {it.fact_id}</Badge>
        <span className="ids small">task {it.task_id}</span>
        <span className="spacer" />
        <StateBadge item={it} />
        <button className="small ghost" onClick={() => panel.setEditing(editing ? null : it.item_id)}>
          {editing ? '收起编辑' : '编辑'}
        </button>
      </div>
      <div className="ic-body">
        <p className="claim-text">{it.claim_text || '（陈述由页面读取）'}</p>
        {it.adoption_status ? (
          <div className="row tight" style={{ marginBottom: 8 }}>
            <span className="small muted">采纳：</span>
            <AdoptionBadge value={it.adoption_status} />
          </div>
        ) : (
          <p className="small faint">核查中…</p>
        )}
        {it.rewritten_claim && (
          <div style={{ marginBottom: 8 }}>
            <div className="small muted">改写后</div>
            <p style={{ fontSize: 13 }}>{it.rewritten_claim}</p>
          </div>
        )}

        {lines.length ? (
          <div>
            <div className="row" style={{ margin: '6px 0' }}>
              <span className="small muted">证据</span>
              <span className="spacer" />
              <button className="small ghost" onClick={() => panel.openEvidenceGroup(it)}>
                打开证据组
              </button>
              <button className="small ghost" onClick={() => panel.closeEvidenceGroup(it)}>
                关闭
              </button>
            </div>
            {lines.map(({ ev }: { ev: any }) => (
              <EvidenceLine
                key={ev.content_id}
                ev={ev}
                probe={panel.probe[ev.content_id]}
                onFeedback={panel.sendFeedback}
                onOpen={() => panel.openEvidenceGroup(it)}
              />
            ))}
          </div>
        ) : null}

        {it.explanation && (
          <div style={{ marginTop: 8 }}>
            <div className="small muted">查证说明</div>
            <div className="explanation" style={{ fontSize: 12.5 }}>
              {it.explanation}
            </div>
          </div>
        )}

        {editing && <EditForm panel={panel} item={it} />}

        <div className="row" style={{ marginTop: 10 }}>
          <button
            className="primary"
            disabled={!panel.connected || panel.reviewBusy || !it.adoption_status}
            onClick={() => panel.review('continue')}
          >
            提交并继续
          </button>
          <button
            disabled={!panel.connected || panel.reviewBusy || !it.adoption_status}
            onClick={() => panel.review('stop')}
          >
            提交并停止
          </button>
        </div>
      </div>
    </div>
  );
}

function EditForm({ panel, item }: { panel: PanelApi; item: PanelItem }) {
  const [adoption, setAdoption] = useState(item.adoption_status || '');
  const [rewritten, setRewritten] = useState(item.rewritten_claim || '');
  const [explanation, setExplanation] = useState(item.explanation || '');
  const [links, setLinks] = useState((item.evidence_links || []).map((l) => l.url).join('\n'));

  return (
    <div style={{ marginTop: 10, paddingTop: 10, borderTop: '1px dashed var(--border)' }}>
      <label className="field">
        <span>采纳情况</span>
        <select value={adoption} onChange={(e) => setAdoption(e.target.value)}>
          {ADOPTION.map((a) => (
            <option key={a.value} value={a.value}>
              {a.label}
            </option>
          ))}
        </select>
      </label>
      <label className="field">
        <span>改写后陈述</span>
        <textarea value={rewritten} onChange={(e) => setRewritten(e.target.value)} style={{ minHeight: 52 }} />
      </label>
      <label className="field">
        <span>查证说明</span>
        <textarea value={explanation} onChange={(e) => setExplanation(e.target.value)} style={{ minHeight: 90 }} />
      </label>
      <label className="field">
        <span>证据链接（每行一条）</span>
        <textarea value={links} onChange={(e) => setLinks(e.target.value)} style={{ minHeight: 52 }} />
      </label>
      <div className="row">
        <button
          className="primary small"
          onClick={() =>
            panel.patchItem(item.item_id, {
              adoption_status: adoption,
              rewritten_claim: rewritten,
              explanation,
              evidence_links: links.split('\n').map((s) => s.trim()).filter(Boolean),
            })
          }
        >
          保存
        </button>
        <button className="small" onClick={() => panel.setEditing(null)}>
          取消
        </button>
      </div>
    </div>
  );
}

export function WorkbenchPane({ panel }: { panel: PanelApi }) {
  const stats = panel.lastStats;
  const progress = panel.task?.progress || 0;
  const rest = panel.items.filter((it) => it.item_id !== panel.currentId);

  return (
    <div className="sp-body">
      <StatusBar panel={panel} />
      <div className="sp-section">
        <div className="row">
          <span className="small muted">今日提交 {stats ? stats.submitted_today : '—'}</span>
          <span className="faint small">/ 完成 {stats ? stats.completed_today : '—'}</span>
          <span className="spacer" />
          <span className="small muted">任务 {panel.currentTaskId() || '—'}</span>
        </div>
        {panel.foreignEvents > 0 && (
          <p className="small faint">
            同账号其他窗口的事件 {panel.foreignEvents} 条（不属于本任务，已忽略）
          </p>
        )}
        <div className="progress" style={{ marginTop: 6 }}>
          <i style={{ width: `${Math.round(progress * 100)}%` }} />
        </div>
        <div className="small faint" style={{ marginTop: 3 }}>
          {Math.round(progress * 100)}% ·{' '}
          {panel.task ? `${panel.task.counts.submitted + panel.task.counts.archived}/${panel.task.counts.total}` : '无任务'}
        </div>
      </div>

      {/* 03 §7.2: the panel always works on one bound tab. */}
      {panel.app.client.live && (
        <div className="sp-section">
          <div className="row">
            <span className="small muted">目标页 </span>
            <span className="small" style={{ overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap', maxWidth: 170 }}>
              {panel.targetTabUrl || '未绑定'}
            </span>
            <span className="spacer" />
            <button className="small" onClick={() => panel.bindTargetTab()}>
              绑定当前标签页
            </button>
          </div>
        </div>
      )}

      <div className="sp-section">
        <div className="row">
          <button
            className="primary"
            disabled={!panel.connected || panel.prefs.source !== 'page'}
            onClick={() => panel.submitClaim()}
          >
            开始 / 抢下一题
          </button>
          <button
            disabled={!panel.connected}
            onClick={() => {
              if (!panel.task) return;
              panel.send({ v: 1, type: 'task.stop', payload: { task_id: panel.task.task_id } });
              panel.log('warn', 'task.stop：只停调度，进行中的条目会跑完');
            }}
          >
            停止
          </button>
          <span className="spacer" />
          {panel.items.length ? <Badge tone="info">{panel.items.length} 条</Badge> : null}
        </div>
      </div>

      <div className="sp-section">
        <ItemCard panel={panel} />
      </div>

      {rest.length > 0 && (
        <div className="sp-section">
          <div className="row" style={{ cursor: 'pointer' }} onClick={() => panel.toggleQueue()}>
            <span className="small muted">预览队列（{rest.length}）</span>
            <span className="spacer" />
            <span className="small faint">{panel.queuePreviewOpen ? '收起' : '展开'}</span>
          </div>
          {panel.queuePreviewOpen && (
            <div className="queue-list" style={{ marginTop: 6 }}>
              {rest.map((it) => (
                <div key={it.item_id} className="queue-item" onClick={() => panel.selectItem(it.item_id)}>
                  <span className="mono small">{it.fact_id}</span>
                  <span className="small" style={{ overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap', flex: 1 }}>
                    {it.claim_text || ''}
                  </span>
                  <StateBadge item={it} />
                </div>
              ))}
            </div>
          )}
        </div>
      )}

      {panel.prefs.source === 'xlsx' && <ExportArea panel={panel} />}
    </div>
  );
}

function ExportArea({ panel }: { panel: PanelApi }) {
  return (
    <div className="sp-section">
      <Card title="导出">
        <p className="small faint">
          拉 export-data → 校验 seq_ok → 本地 SheetJS 组装（B4）。服务端只提供分页数据，文件在这里生成。
        </p>
        <button
          className="small"
          disabled={!panel.connected || !panel.task}
          onClick={() => panel.log('ok', '已生成 xlsx（演示不落盘）')}
        >
          导出 xlsx
        </button>
      </Card>
    </div>
  );
}

// ---- Config -------------------------------------------------------------

export function ConfigPane({ panel }: { panel: PanelApi }) {
  const [appKey, setAppKey] = useState(panel.prefs.appKey);
  const [taskId, setTaskId] = useState(panel.prefs.taskId);
  const [baseUrl, setBaseUrl] = useState(panel.prefs.baseUrl);
  const rigors = panel.hello?.rigors || ['full', 'norm', 'lite'];

  return (
    <div className="sp-body">
      <div className="sp-section">
        <h3>数据来源</h3>
        <div className="segmented">
          {[
            { v: 'demo', l: '演示' },
            { v: 'live', l: '真实后端' },
          ].map((opt) => (
            <button
              key={opt.v}
              className={panel.prefs.mode === opt.v ? 'on' : ''}
              onClick={() => {
                panel.setPrefs({ mode: opt.v as 'demo' | 'live' });
                panel.app.client.configure({ mode: opt.v as 'demo' | 'live', baseUrl: panel.prefs.baseUrl });
                panel.log('info', `数据来源切换为 ${opt.v}`);
                panel.reconnect();
              }}
            >
              {opt.l}
            </button>
          ))}
        </div>
        <p className="small faint">演示模式由页面内 mock 应答，不连后端；真实后端模式按下面的地址与 key 发起 REST 与 WS。</p>
        <label className="field">
          <span>服务端地址</span>
          <input type="text" value={baseUrl} onChange={(e) => setBaseUrl(e.target.value)} placeholder="http://127.0.0.1:18080" />
        </label>
      </div>

      <div className="sp-section">
        <h3>连接</h3>
        <label className="field">
          <span>应用 key</span>
          <input type="text" value={appKey} onChange={(e) => setAppKey(e.target.value)} placeholder="ak_live_…" />
        </label>
        <label className="field">
          <span>任务 ID（page 模式下从页面读取）</span>
          <input type="text" value={taskId} onChange={(e) => setTaskId(e.target.value)} />
        </label>
        <div className="row">
          <button
            className="primary small"
            onClick={() => {
              panel.setPrefs({ appKey: appKey.trim(), taskId: taskId.trim(), baseUrl: baseUrl.trim() || 'http://127.0.0.1:18080' });
              panel.app.client.configure({ baseUrl: baseUrl.trim(), mode: panel.prefs.mode });
              panel.log('info', `配置已保存，重新握手（${panel.app.client.wsUrl}）`);
              panel.reconnect();
            }}
          >
            保存并连接
          </button>
          <button className="small" onClick={() => panel.simulateDrop()}>
            模拟断线
          </button>
        </div>
      </div>

      <div className="sp-section">
        <h3>账号</h3>
        {panel.hello ? (
          <div>
            <div className="row small">
              <span className="muted">user</span>
              <span className="mono">{panel.hello.user_id}</span>
            </div>
            <div className="row small">
              <span className="muted">等级</span>
              <span>{panel.hello.authority === 'cobuilder' ? '共建者' : '基础账号'}</span>
            </div>
            <div className="row small">
              <span className="muted">可用档位</span>
              <span>{panel.hello.rigors.map((r: string) => RIGOR_LABEL[r] || r).join(' / ')}</span>
            </div>
            {panel.hello.authority !== 'cobuilder' && (
              <p className="small faint">lite 仅对共建者开放（05 §1.4）；服务端也会拒绝。</p>
            )}
          </div>
        ) : (
          <p className="small faint">连接后由 hello_ack 带回。</p>
        )}
      </div>

      <div className="sp-section">
        <h3>档位与数据源</h3>
        <label className="field">
          <span>严谨档位</span>
          <select value={panel.prefs.rigor} onChange={(e) => panel.setPrefs({ rigor: e.target.value })}>
            {rigors.map((r: string) => (
              <option key={r} value={r}>
                {RIGOR_LABEL[r] || r}
              </option>
            ))}
          </select>
        </label>
        <label className="field">
          <span>数据源</span>
          <div className="segmented">
            {[
              { v: 'page', l: 'page' },
              { v: 'xlsx', l: 'xlsx' },
            ].map((opt) => (
              <button
                key={opt.v}
                className={panel.prefs.source === opt.v ? 'on' : ''}
                onClick={() => panel.setPrefs({ source: opt.v as 'page' | 'xlsx' })}
              >
                {opt.l}
              </button>
            ))}
          </div>
        </label>
      </div>

      <div className="sp-section">
        <h3>队列参数</h3>
        <p className="small faint">默认 20 / 3 / 2000（03 §7.3），随任务保存，服务端据此调度。</p>
        <div className="row small muted">
          <span>queueLength 20</span>
          <span>·</span>
          <span>preloadSize 3</span>
          <span>·</span>
          <span>exportPageSize 2000</span>
        </div>
      </div>

      {panel.app.client.live && (
        <div className="sp-section">
          <Card title="证据组">
            <p className="small faint">组名「第{'{fact_id}'}号」；后台 tab，当前组展开、其余折叠（03 §6）。</p>
            {panel.evidenceGroups.length ? (
              <ul className="small">
                {panel.evidenceGroups.map((g) => (
                  <li key={g.title}>
                    {g.title}
                    {g.collapsed ? '（折叠）' : '（展开）'}
                  </li>
                ))}
              </ul>
            ) : (
              <p className="small faint">本窗口暂无证据组。</p>
            )}
            <button className="small" onClick={() => panel.refreshGroups()}>
              刷新
            </button>
          </Card>
        </div>
      )}
    </div>
  );
}

// ---- Sample page --------------------------------------------------------

/** The sample page lives in one iframe for the panel's lifetime (03 §2.2). */
export function SamplePane({ panel }: { panel: PanelApi }) {
  const hostRef = useRef<HTMLDivElement | null>(null);
  const frameRef = useRef<HTMLIFrameElement | null>(null);

  useEffect(() => {
    if (!frameRef.current) {
      const frame = document.createElement('iframe');
      frame.id = 'platform-frame';
      frame.src = 'demo/platform.html';
      frame.style.width = '100%';
      frame.style.height = '100%';
      frame.style.border = '0';
      frame.onload = () => panel.log('info', '样例页已加载');
      frameRef.current = frame;
    }
    const host = hostRef.current;
    if (host && frameRef.current.parentNode !== host) host.appendChild(frameRef.current);
    panel.setFrame(frameRef.current);
    // Keep the frame mounted when the pane unmounts: the workbench reads it too.
    return () => {
      // nothing to detach: the element is reused on the next mount
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  return (
    <div className="sp-body">
      <div className="sp-section">
        <p className="small muted">样例页按 03 §2.2 的选择器结构复刻：卡片标题 + 受控输入框 + 两个提交按钮。</p>
        <p className="small faint">在拓展里，这些控件就是真实的 content script 目标；此处直接用同一份 claim-bridge 读写。</p>
        <div className="row">
          <button
            className="small"
            onClick={() => panel.bridge.read().then((page) => panel.log('ok', `读取样例页：${JSON.stringify(page || {})}`))}
          >
            读取题目
          </button>
          <button
            className="small"
            onClick={() => {
              const it = panel.currentItem();
              if (!it) return panel.log('err', '先在样例页抢到题目');
              panel.bridge
                .write({
                  adoption_status: it.adoption_status,
                  rewritten_claim: it.rewritten_claim,
                  explanation: it.explanation,
                  links: (it.evidence_links || []).map((l) => l.url),
                })
                .then((res) => panel.log(res.ok ? 'ok' : 'err', `回填结果：${JSON.stringify(res)}`));
            }}
          >
            回填当前结果
          </button>
          <button
            className="small"
            onClick={() => panel.bridge.submit('continue').then((res) => panel.log(res.ok ? 'ok' : 'err', `提交结果：${JSON.stringify(res)}`))}
          >
            点提交并继续
          </button>
        </div>
      </div>
      <div
        ref={hostRef}
        style={{ height: 420, border: '1px solid var(--border)', borderRadius: 'var(--radius)', background: 'var(--surface)', overflow: 'hidden' }}
      />
      <div className="sp-section">
        <Card title="三级校验（03 §4）">
          <ul className="small muted">
            <li>第一层：页面可达性（ok / error / error_custom / redirect_home / download / login_required）</li>
            <li>第二层：raw_key_text 子串命中（all / partial / none / n/a，空值记 n/a 不自动置无关）</li>
            <li>第三层：权威性直接取证据项的 authority，只有 true / false（B3）</li>
            <li>颜色只作辅助：每行同时有图标与文字（适配色觉障碍）</li>
          </ul>
        </Card>
      </div>
    </div>
  );
}

// ---- Logs ---------------------------------------------------------------

export function LogsPane({ panel }: { panel: PanelApi }) {
  const boxRef = useRef<HTMLDivElement | null>(null);
  const [copied, setCopied] = useState(false);

  useEffect(() => {
    const box = boxRef.current;
    if (!box) return;
    const atBottom = box.scrollTop + box.clientHeight >= box.scrollHeight - 8;
    if (atBottom) box.scrollTop = box.scrollHeight;
  }, [panel.logs]);

  return (
    <div className="sp-body">
      <div className="sp-section">
        <div className="row">
          <span className="small muted">缓冲 {panel.logs.length} / 800</span>
          <span className="spacer" />
          <button
            className="small"
            onClick={() => {
              void navigator.clipboard?.writeText(panel.logs.map((l) => `${l.at.slice(11, 19)} [${l.level}] ${l.msg}`).join('\n'));
              setCopied(true);
              setTimeout(() => setCopied(false), 1500);
            }}
          >
            {copied ? '已复制' : '复制'}
          </button>
          <button className="small" onClick={() => panel.log('info', '日志清空由工具栏完成；本页只读')}>
            清空
          </button>
        </div>
      </div>
      <div className="sp-section">
        <div className="log-box" ref={boxRef} style={{ maxHeight: 360, overflowY: 'auto' }}>
          {panel.logs.map((l, i) => (
            <div key={i} className={`log-line ${l.level}`}>
              {l.at.slice(11, 19)} {l.msg}
            </div>
          ))}
          {panel.logs.length === 0 && <Empty>暂无日志</Empty>}
        </div>
      </div>
      <ErrorBanner error={null} />
      <div className="sp-section">
        <Card title="诊断">
          <p className="small faint">日志只显示前端采集到的事件，不包含服务端日志（06 §5）。</p>
          <div className="row">
            <button
              className="small"
              onClick={() =>
                panel.bridge.read().then((page) => panel.log('info', `页面读取：${JSON.stringify(page || {})}`))
              }
            >
              适配器自检
            </button>
          </div>
          <p className="small faint" style={{ marginTop: 8 }}>
            最近一条：{panel.logs.length ? fmtTime(panel.logs[panel.logs.length - 1].at) : '—'}
          </p>
        </Card>
      </div>
    </div>
  );
}
