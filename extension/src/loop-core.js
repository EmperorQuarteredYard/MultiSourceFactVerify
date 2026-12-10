// 核心 loop 的纯逻辑：信封构造、事件归域与状态推进（03 §5、06/05）。
export const CLIENT_VERSION = '0.1.0';
export const RECONNECT_DELAYS = [1000, 2000, 4000, 8000, 16000, 30000];

export function nextReconnectDelay(attempt) {
  return RECONNECT_DELAYS[Math.min(Math.max(attempt, 0), RECONNECT_DELAYS.length - 1)];
}

export function makeHello({ appKey, lastEventId = 0, clientVersion = CLIENT_VERSION }) {
  if (!appKey) throw new Error('缺少 app_key');
  return { v: 1, type: 'hello', payload: { app_key: appKey, client_version: clientVersion, last_event_id: lastEventId || undefined } };
}

export function makeTaskSubmit({ batchId, batchName, factId, taskText, rigor, clientMsgId }) {
  if (!factId || !taskText) throw new Error('fact_id 与 task_text 必填');
  if (!batchId && !batchName) throw new Error('batch_id 与 batch_name 至少一个');
  return {
    v: 1,
    type: 'task.submit',
    payload: {
      client_msg_id: clientMsgId,
      annotation_tasks: [{ batch_id: batchId || undefined, batch_name: batchName || undefined, fact_id: factId, task_text: taskText, rigor }],
    },
  };
}

export function makeReview({ taskId, action, externalAction }) {
  const payload = { task_id: taskId, action };
  if (action === 'confirm' && externalAction) payload.external_action = externalAction;
  return { v: 1, type: 'task.review', payload };
}

export function makeProbeReport({ taskId, clientMsgId, results }) {
  return { v: 1, type: 'probe.report', payload: { client_msg_id: clientMsgId, task_id: taskId, results } };
}

export function makeFeedback(items) {
  return { v: 1, type: 'feedback.submit', payload: { items } };
}

export function clientMsgId(prefix = 'cm') {
  return `${prefix}_${Date.now()}_${Math.random().toString(36).slice(2, 8)}`;
}

export function initialState() {
  return {
    connected: false,
    authorized: true,
    user: null,
    authority: null,
    rigors: [],
    selectorsVersion: null,
    replayTruncated: false,
    currentTask: null,
    queue: [],
    groups: [],
    batch: null,
    balance: null,
    lastEventId: 0,
    lastError: null,
  };
}

function belongs(batchId, panelBatchId) {
  return Boolean(batchId && panelBatchId && String(batchId) === String(panelBatchId));
}

/**
 * 应用一条下行事件。不是本批次的事件一律不切换当前任务（03 §9），
 * 返回 { state, applied, otherWindow } 供 UI 记「其他窗口事件 n 条」。
 */
export function applyEvent(state, message, panelBatchId) {
  const type = message?.type;
  const payload = message?.payload ?? {};
  const eventId = Number(message?.event_id) || 0;
  const base = eventId > state.lastEventId ? { ...state, lastEventId: eventId } : { ...state };

  switch (type) {
    case 'hello_ack':
      return {
        state: {
          ...base,
          connected: true,
          authorized: true,
          user: payload.user_id ?? null,
          authority: payload.authority ?? null,
          rigors: payload.rigors ?? [],
          selectorsVersion: payload.selectors_version ?? state.selectorsVersion,
          replayTruncated: Boolean(payload.replay_truncated),
        },
        applied: true,
        otherWindow: false,
      };
    case 'task.created':
    case 'task.updated': {
      const task = payload.task ?? payload;
      if (!belongs(task.batch_id, panelBatchId)) return { state: base, applied: false, otherWindow: true };
      const current = state.currentTask;
      const isCurrent = current && current.task_id === task.task_id;
      return {
        state: {
          ...base,
          currentTask: isCurrent || !current ? task : current,
          queue: state.queue.some((t) => t.task_id === task.task_id)
            ? state.queue.map((t) => (t.task_id === task.task_id ? task : t))
            : [...state.queue, task],
        },
        applied: true,
        otherWindow: false,
      };
    }
    case 'group.open': {
      const groups = Array.isArray(payload) ? payload : payload.groups ?? [];
      return { state: { ...base, groups }, applied: true, otherWindow: false };
    }
    case 'batch.state':
      if (!belongs(payload.batch_id, panelBatchId)) return { state: base, applied: false, otherWindow: true };
      return { state: { ...base, batch: payload }, applied: true, otherWindow: false };
    case 'batch.done':
      if (payload.batch_id && !belongs(payload.batch_id, panelBatchId)) return { state: base, applied: false, otherWindow: true };
      return { state: { ...base, batch: { ...(state.batch ?? {}), ...payload } }, applied: true, otherWindow: false };
    case 'credit.low':
      return { state: { ...base, balance: payload }, applied: true, otherWindow: false };
    case 'error': {
      const unauthorized = payload.code === 'E_KEY_INVALID';
      return {
        state: { ...base, lastError: payload, authorized: unauthorized ? false : state.authorized, connected: unauthorized ? false : state.connected },
        applied: true,
        otherWindow: false,
      };
    }
    case 'pong':
      return { state: base, applied: true, otherWindow: false };
    default:
      return { state: base, applied: false, otherWindow: false };
  }
}

/** 断线期间只允许读；提交/批次操作禁用（03 §5.4）。 */
export function canWrite(state) {
  return state.connected && state.authorized;
}

/** xlsx 队首：按 row_seq 排序，忽略 ignore 行。 */
export function queueHead(queue) {
  return [...queue].filter((t) => t.status !== 'ignore').sort((a, b) => (a.row_seq ?? 0) - (b.row_seq ?? 0))[0] ?? null;
}

export function reviewActionFor({ action, accepted }) {
  if (action === 'skip') return { action: 'skip' };
  return { action: 'confirm', externalAction: accepted ? action : 'failed' };
}
