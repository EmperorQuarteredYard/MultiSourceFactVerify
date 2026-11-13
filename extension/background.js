/**
 * MV3 service worker (03 §2.1, 14 §6/§8).
 *
 * Responsibilities that cannot live in the side panel:
 *
 *   - open the side panel on the action click;
 *   - relay messages to the content scripts (`claim-adapter`, `evidence-probe`);
 *   - keep navigation facts the content script cannot see — status code, final
 *     URL, redirect-to-root, download — for the first layer of the evidence
 *     check (03 §4.2);
 *   - evidence tab groups (`第{fact_id}号`), all background, current group
 *     expanded (03 §6, 14 §8);
 *   - save generated workbooks through `chrome.downloads` (B4).
 *
 * The side panel only ever talks to this file through
 * `chrome.runtime.sendMessage({ __broker: true, kind, ... })`.
 */
importScripts('/src/selectors.js');

chrome.runtime.onInstalled.addListener(() => {
  chrome.sidePanel.setOptions({ path: 'dist/index.html', enabled: true }).catch(() => {});
});

chrome.action.onClicked.addListener((tab) => {
  // Chrome 116+ allows opening the panel from the action click.
  chrome.sidePanel.open({ windowId: tab.windowId }).catch(() => {});
});

// ---- Navigation facts (03 §4.2) ------------------------------------------
//
// Keyed by tabId. The content script can report the page's own state but never
// the HTTP status or the redirect chain, so the worker records them here and
// merges them into the probe result.

const NAV_TIMEOUT_MS = 20000; // 03 §4.1: navigation must complete within 20s.

const nav = new Map(); // tabId → { status, finalUrl, rootRedirect, downloaded, error, at }
const navWaiters = new Map(); // tabId → Set<fn>
const downloadTabs = new Set();

function navEntry(tabId) {
  if (!nav.has(tabId)) {
    nav.set(tabId, { status: null, finalUrl: '', rootRedirect: false, downloaded: false, error: null, at: 0 });
  }
  return nav.get(tabId);
}

function isRootOf(url) {
  try {
    const u = new URL(url);
    return (u.pathname === '/' || u.pathname === '') && !u.search && !u.hash;
  } catch (e) {
    return false;
  }
}

function settle(tabId, patch) {
  const entry = Object.assign(navEntry(tabId), patch, { at: Date.now() });
  downloadTabs.delete(tabId);
  const waiters = navWaiters.get(tabId);
  if (waiters) {
    waiters.forEach((fn) => fn(entry));
    navWaiters.delete(tabId);
  }
}

if (chrome.webNavigation) {
  chrome.webNavigation.onBeforeNavigate.addListener((d) => {
    if (d.frameId !== 0) return;
    // A fresh navigation clears the previous verdict for this tab.
    nav.set(d.tabId, { status: null, finalUrl: d.url, rootRedirect: false, downloaded: false, error: null, at: Date.now() });
  });

  chrome.webNavigation.onCompleted.addListener((d) => {
    if (d.frameId !== 0) return;
    settle(d.tabId, { status: 200, finalUrl: d.url, rootRedirect: isRootOf(d.url) });
  });

  chrome.webNavigation.onCommitted.addListener((d) => {
    if (d.frameId !== 0) return;
    // `transitionQualifiers` carries the server redirect flag on Chrome.
    const redirected = Array.isArray(d.transitionQualifiers) && d.transitionQualifiers.includes('server_redirect');
    if (redirected) Object.assign(navEntry(d.tabId), { finalUrl: d.url, rootRedirect: isRootOf(d.url) });
  });

  chrome.webNavigation.onErrorOccurred.addListener((d) => {
    if (d.frameId !== 0) return;
    // Treat a failed navigation as a 5xx-equivalent: "error" in 03 §4.2.
    settle(d.tabId, { status: 500, error: d.error || 'navigation_failed' });
  });
}

if (chrome.downloads) {
  chrome.downloads.onCreated.addListener((d) => {
    // The tab that triggered a download never fires onCompleted; record it so
    // the probe can classify it as `download` instead of waiting out the 20s.
    if (d.tabId && d.tabId >= 0) {
      downloadTabs.add(d.tabId);
      settle(d.tabId, { downloaded: true, status: null });
    }
  });
}

