// background：广播、tab 组、导航 / 下载事件与跨域代理（03 §8）。
import { envelope, isBrokerMessage } from './broker.js';
import { createProbeCache, judgeProbe, probeUrl } from './copilot.js';

const SOURCE = 'background';
const probeCache = createProbeCache();
const targetTabs = new Map();
const lastNavigation = new Map();
const recentDownloads = new Set();

chrome.runtime.onInstalled.addListener(() => {
  chrome.sidePanel?.setPanelBehavior?.({ openPanelOnActionClick: true }).catch(() => {});
});
chrome.action?.onClicked?.addListener((tab) => {
  if (tab.windowId != null) chrome.sidePanel?.open?.({ windowId: tab.windowId }).catch(() => {});
});

chrome.webNavigation?.onCompleted?.addListener((details) => {
  if (details.frameId !== 0) return;
  lastNavigation.set(details.url, { status: details.statusCode, finalUrl: details.url, at: Date.now() });
});
chrome.downloads?.onCreated?.addListener((item) => {
  if (item.url) recentDownloads.add(item.url);
});

function reply(msg, payload) {
  return envelope('res', msg.channel, payload, { reqId: msg.reqId, source: SOURCE });
}

async function proxyFetch(payload) {
  const { baseUrl = '', path, method = 'GET', body, apiKey = '' } = payload ?? {};
  if (!path || !path.startsWith('/api/')) throw new Error('只允许代理 /api 路径');
  if (!apiKey) throw new Error('缺少 API Key');
  const url = `${String(baseUrl).replace(/\/+$/, '')}${path}`;
  const headers = { 'X-Api-Key': apiKey };
  if (body !== undefined) headers['Content-Type'] = 'application/json; charset=utf-8';
  const res = await fetch(url, { method, headers, body: body === undefined ? undefined : JSON.stringify(body) });
  const text = await res.text();
  let parsed = text;
  try {
    parsed = JSON.parse(text);
  } catch {
    /* 非 JSON 原样返回 */
  }
  return { status: res.status, body: parsed };
}

async function resolveTabId(payload, sender) {
  if (payload?.tabId) return payload.tabId;
  const windowId = sender?.tab?.windowId;
  if (windowId != null && targetTabs.has(windowId)) return targetTabs.get(windowId);
  const [tab] = await chrome.tabs.query({ active: true, currentWindow: true });
  return tab?.id ?? null;
}

async function forwardToPage(payload, sender) {
  const tabId = await resolveTabId(payload, sender);
  if (tabId == null) return { error: 'no_target_tab' };
  const req = envelope('cmd', 'page', payload, { reqId: `bg_${Date.now()}`, source: SOURCE });
  const res = await chrome.tabs.sendMessage(tabId, req).catch(() => null);
  return res?.payload ?? { error: 'page_unreachable' };
}

async function runProbe(payload) {
  const url = payload?.url;
  if (!url) return { error: 'missing_url' };
  const cached = probeCache.get(url);
  if (cached) return cached;
  const probe = await probeUrl(url, {});
  const verdict = judgeProbe({ probe, rawKeyTexts: payload.rawKeyTexts ?? [], wasDownload: recentDownloads.has(url) });
  const out = {
    page_state: verdict.pageState,
    hit_result: verdict.hit.result,
    hits: verdict.hit.hits,
    snippet: verdict.snippet,
    auto_unrelated: verdict.autoUnrelated,
    reason: verdict.reason,
  };
  probeCache.set(url, out);
  return out;
}

async function groupTabs(payload) {
  const { groupId, links = [] } = payload ?? {};
  if (groupId == null || links.length === 0) return { grouped: 0 };
  const [current] = await chrome.tabs.query({ active: true, currentWindow: true });
  if (!current) return { grouped: 0 };
  const created = [];
  for (const link of links.slice(0, 20)) {
    const tab = await chrome.tabs.create({ url: link, active: false, windowId: current.windowId });
    created.push(tab.id);
  }
  if (created.length && chrome.tabs.group) {
    const groupTabId = await chrome.tabs.group({ tabIds: created, createProperties: { windowId: current.windowId } });
    await chrome.tabGroups?.update?.(groupTabId, { title: `第${groupId}号`, collapsed: true }).catch(() => {});
  }
  return { grouped: created.length };
}

async function route(msg, sender) {
  switch (msg.channel) {
    case 'net':
      return proxyFetch(msg.payload);
    case 'page':
      if (msg.payload?.action === 'bindTab') {
        const windowId = sender?.tab?.windowId ?? msg.payload.windowId;
        if (windowId != null && msg.payload.tabId) targetTabs.set(windowId, msg.payload.tabId);
        return { bound: true };
      }
      return forwardToPage(msg.payload, sender);
    case 'probe':
      return runProbe(msg.payload);
    case 'tabs':
      return groupTabs(msg.payload);
    default:
      return { error: 'unknown_channel' };
  }
}

chrome.runtime.onMessage.addListener((msg, sender, sendResponse) => {
  if (!isBrokerMessage(msg)) return false;
  if (msg.kind === 'evt') {
    // 统一扇出：转发给其他扩展页面（sidepanel 等），content script 自行按通道过滤。
    chrome.runtime.sendMessage(msg).catch(() => {});
    return false;
  }
  if (msg.kind !== 'cmd') return false;
  route(msg, sender)
    .then((data) => sendResponse(reply(msg, data)))
    .catch((err) => sendResponse(reply(msg, { error: String(err?.message ?? err) })));
  return true;
});
