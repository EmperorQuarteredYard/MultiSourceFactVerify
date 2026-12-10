// 内部通信信封（03 §2.2）：所有模块间消息带 __broker，广播由 background 统一做。
export const BROKER_CHANNELS = ['page', 'probe', 'tabs', 'net'];

export function envelope(kind, channel, payload = {}, meta = {}) {
  if (!['cmd', 'evt', 'res'].includes(kind)) throw new Error(`未知消息类型：${kind}`);
  if (!BROKER_CHANNELS.includes(channel)) throw new Error(`未知通道：${channel}`);
  const msg = { __broker: true, kind, channel, payload };
  if (meta.reqId) msg.reqId = meta.reqId;
  if (meta.source) msg.source = meta.source;
  return msg;
}

export function isBrokerMessage(msg) {
  return Boolean(msg && typeof msg === 'object' && msg.__broker === true && BROKER_CHANNELS.includes(msg.channel));
}

/** 广播扇出：按通道分组，发送方不必知道有多少订阅方。 */
export function fanout(messages, msg) {
  if (!isBrokerMessage(msg)) return messages;
  return messages.map((entry) => {
    const channels = Array.isArray(entry.channel) ? entry.channel : [entry.channel];
    return channels.includes(msg.channel) ? { ...entry, inbox: [...entry.inbox, msg] } : entry;
  });
}

/** 请求-响应配对：res 必须带 reqId，且不能跨通道。 */
export function isResponseTo(response, request) {
  return isBrokerMessage(response) && response.kind === 'res' && response.reqId === request?.reqId && response.channel === request?.channel;
}

/** 状态条连接呼吸点：连接态只由 hello_ack / 断线决定，不由单次请求成败决定。 */
export function connectionState({ connected, lastPongAt, now, heartbeatMs = 30_000 }) {
  if (!connected) return 'offline';
  if (lastPongAt === null || lastPongAt === undefined) return 'connecting';
  return now - lastPongAt > heartbeatMs * 2 ? 'stale' : 'online';
}