function waitForNav(tabId, timeoutMs = NAV_TIMEOUT_MS) {
  return new Promise((resolve) => {
    const entry = navEntry(tabId);
    if (entry.at && (entry.status != null || entry.downloaded || entry.error)) {
      return resolve(entry);
    }
    let done = false;
    const finish = (e) => {
      if (done) return;
      done = true;
      clearTimeout(timer);
      resolve(e);
    };
    if (!navWaiters.has(tabId)) navWaiters.set(tabId, new Set());
    navWaiters.get(tabId).add(finish);
    const timer = setTimeout(() => finish(Object.assign({}, navEntry(tabId), { timedOut: true })), timeoutMs);
  });
}

// ---- Evidence tab groups (03 §6) -----------------------------------------

function groupTitle(factId) {
  return `第${factId}号`;
}

function normalisedUrl(u) {
  try {
    const parsed = new URL(u);
    parsed.hash = '';
    return parsed.toString().replace(/\/+$/, '');
  } catch (e) {
    return String(u || '').trim();
  }
}

async function tabsInGroup(groupId) {
  return chrome.tabs.query({ groupId });
}

async function findGroup(windowId, title) {
  const groups = await chrome.tabGroups.query({ windowId, title });
  return groups[0] || null;
}

/**
 * Bring the tab group named `第{factId}号` in line with `urls`:
 * create missing tabs (background), close tabs whose URL is no longer wanted,
 * dedupe by normalised URL, then expand this group and collapse the others.
 */
async function syncEvidenceGroup({ windowId, factId, urls, expand }) {
  const wanted = [];
  const seen = new Set();
  for (const raw of urls || []) {
    const key = normalisedUrl(raw);
    if (!key || seen.has(key)) continue;
    seen.add(key);
    wanted.push(raw);
  }

  const title = groupTitle(factId);
  let group = await findGroup(windowId, title);
  let groupId = group ? group.id : (await chrome.tabs.group({ tabIds: [] }));
  group = await chrome.tabGroups.get(groupId);

  const existing = await tabsInGroup(groupId);
  const byKey = new Map();
  for (const tab of existing) {
    const key = normalisedUrl(tab.url || tab.pendingUrl || '');
    if (!key) continue;
    // 03 §6: one tab per URL; an older duplicate is closed.
    if (byKey.has(key)) {
      await chrome.tabs.remove(tab.id).catch(() => {});
      continue;
    }
    byKey.set(key, tab);
  }

  const keep = new Set();
  const missing = [];
  for (const url of wanted) {
    const key = normalisedUrl(url);
    const tab = byKey.get(key);
    if (tab && tab.id == null) {
      missing.push(url);
      continue;
    }
    if (tab) keep.add(tab.id);
    else missing.push(url);
  }

  const created = [];
  for (const url of missing) {
    try {
      const tab = await chrome.tabs.create({ url, active: false, windowId, openerTabId: undefined });
      created.push({ url, tabId: tab.id });
    } catch (e) {
      created.push({ url, error: String(e && e.message ? e.message : e) });
    }
  }

  // Close tabs of this group that are no longer expected (03 §6).
  for (const tab of existing) {
    if (tab.id != null && !keep.has(tab.id) && !created.some((c) => c.tabId === tab.id)) {
      await chrome.tabs.remove(tab.id).catch(() => {});
    }
  }

  if (created.length) {
    groupId = await chrome.tabs.group({ groupId, tabIds: created.filter((c) => c.tabId != null).map((c) => c.tabId) });
  }
  if (group && group.id !== groupId && !created.length) groupId = group.id;
  await chrome.tabGroups.update(groupId, { title, collapsed: expand ? false : true }).catch(() => {});

  // Current fact's group expanded, every other group collapsed (03 §6).
  if (expand) {
    const all = await chrome.tabGroups.query({ windowId });
    for (const g of all) {
      if (g.id !== groupId) await chrome.tabGroups.update(g.id, { collapsed: true }).catch(() => {});
    }
  }

  return { groupId, title, tabs: created };
}

async function closeEvidenceGroup({ windowId, factId }) {
  const group = await findGroup(windowId, groupTitle(factId));
  if (!group) return { closed: 0 };
  const tabs = await tabsInGroup(group.id);
  if (tabs.length) await chrome.tabs.remove(tabs.map((t) => t.id)).catch(() => {});
  return { closed: tabs.length };
}

