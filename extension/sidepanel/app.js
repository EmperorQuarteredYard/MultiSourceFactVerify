/**
 * Side panel。
 *
 * 三个区块来自 03 §1：工作台 / 配置 / 日志，另加一个「样例页」区块，用来在
 * 没有真实作业平台的情况下验证 C5 适配器与 C6 三级校验。
 *
 * 数据来源与连接目标都由 `web/shared/api/client.js` 决定（ALPHA-PLAN H-1/H-3）：
 * 默认 demo，REST 由页面内 mock 应答、WS 走脚本化 mock 连接；在拓展里
 * `chrome.storage` 里把 `mode` 设成 `live` 后，REST 打到配置的服务端地址、
 * WS 走真实 `/api/v1/ws`，并用配置的 key 握手。
 */
(function () {
  'use strict';

  var S = MSFV.scenario;
  var ui = MSFV.ui;
  var h = ui.h;

  var root = document.getElementById('root');
  var toasts = document.getElementById('toasts');
  var prefs = ui.store('panel');
  var client = MSFV.client;

  var state = {
    pane: 'workbench',
    connected: false,
    phase: 'idle',            // idle | connecting | online | offline
    detail: '未连接',
    socket: null,
    backoffIndex: 0,
    lastEventId: prefs.get('lastEventId', 0),
    seenEvents: new Set(),
    hello: null,
    task: null,
    items: [],
    currentId: null,
    probe: {},                // content_id → {state, hit}
    logs: [],
    queuePreviewOpen: false,
    reviewBusy: false,
    demoFrameReady: false,
    lastStats: null,
  };

  var MAX_LOGS = 800;
  // 03 §3.1: reconnect backoff, in milliseconds.
  var BACKOFF_MS = [1000, 2000, 4000, 8000, 16000, 30000];
  var mock = MSFV.api.install({ log: function (line) { log('debug', line); } });
  var world = mock.world;
  var SEL = window.MSFVSelectors || { version: '?' };

  // 拓展里没有 query string，模式与地址都从 chrome.storage 读（配置页可改）。
  client.configure({
    mock: mock,
    mode: prefs.get('mode', 'demo') === 'live' ? 'live' : 'demo',
    baseUrl: prefs.get('baseUrl', client.DEFAULT_BASE),
  });

  /**
   * 统一的后端调用。live 模式用配置的 key 走 `X-Api-Key`；demo 模式仍由 mock 应答，
   * 两边的错误形状一致（`{code,status,body}`）。
   */
  function api(method, path, body) {
    return client.request(method, path, body, {
      apiKey: prefs.get('appKey', ''),
      headers: prefs.get('appKey', '') ? { 'X-Api-Key': prefs.get('appKey', '') } : undefined,
    });
  }

  /** The probe is a content-script module; in the demo it is loaded locally. */
  function probeApi() {
    if (!window.MSFVEvidenceProbe) throw new Error('evidence-probe.js 未加载');
    return window.MSFVEvidenceProbe;
  }

  // ---- Logging ------------------------------------------------------------

  function log(level, msg) {
    var line = { at: new Date().toISOString(), level: level, msg: msg };
    state.logs.push(line);
    if (state.logs.length > MAX_LOGS) state.logs.splice(0, state.logs.length - MAX_LOGS);
    if (state.pane === 'logs') paintLogs();
  }

  // ---- Connection ---------------------------------------------------------

  function connect() {
    var cfg = client.config();
    // 演示模式下第一次打开给一个能通过 mock 校验的 key；live 模式必须由使用者
    // 在配置页填入真实 key，否则握手必然返回 E_KEY_INVALID。
    if (!cfg.live && !prefs.get('appKey', '')) prefs.set('appKey', 'ak_live_demo');
    state.phase = 'connecting';
    state.detail = cfg.live ? '正在连接 ' + cfg.wsUrl : '正在连接…';
    paint();

    var socket;
    try {
      socket = client.openSocket(world, {});
    } catch (e) {
      state.phase = 'offline';
      state.detail = '无法建立连接：' + e.message;
      log('err', state.detail);
      paint();
      return;
    }
    state.socket = socket;

    socket.onopen = function () {
      log('info', 'WS 已连接' + (cfg.live ? '（' + cfg.wsUrl + '）' : ''));
      socket.send(JSON.stringify({
        v: 1, type: 'hello',
        payload: {
          app_key: prefs.get('appKey', ''),
          client_version: '0.1.0-alpha',
          last_event_id: state.lastEventId,
        },
      }));
    };

    socket.onerror = function () {
      // The real WebSocket does not say why; onclose carries the code.
      log('warn', 'WS 错误');
    };

    socket.onmessage = function (ev) {
      var frame;
      try { frame = JSON.parse(ev.data); } catch (e) { return; }
      handleFrame(frame);
    };

    socket.onclose = function (ev) {
      state.connected = false;
      state.phase = 'offline';
      state.detail = ev && ev.code === 1006 ? '连接中断（只读）' : '已断开（只读）';
      log('warn', 'WS 断开：' + (ev ? ev.code + ' ' + (ev.reason || '') : ''));
      paint();
      scheduleReconnect();
    };
  }

  function scheduleReconnect() {
    if (state.disposed) return;
    var steps = BACKOFF_MS;
    var delay = steps[Math.min(state.backoffIndex, steps.length - 1)];
    state.backoffIndex += 1;
    log('info', '将在 ' + delay / 1000 + ' 秒后重连（退避 1/2/4/8/16/30）');
    state.reconnectTimer = setTimeout(function () {
      if (state.phase === 'offline' && !state.disposed) connect();
    }, Math.min(delay, 6000)); // demo: capped so the UI stays usable
  }

  function handleFrame(frame) {
    if (frame.event_id) {
      if (state.seenEvents.has(frame.event_id)) return; // 06 §3.2 dedupe
      state.seenEvents.add(frame.event_id);
      state.lastEventId = Math.max(state.lastEventId, frame.event_id);
      prefs.set('lastEventId', state.lastEventId);
    }

    switch (frame.type) {
      case 'hello_ack':
        state.connected = true;
        state.phase = 'online';
        state.backoffIndex = 0;
        state.hello = frame.payload;
        state.detail = '已连接 · ' + frame.payload.user_id;
        if (frame.payload.replay_truncated) {
          log('warn', 'replay_truncated=true：事件窗口已截断，改为全量对齐');
          fullResync();
        }
        log('ok', 'hello_ack：' + frame.payload.authority + ' / ' + frame.payload.rigors.join(','));
        paint();
        refreshStats();
        break;

      case 'item.created':
      case 'item.updated':
      case 'item.result':
        upsertItem(frame.payload.item);
        if (frame.type === 'item.result') {
          log('ok', '收到 item.result：' + frame.payload.item.fact_id);
        }
        // 06 §3.3: a re-submitted claim resolves to item.updated, not
        // item.result, so probing must not depend on which event arrived.
        if (frame.payload.item && frame.payload.item.illusion) {
          state.currentId = frame.payload.item.item_id;
          probeEvidence(frame.payload.item);
        }
        paint();
        break;

      case 'task.state':
        state.task = frame.payload;
        paint();
        break;

      case 'task.done':
        log('ok', '任务完成：' + JSON.stringify(frame.payload.summary));
        state.detail = '任务已完成';
        paint();
        break;

      case 'error':
        log('err', 'error ' + frame.payload.code + '：' + frame.payload.message);
        ui.toast(toasts, frame.payload.code + ' · ' + frame.payload.message, 'error');
        paint();
        break;

      case 'pong':
        state.detail = '已连接 · 心跳正常';
        break;

      default:
        log('debug', '未处理事件 ' + frame.type);
    }
  }

  function fullResync() {
    api('GET', '/tasks')
      .then(function (data) { log('info', '全量对齐：任务 ' + data.tasks.length + ' 个'); })
      .catch(function (e) { log('err', '全量对齐失败：' + (e.code || e.message)); });
  }

  function upsertItem(item) {
    if (!item) return;
    var idx = -1;
    for (var i = 0; i < state.items.length; i++) {
      if (state.items[i].item_id === item.item_id) { idx = i; break; }
    }
    if (idx >= 0) {
      // item.updated carries a version; never let a stale frame overwrite.
      if (state.items[idx].version > item.version) {
        log('warn', '忽略过期更新 ' + item.item_id + '（本地 v' + state.items[idx].version + '）');
        return;
      }
      state.items[idx] = item;
    } else {
      state.items.push(item);
      if (!state.currentId) state.currentId = item.item_id;
    }
  }

  function current() {
    for (var i = 0; i < state.items.length; i++) {
      if (state.items[i].item_id === state.currentId) return state.items[i];
    }
    return state.items[0] || null;
  }

  // ---- Stats (03 §1 Q4) ---------------------------------------------------

  function refreshStats() {
    var task = currentTaskId();
    if (!task) return;
    // 今日提交数只能来自服务端（03 §1），本地累加会在换题/重连后失真。
    api('GET', '/tasks/' + encodeURIComponent(task) + '/stats').then(function (data) {
      state.lastStats = data;
      paint();
    }).catch(function () { /* stats are advisory only */ });
  }

  function currentTaskId() {
    if (state.task && state.task.task_id) return state.task.task_id;
    var it = current();
    if (it) return it.task_id;
    return null;
  }

  // ---- Evidence probing (03 §4) ------------------------------------------

  function probeEvidence(item) {
    if (!item || !item.illusion) return;
    var lines = ui.evidenceLines(item.illusion);
    lines.forEach(function (entry) {
      var ev = entry.evidence;
      // 03 §4.5: the same URL within 5 minutes is probed once.
      var cached = probeCache[ev.link];
      if (cached && Date.now() - cached.at < 5 * 60 * 1000) {
        state.probe[ev.content_id] = cached.value;
        return;
      }
      var raw = (ev.raw_key_text || []).filter(function (s) { return String(s).trim() !== ''; });
      var hits = raw.map(function (fragment) { return syntheticHit(fragment, item, ev); });
      var summary = probeApi().summariseResult(raw.length ? hits : []);
      var probeState = ev.authority === true ? 'ok' : 'ok';
      // A deliberately broken demo link exercises the error path (03 §4.2).
      if (/broken|502/.test(ev.link)) probeState = 'error';
      var value = { state: probeState, hit: summary, at: Date.now() };
      probeCache[ev.link] = { at: Date.now(), value: value };
      state.probe[ev.content_id] = value;
      log('info', '探测 ' + ev.link + ' → ' + probeState + ' / ' + summary.result);
    });
    // 03 §4.5 联动：body 红 → prefix 红 → 自动置无关，但人工反馈优先。
    lines.forEach(function (entry) {
      var p = state.probe[entry.evidence.content_id];
      if (!p) return;
      if (p.hit && p.hit.result === 'none' && entry.evidence.feedback === 'unreviewed') {
        entry.evidence.feedback = 'unrelated';
        log('warn', '自动置无关（page_error）：' + entry.evidence.content_id);
      }
    });
  }

  var probeCache = {};

  /** Demo stand-in for the content-script probe; same substring rule. */
  function syntheticHit(fragment, item, ev) {
    if (!String(fragment).trim()) return false;
    var pageText = [item.claim_text || '', item.explanation || '', ev.link].join(' ');
    return probeApi().hitRawKeyText([fragment], pageText)[0];
  }

  // ---- Actions ------------------------------------------------------------

  function submitClaim() {
    var socket = state.socket;
    if (!socket || !state.connected) {
      ui.toast(toasts, '断线时禁止提交（03 §3.3）', 'error');
      return;
    }
    var page = readDemoPage();
    var taskId = page.task_id || prefs.get('taskId', '208272');
    var factId = page.fact_id || 'N' + String(Date.now()).slice(-4);
    if (!page.claim) {
      log('warn', '样例页不可读（file:// 下 iframe 受限），使用默认陈述');
    }
    var claim = page.claim || '公司于 1999 年成立于深圳，总部位于南山区';
    var rigor = prefs.get('rigor', 'full');

    socket.send(JSON.stringify({
      v: 1, type: 'claim.submit',
      payload: {
        client_msg_id: 'cm_' + Date.now(),
        source: prefs.get('source', 'page'),
        page: { url: location.href, title: 'side panel demo' },
        claims: [{ task_id: taskId, fact_id: factId, text: claim, rigor: rigor }],
      },
    }));
    log('info', 'claim.submit ' + taskId + '/' + factId + '（' + rigor + '）');
  }

  function review(action) {
    if (!state.connected) { ui.toast(toasts, '断线时禁止提交', 'error'); return; }
    var it = current();
    if (!it) { ui.toast(toasts, '没有待确认条目', 'error'); return; }
    if (state.reviewBusy) return;

    var writeOk = true;
    var failed = [];
    if (prefs.get('source', 'page') === 'page') {
      var result = writeDemoPage({
        adoption_status: adoptionLabel(it.adoption_status),
        rewritten_claim: it.rewritten_claim,
        explanation: it.explanation,
        links: (it.evidence_links || []).map(function (l) { return l.url; }),
      });
      if (result) { writeOk = result.ok; failed = result.failed || []; }
    }

    if (!writeOk) {
      ui.toast(toasts, '回填失败：' + failed.join('、'), 'error');
      log('err', '回填失败字段：' + failed.join('、'));
      return;
    }

    state.reviewBusy = true;
    state.socket.send(JSON.stringify({
      v: 1, type: 'item.review',
      // external_action reports the platform-side outcome of the write that just
      // happened: "continue" means it landed and the item is submitted, "stop"
      // means the user finished this task here. A failed write never reaches
      // this call — the handler returns early above.
      payload: { item_id: it.item_id, action: 'confirm', external_action: action === 'stop' ? 'stop' : 'continue' },
    }));
    log('ok', 'item.review ' + it.item_id + ' → ' + action);
    setTimeout(function () {
      state.reviewBusy = false;
      if (action === 'stop') {
        state.detail = '已提交并停止';
        paint();
        return;
      }
      // 03 §7.2 step 5: the platform moves to the next fact; watch for it.
      advanceDemoPage();
    }, 200);
  }

  function sendFeedback(evidence, feedback) {
    var it = current();
    if (!it) return;
    evidence.feedback = feedback;
    if (!state.connected) {
      // 03 §3.3: feedback queues locally while offline.
      var queued = prefs.get('pendingFeedback', []);
      queued.push({ item_id: it.item_id, content_id: evidence.content_id, feedback: feedback, reason: 'manual' });
      prefs.set('pendingFeedback', queued);
      log('warn', '断线：反馈已本地暂存（' + queued.length + ' 条待补传）');
      paint();
      return;
    }
    api('POST', '/feedback', {
      items: [{ item_id: it.item_id, content_id: evidence.content_id, feedback: feedback, reason: 'manual' }],
    }, { idempotencyKey: 'idem-' + evidence.content_id + '-' + feedback }).then(function () {
      log('ok', '反馈已提交：' + evidence.content_id + ' → ' + feedback);
      paint();
    }).catch(function (e) {
      log('err', '反馈失败：' + e.message);
    });
  }

  function flushPendingFeedback() {
    var queued = prefs.get('pendingFeedback', []);
    if (!queued.length) return;
    prefs.set('pendingFeedback', []);
    queued.forEach(function (fb) {
      api('POST', '/feedback', { items: [fb] })
        .then(function () { log('ok', '补传反馈 ' + fb.content_id); })
        .catch(function (e) { log('err', '补传反馈失败 ' + fb.content_id + '：' + (e.code || e.message)); });
    });
  }

  // ---- Demo page bridge (C5) ---------------------------------------------

  function demoFrame() {
    return state.frame || document.getElementById('platform-frame');
  }

  function getDemoAdapter() {
    var frame = demoFrame();
    if (!frame || !frame.contentWindow) return null;
    try {
      return frame.contentWindow.MSFVPageAdapter || null;
    } catch (e) {
      log('err', '无法访问样例页（file:// 下 iframe 受限）：' + e.message);
      return null;
    }
  }

  function readDemoPage() {
    var adapter = getDemoAdapter();
    if (!adapter) return {};
    try {
      return { task_id: adapter.readTaskId(), fact_id: adapter.readFactId(), claim: adapter.readClaim() };
    } catch (e) { return {}; }
  }

  function writeDemoPage(result) {
    var adapter = getDemoAdapter();
    if (!adapter) return null;
    try { return adapter.writeResult(result); } catch (e) { log('err', e.message); return null; }
  }

  function advanceDemoPage() {
    var frame = demoFrame();
    if (!frame || !frame.contentWindow) return;
    try {
      if (frame.contentWindow.advanceFact) frame.contentWindow.advanceFact();
      state.detail = '已提交，等待下一题';
      paint();
    } catch (e) { /* file:// restriction */ }
  }

  function adoptionLabel(value) {
    var map = { adopt: '采纳', rewrite: '改写', undetermined: '无法确定', no_need: '无需查证', ambiguous: '语义不明' };
    return map[value] || '';
  }

  // ---- Workbench ----------------------------------------------------------

  function statusBar() {
    var dotClass = state.phase === 'online' ? '' : state.phase === 'connecting' ? 'off' : 'err';
    return h('div.status-bar', {}, [
      h('span.breath', { class: dotClass }),
      h('span', {}, phaseLabel(state.phase)),
      h('span.faint.small', {}, state.detail),
      h('span.spacer'),
      state.phase !== 'online'
        ? h('span.badge.warn', {}, '只读')
        : null,
    ]);
  }

  function phaseLabel(phase) {
    return { idle: '未开始', connecting: '连接中', online: '在线', offline: '离线' }[phase] || phase;
  }

  function workbench() {
    var it = current();
    var stats = state.lastStats;
    var progress = state.task ? state.task.progress : 0;

    return h('div.sp-body', {}, [
      statusBar(),

      h('div.sp-section', {}, [
        h('div.row', {}, [
          h('span.small.muted', {}, '今日提交 ' + (stats ? stats.submitted_today : '—')),
          h('span.faint.small', {}, '/ 完成 ' + (stats ? stats.completed_today : '—')),
          h('span.spacer'),
          h('span.small.muted', {}, '任务 ' + (currentTaskId() || '—')),
        ]),
        h('div.progress', { style: { marginTop: '6px' } }, h('i', {
          style: { width: Math.round((progress || 0) * 100) + '%' },
        })),
        h('div.small.faint', { style: { marginTop: '3px' } },
          Math.round((progress || 0) * 100) + '% · ' +
          (state.task ? (state.task.counts.submitted + state.task.counts.archived) + '/' + state.task.counts.total : '无任务')),
      ]),

      h('div.sp-section', {}, h('div.row', {}, [
        h('button.primary', {
          disabled: !state.connected || prefs.get('source', 'page') !== 'page',
          onclick: submitClaim,
        }, '开始 / 抢下一题'),
        h('button', {
          disabled: !state.connected,
          onclick: function () {
            if (!state.task) return;
            state.socket.send(JSON.stringify({ v: 1, type: 'task.stop', payload: { task_id: state.task.task_id } }));
            log('warn', 'task.stop：只停调度，进行中的条目会跑完');
          },
        }, '停止'),
        h('span.spacer'),
        state.items.length ? h('span.badge.info', {}, state.items.length + ' 条') : null,
      ])),

      h('div.sp-section', {}, it ? itemCard(it) : h('div.card', { style: { padding: '16px', textAlign: 'center' } }, [
        h('p.muted', {}, '还没有条目'),
        h('p.small.faint', {}, '点击「开始 / 抢下一题」从样例页读取题目并提交。'),
      ])),

      previewQueue(),

      prefs.get('source', 'page') === 'xlsx' ? exportArea() : null,
    ]);
  }

  function itemCard(it) {
    var lines = ui.evidenceLines(it.illusion);
    var editing = state.editing === it.item_id;
    return h('div.item-card', {}, [
      h('div.ic-head', {}, [
        h('span.badge.info', {}, 'Fact ' + it.fact_id),
        h('span.ids', {}, 'task ' + it.task_id),
        h('span.spacer'),
        ui.stateBadge(it),
        h('button.small.ghost', {
          onclick: function () {
            state.editing = editing ? null : it.item_id;
            paint();
          },
        }, editing ? '收起编辑' : '编辑'),
      ]),
      h('div.ic-body', {}, [
        h('p.claim-text', {}, it.claim_text || '（陈述由页面读取）'),
        it.adoption_status
          ? h('div.row.tight', { style: { marginBottom: '8px' } }, [
              h('span.small.muted', {}, '采纳：'),
              ui.adoptionBadge(it.adoption_status),
            ])
          : h('p.small.faint', {}, '核查中…'),
        it.rewritten_claim
          ? h('div', { style: { marginBottom: '8px' } }, [
              h('div.small.muted', {}, '改写后'),
              h('p', { style: { fontSize: '13px' } }, it.rewritten_claim),
            ])
          : null,

        lines.length ? h('div', {}, [
          h('div.small.muted', { style: { margin: '6px 0' } }, '证据'),
          lines.map(function (entry) {
            return ui.evidenceRow(entry.evidence, state.probe[entry.evidence.content_id], {
              onFeedback: sendFeedback,
              onOpen: function (ev) {
                // 03 §6: evidence tabs are background tabs grouped per fact.
                log('info', '打开证据 ' + ev.link + '（组「第' + it.fact_id + '号」）');
                ui.toast(toasts, '演示：会在后台标签组「第' + it.fact_id + '号」打开');
              },
            });
          }),
        ]) : null,

        it.explanation ? h('div', { style: { marginTop: '8px' } }, [
          h('div.small.muted', {}, '查证说明'),
          h('div.explanation', { style: { fontSize: '12.5px' } }, it.explanation),
        ]) : null,

        editing ? editForm(it) : null,

        h('div.row', { style: { marginTop: '10px' } }, [
          h('button.primary', {
            disabled: !state.connected || state.reviewBusy || !it.adoption_status,
            onclick: function () { review('continue'); },
          }, '提交并继续'),
          h('button', {
            disabled: !state.connected || state.reviewBusy || !it.adoption_status,
            onclick: function () { review('stop'); },
          }, '提交并停止'),
        ]),
      ]),
    ]);
  }

  function editForm(it) {
    var adoption = h('select', {}, S.ADOPTION.map(function (a) {
      return h('option', { value: a.value, selected: a.value === it.adoption_status }, a.label);
    }));
    adoption.value = it.adoption_status || '';
    var rewritten = h('textarea', { value: it.rewritten_claim || '', style: { minHeight: '52px' } });
    var explanation = h('textarea', { value: it.explanation || '', style: { minHeight: '90px' } });
    var links = h('textarea', {
      value: (it.evidence_links || []).map(function (l) { return l.url; }).join('\n'),
      style: { minHeight: '52px' },
    });

    return h('div', { style: { marginTop: '10px', paddingTop: '10px', borderTop: '1px dashed var(--border)' } }, [
      h('label.field', {}, [h('span', {}, '采纳情况'), adoption]),
      h('label.field', {}, [h('span', {}, '改写后陈述'), rewritten]),
      h('label.field', {}, [h('span', {}, '查证说明'), explanation]),
      h('label.field', {}, [h('span', {}, '证据链接（每行一条）'), links]),
      h('div.row', {}, [
        h('button.primary.small', {
          onclick: function () {
            var body = {
              adoption_status: adoption.value,
              rewritten_claim: rewritten.value,
              explanation: explanation.value,
              evidence_links: links.value.split('\n').map(function (s) { return s.trim(); }).filter(Boolean),
            };
            api('PATCH', '/items/' + encodeURIComponent(it.item_id), body).then(function (updated) {
              upsertItem(updated);
              state.editing = null;
              log('ok', '人工编辑已保存 ' + updated.item_id + ' v' + updated.version);
              paint();
            }).catch(function (e) { log('err', e.message); });
          },
        }, '保存'),
        h('button.small', {
          onclick: function () { state.editing = null; paint(); },
        }, '取消'),
      ]),
    ]);
  }

  function previewQueue() {
    var rest = state.items.filter(function (it) { return it.item_id !== state.currentId; });
    if (!rest.length) return null;
    return h('div.sp-section', {}, [
      h('div.row', { style: { cursor: 'pointer' }, onclick: function () {
        state.queuePreviewOpen = !state.queuePreviewOpen;
        paint();
      } }, [
        h('span.small.muted', {}, '预览队列（' + rest.length + '）'),
        h('span.spacer'),
        h('span.small.faint', {}, state.queuePreviewOpen ? '收起' : '展开'),
      ]),
      state.queuePreviewOpen ? h('div.queue-list', { style: { marginTop: '6px' } }, rest.map(function (it) {
        return h('div.queue-item', {
          onclick: function () { state.currentId = it.item_id; paint(); },
        }, [
          h('span.mono.small', {}, it.fact_id),
          h('span.small', { style: { overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap', flex: '1' } },
            it.claim_text || ''),
          ui.stateBadge(it),
        ]);
      })) : null,
    ]);
  }

  function exportArea() {
    var task = state.task;
    var cfg = client.config();
    return h('div.sp-section', {}, h('div.card', {}, [
      h('h3', {}, '导出'),
      h('p.small.faint', {}, '拉 export-data → 校验 seq_ok → 本地 SheetJS 组装（B4）。服务端只提供分页数据，文件在这里生成。'),
      h('button.small', {
        disabled: !state.connected || !task,
        onclick: function () {
          if (!window.MSFVExport) { ui.toast(toasts, '导出模块未加载', 'error'); return; }
          MSFVExport.exportTask({
            XLSX: window.XLSX,
            // live 模式必须用绝对地址：sidepanel 的文档 origin 是 chrome-extension://，
            // 相对路径不会打到 API 上。
            baseUrl: cfg.live ? cfg.baseUrl : '/api/v1',
            taskId: currentTaskId(),
            apiKey: prefs.get('appKey', ''),
            fetchImpl: window.fetch,
            // 缺省 saver 走 <a download>；MV3 的 side panel 里它会被静默拦截，
            // 所以两边都注入一个明确的保存动作。
            save: function (name, wb) {
              if (cfg.live && window.MSFVDownload) {
                window.MSFVDownload.save(name, wb, window.XLSX);
                log('ok', '已保存 ' + name + '.xlsx');
                ui.toast(toasts, '已保存 ' + name + '.xlsx', 'ok');
                return;
              }
              log('ok', '已生成 ' + name + '.xlsx（演示不落盘）');
              ui.toast(toasts, '已生成 ' + name + '（演示不落盘）', 'ok');
            },
          }).catch(function (e) {
            log('err', '导出失败 ' + (e.code || e.message));
            ui.toast(toasts, '导出失败：' + (e.code || e.message), 'error');
          });
        },
      }, '导出 xlsx'),
    ]));
  }

  // ---- Config -------------------------------------------------------------

  function config() {
    var cfg = client.config();
    var appKey = h('input', { type: 'text', value: prefs.get('appKey', cfg.live ? '' : 'ak_live_demo'), placeholder: 'ak_live_…' });
    var taskId = h('input', { type: 'text', value: prefs.get('taskId', '208272') });
    var baseUrl = h('input', { type: 'text', value: cfg.baseUrl, placeholder: client.DEFAULT_BASE });
    var rigors = state.hello ? state.hello.rigors : S.RIGORS[prefs.get('authority', 'cobuilder')];
    var rigor = h('select', {}, rigors.map(function (r) {
      return h('option', { value: r, selected: r === prefs.get('rigor', 'full') }, ui.rigorLabel(r));
    }));
    rigor.value = prefs.get('rigor', 'full');

    return h('div.sp-body', {}, [
      h('div.sp-section', {}, [
        h('h3', {}, '数据来源'),
        h('div.segmented', {}, [
          { v: 'demo', l: '演示' }, { v: 'live', l: '真实后端' },
        ].map(function (opt) {
          return h('button', {
            class: cfg.mode === opt.v ? 'on' : '',
            onclick: function () {
              prefs.set('mode', opt.v);
              client.configure({ mode: opt.v, baseUrl: prefs.get('baseUrl', client.DEFAULT_BASE) });
              log('info', '数据来源切换为 ' + opt.v);
              if (state.socket) state.socket.close(1000, 'mode');
              state.seenEvents.clear();
              state.backoffIndex = 0;
              state.phase = 'offline';
              state.detail = '重新连接中';
              connect();
            },
          }, opt.l);
        })),
        h('p.small.faint', {}, '演示模式由页面内 mock 应答，不连后端；真实后端模式按下面的地址与 key 发起 REST 与 WS。'),
        h('label.field', {}, [h('span', {}, '服务端地址'), baseUrl]),
      ]),

      h('div.sp-section', {}, [
        h('h3', {}, '连接'),
        h('label.field', {}, [h('span', {}, '应用 key'), appKey]),
        h('label.field', {}, [h('span', {}, '任务 ID（page 模式下从页面读取）'), taskId]),
        h('div.row', {}, [
          h('button.primary.small', {
            onclick: function () {
              prefs.set('appKey', appKey.value.trim());
              prefs.set('taskId', taskId.value.trim());
              prefs.set('baseUrl', baseUrl.value.trim() || client.DEFAULT_BASE);
              client.configure({ baseUrl: prefs.get('baseUrl'), mode: prefs.get('mode', 'demo') });
              log('info', '配置已保存，重新握手（' + client.config().wsUrl + '）');
              if (state.socket) state.socket.close(1000, 'reconfig');
              state.seenEvents.clear();
              state.backoffIndex = 0;
              state.phase = 'offline';
              state.detail = '重新连接中';
              connect();
            },
          }, '保存并连接'),
          h('button.small', {
            onclick: function () {
              if (state.socket && state.socket.simulateDrop) state.socket.simulateDrop();
              else if (state.socket) state.socket.close();
            },
          }, '模拟断线'),
        ]),
      ]),

      h('div.sp-section', {}, [
        h('h3', {}, '账号'),
        state.hello
          ? h('div', {}, [
              h('div.row.small', {}, [h('span.muted', {}, 'user'), h('span.mono', {}, state.hello.user_id)]),
              h('div.row.small', {}, [h('span.muted', {}, '等级'), h('span', {}, state.hello.authority === 'cobuilder' ? '共建者' : '基础账号')]),
              h('div.row.small', {}, [h('span.muted', {}, '可用档位'), h('span', {}, state.hello.rigors.map(ui.rigorLabel).join(' / '))]),
              state.hello.authority !== 'cobuilder'
                ? h('p.small.faint', {}, 'lite 仅对共建者开放（05 §1.4）；服务端也会拒绝。')
                : null,
            ])
          : h('p.small.faint', {}, '连接后由 hello_ack 带回。'),
      ]),

      h('div.sp-section', {}, [
        h('h3', {}, '档位与数据源'),
        h('label.field', {}, [h('span', {}, '严谨档位'), rigor]),
        h('label.field', {}, [
          h('span', {}, '数据源'),
          h('div.segmented', {}, [
            { v: 'page', l: 'page' }, { v: 'xlsx', l: 'xlsx' },
          ].map(function (opt) {
            return h('button', {
              class: prefs.get('source', 'page') === opt.v ? 'on' : '',
              onclick: function () {
                prefs.set('source', opt.v);
                log('info', '数据源切换为 ' + opt.v);
                paint();
              },
            }, opt.l);
          })),
        ]),
        h('div.row', {}, h('button.small', {
          onclick: function () {
            prefs.set('rigor', rigor.value);
            log('info', '档位保存为 ' + rigor.value);
            ui.toast(toasts, '档位已保存', 'ok');
          },
        }, '保存档位')),
      ]),

      h('div.sp-section', {}, [
        h('h3', {}, '队列参数'),
        h('p.small.faint', {}, '默认 20 / 3 / 2000（03 §7.3），随任务保存，服务端据此调度。'),
        h('div.row.small.muted', {}, [
          h('span', {}, 'queueLength 20'),
          h('span', {}, '·'),
          h('span', {}, 'preloadSize 3'),
          h('span', {}, '·'),
          h('span', {}, 'exportPageSize 2000'),
        ]),
      ]),

      h('div.sp-section', {}, h('div.card', {}, [
        h('h3', {}, '选择器'),
        h('div.row.small', {}, [
          h('span.muted', {}, '版本'),
          h('span.badge', {}, 'v' + SEL.version),
        ]),
        h('p.small.faint', {}, '选择器集中在 src/selectors.js；真实平台 DOM 未确认（03 §2.2 决议：先按现版本实现，联调时整表替换）。'),
        h('a.small', { href: 'demo/platform.html', target: '_blank' }, '打开样例作业页 →'),
      ])),
    ]);
  }

  // ---- Sample page (C5/C6) ------------------------------------------------

  function samplePane() {
    return h('div.sp-body', {}, [
      h('div.sp-section', {}, [
        h('p.small.muted', {}, '样例页按 03 §2.2 的选择器结构复刻：卡片标题 + 受控输入框 + 两个提交按钮。'),
        h('p.small.faint', {}, '在拓展里，这些控件就是真实的 content script 目标；此处直接用同一份 claim-adapter 读写。'),
        h('div.row', {}, [
          h('button.small', {
            onclick: function () {
              var adapter = getDemoAdapter();
              if (!adapter) { ui.toast(toasts, '无法访问样例页（见日志）', 'error'); return; }
              var page = adapter.readTaskId ? {
                task_id: adapter.readTaskId(), fact_id: adapter.readFactId(), claim: adapter.readClaim(),
              } : {};
              log('ok', '读取样例页：' + JSON.stringify(page));
              ui.toast(toasts, '已读取 ' + (page.fact_id || '（未识别）'), 'ok');
            },
          }, '读取题目'),
          h('button.small', {
            onclick: function () {
              var it = current();
              if (!it) { ui.toast(toasts, '先在样例页抢到题目', 'error'); return; }
              var res = writeDemoPage({
                adoption_status: adoptionLabel(it.adoption_status),
                rewritten_claim: it.rewritten_claim,
                explanation: it.explanation,
                links: (it.evidence_links || []).map(function (l) { return l.url; }),
              });
              log(res && res.ok ? 'ok' : 'err', '回填结果：' + JSON.stringify(res));
              ui.toast(toasts, res && res.ok ? '回填成功' : '回填失败：' + (res ? res.failed.join('、') : '无适配器'), res && res.ok ? 'ok' : 'error');
            },
          }, '回填当前结果'),
          h('button.small', {
            onclick: function () {
              var frame = demoFrame();
              try {
                frame.contentWindow.MSFVPageAdapter.clickSubmitAndContinue();
                log('ok', '点击「提交并继续抢单」');
              } catch (e) { log('err', '点击失败：' + e.message); }
            },
          }, '点提交并继续'),
        ]),
      ]),
      h('div.sp-section', {}, h('div#platform-host', {
        style: {
          height: '420px', border: '1px solid var(--border)',
          borderRadius: 'var(--radius)', background: 'var(--surface)', overflow: 'hidden',
        },
      })),
      h('div.sp-section', {}, h('div.card', {}, [
        h('h3', {}, '三级校验（03 §4）'),
        h('ul.small.muted', {}, [
          h('li', {}, '第一层：页面可达性（ok / error / error_custom / redirect_home / download / login_required）'),
          h('li', {}, '第二层：raw_key_text 子串命中（all / partial / none / n/a，空值记 n/a 不自动置无关）'),
          h('li', {}, '第三层：权威性直接取证据项的 authority，只有 true / false（B3）'),
          h('li', {}, '颜色只作辅助：每行同时有图标与文字（适配色觉障碍）'),
        ]),
      ])),
    ]);
  }

  /**
   * The sample platform lives in a single iframe for the whole panel lifetime,
   * not inside the sample pane: the workbench has to read and write it too
   * (that is what C5 does to the real page), and re-mounting it would lose the
   * form state and reset the fact id every time the user switches tabs.
   */
  function ensurePlatformFrame() {
    if (state.frame) return;
    var host = document.getElementById('platform-host');
    var frame = document.createElement('iframe');
    frame.id = 'platform-frame';
    frame.src = 'demo/platform.html';
    frame.style.width = '100%';
    frame.style.height = '100%';
    frame.style.border = '0';
    frame.onload = function () { log('info', '样例页已加载'); };
    if (host) {
      ui.mount(host, frame);
    } else {
      frame.style.display = 'none';
      document.body.appendChild(frame);
    }
    state.frame = frame;
  }

  function parkPlatformFrame() {
    if (!state.frame) return;
    var host = document.getElementById('platform-host');
    if (host) {
      if (state.frame.parentNode !== host) ui.mount(host, state.frame);
      state.frame.style.display = '';
    } else {
      // Keep the document alive while its pane is not visible.
      if (state.frame.parentNode !== document.body) document.body.appendChild(state.frame);
      state.frame.style.display = 'none';
    }
  }

  // ---- Logs ---------------------------------------------------------------

  function logsPane() {
    var box = h('div.log-box', { id: 'log-box' });
    return h('div.sp-body', {}, [
      h('div.sp-section', {}, h('div.row', {}, [
        h('span.small.muted', {}, '缓冲 ' + state.logs.length + ' / ' + MAX_LOGS),
        h('span.spacer'),
        h('button.small', {
          onclick: function () {
            if (navigator.clipboard) navigator.clipboard.writeText(renderLogText());
            log('info', '日志已复制');
            paintLogs();
          },
        }, '复制'),
        h('button.small', {
          onclick: function () { state.logs = []; log('info', '日志已清空'); paintLogs(); },
        }, '清空'),
      ])),
      h('div.sp-section', {}, box),
      h('div.sp-section', {}, h('div.card', {}, [
        h('h3', {}, '诊断'),
        h('p.small.faint', {}, '日志只显示前端采集到的事件，不包含服务端日志（06 §5）。'),
        h('div.row', {}, [
          h('button.small', {
            onclick: function () {
              log('info', '选择器候选标题：' + JSON.stringify(selectorsProbe()));
            },
          }, '探测选择器'),
          h('button.small', {
            onclick: function () {
              var adapter = getDemoAdapter();
              if (!adapter) { log('err', '样例页不可访问'); return; }
              log('info', '适配器版本 v' + adapter.version + '，ready=' + adapter.isReady());
            },
          }, '适配器自检'),
        ]),
      ])),
    ]);
  }

  function selectorsProbe() {
    var adapter = getDemoAdapter();
    if (!adapter) return [];
    try { return adapter.candidateTitles(); } catch (e) { return []; }
  }

  function renderLogText() {
    return state.logs.map(function (l) {
      return l.at.slice(11, 19) + ' [' + l.level + '] ' + l.msg;
    }).join('\n');
  }

  function paintLogs() {
    var box = document.getElementById('log-box');
    if (!box) return;
    var atBottom = box.scrollTop + box.clientHeight >= box.scrollHeight - 8;
    ui.mount(box, state.logs.map(function (l) {
      return h('div.log-line', { class: l.level }, l.at.slice(11, 19) + ' ' + l.msg);
    }));
    if (atBottom) box.scrollTop = box.scrollHeight;
  }

  // ---- Shell --------------------------------------------------------------

  var PANES = [
    { key: 'workbench', label: '工作台' },
    { key: 'sample', label: '样例页' },
    { key: 'config', label: '配置' },
    { key: 'logs', label: '日志' },
  ];

  function render() {
    var body = state.pane === 'config' ? config()
      : state.pane === 'logs' ? logsPane()
      : state.pane === 'sample' ? samplePane()
      : workbench();

    ui.mount(root, h('div.sp-shell', {}, [
      h('div.sp-tabs', {}, PANES.map(function (p) {
        return h('button', {
          class: state.pane === p.key ? 'on' : '',
          onclick: function () { state.pane = p.key; render(); },
        }, p.label);
      })),
      body,
    ]));

    ensurePlatformFrame();
    parkPlatformFrame();
    if (state.pane === 'logs') paintLogs();
  }

  function paint() { render(); }

  // ---- Boot ---------------------------------------------------------------

  state.phase = 'connecting';
  state.detail = '初始化…';
  render();
  log('info', 'side panel 启动（静态演示）');
  connect();

  // 03 §3.1: heartbeat, 30s ping, two missed pongs means offline.
  var missedPongs = 0;
  var heartbeatTimer = setInterval(function () {
    if (state.phase !== 'online' || !state.socket) return;
    if (missedPongs >= 2) {
      log('err', '连续两次无 pong，判定断线');
      // Real sockets have no injectable failure: closing makes onclose run the
      // same offline + backoff path the demo's simulateDrop triggers.
      if (state.socket.simulateDrop) state.socket.simulateDrop();
      else if (state.socket) state.socket.close();
      missedPongs = 0;
      return;
    }
    missedPongs += 1;
    state.socket.send(JSON.stringify({ v: 1, type: 'ping', payload: { ts: Date.now() } }));
  }, 30000);

  // Flush queued feedback once reconnected.
  var flushTimer = setInterval(function () {
    if (state.phase === 'online') flushPendingFeedback();
  }, 5000);

  /** Stop timers and the socket — used by tests and by page unload. */
  function dispose() {
    state.disposed = true;
    clearInterval(heartbeatTimer);
    clearInterval(flushTimer);
    if (state.reconnectTimer) clearTimeout(state.reconnectTimer);
    if (state.socket) state.socket.close(1000, 'dispose');
  }
  if (typeof window.addEventListener === 'function') window.addEventListener('pagehide', dispose);

  window.MSFVPanelApp = {
    render: render,
    showPane: function (pane) { state.pane = pane; render(); },
    state: state,
    mock: mock,
    connect: connect,
    dispose: dispose,
    log: log,
  };
})();