async function listEvidenceGroups({ windowId }) {
  const groups = await chrome.tabGroups.query({ windowId });
  return groups.map((g) => ({ id: g.id, title: g.title, collapsed: g.collapsed }));
}

// ---- Probing one evidence tab (03 §4.6) ----------------------------------

/**
 * Wait for the tab's navigation, then ask its content script for the raw text
 * hit result. The navigation facts are merged in here, because only the worker
 * has them.
 */
async function probeEvidenceTab({ tabId, contentId, rawKeyText }) {
  const facts = await waitForNav(tabId);
  let reply = null;
  try {
    reply = await chrome.tabs.sendMessage(tabId, {
      __broker: true,
      kind: 'probe',
      payload: {
        content_id: contentId,
        raw_key_text: rawKeyText || [],
        nav: {
          statusCode: facts.status,
          finalUrl: facts.finalUrl,
          redirectedToRoot: facts.rootRedirect,
          downloaded: facts.downloaded,
        },
      },
    });
  } catch (e) {
    // No content script (chrome:// page, PDF viewer, or a page that refused the
    // injection). Report the navigation facts only; the panel shows "打不开".
    reply = { ready: false, error: String(e && e.message ? e.message : e) };
  }
  return Object.assign({ content_id: contentId, nav: facts }, reply || {}, {
    page_state: reply && reply.page_state ? reply.page_state : classifyFallback(facts, reply),
  });
}

/** Mirrors evidence-probe's `classify` for the case where it did not answer. */
function classifyFallback(facts, reply) {
  if (facts.downloaded) return 'download';
  if (facts.error) return 'error';
  if (typeof facts.status === 'number' && facts.status >= 400) return 'error';
  if (reply && reply.contentType && String(reply.contentType).indexOf('html') < 0) return 'download';
  if (facts.rootRedirect && !(reply && (reply.hits || []).some(Boolean))) return 'redirect_home';
  return 'ok';
}

// ---- Download (B4) -------------------------------------------------------

async function saveDownload({ fileName, mimeType, dataBase64 }) {
  const url = `data:${mimeType};base64,${dataBase64}`;
  return chrome.downloads.download({ url, filename: fileName, saveAs: false });
}

// ---- Message broker ------------------------------------------------------

chrome.runtime.onMessage.addListener((msg, sender, sendResponse) => {
  if (!msg || msg.__broker !== true) return undefined;

  const reply = (p) => {
    p.then((v) => sendResponse({ ok: true, ...v }), (e) => sendResponse({ ok: false, error: String(e && e.message ? e.message : e) }));
    return true; // async response
  };

  switch (msg.kind) {
    case 'relay':
      return reply(
        chrome.tabs.sendMessage(msg.tabId, msg.envelope).then(
          (r) => ({ reply: r }),
          (err) => Promise.reject(err),
        ),
      );

    case 'query-tab':
      return reply(
        chrome.tabs.query({ active: true, currentWindow: true }).then((tabs) => ({
          tab: tabs[0] ? { id: tabs[0].id, url: tabs[0].url, title: tabs[0].title, windowId: tabs[0].windowId } : null,
        })),
      );

    case 'focus-tab':
      // 03 §7.2: activate before writing, so the page is not timer-throttled.
      return reply(
        (async () => {
          const tab = await chrome.tabs.get(msg.tabId);
          await chrome.tabs.update(msg.tabId, { active: true });
          await chrome.windows.update(tab.windowId, { focused: true }).catch(() => {});
          return { tabId: msg.tabId };
        })(),
      );

    case 'nav-status':
      return reply(waitForNav(msg.tabId).then((f) => ({ facts: f })));

    case 'open-evidence':
    case 'sync-evidence-group':
      return reply(syncEvidenceGroup(msg));

    case 'close-evidence-group':
      return reply(closeEvidenceGroup(msg));

    case 'list-evidence-groups':
      return reply(listEvidenceGroups(msg).then((groups) => ({ groups })));

    case 'probe-evidence':
      return reply(probeEvidenceTab(msg));

    case 'download':
      return reply(saveDownload(msg).then((id) => ({ downloadId: id })));

    default:
      return undefined;
  }
});
