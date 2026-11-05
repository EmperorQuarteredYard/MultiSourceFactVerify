/**
 * MV3 service worker.
 *
 * Alpha scope: open the side panel on the action click, remember the demo
 * origin, and relay messages between the side panel and content scripts.
 * tab-group management and navigation/download capture (03 §2.1) are stubs here
 * — they need the real platform and are listed as an Alpha gap.
 */
importScripts('/src/selectors.js');

chrome.runtime.onInstalled.addListener(() => {
  chrome.sidePanel.setOptions({ path: 'sidepanel.html', enabled: true }).catch(() => {});
});

chrome.action.onClicked.addListener((tab) => {
  // Chrome 116+ allows opening the panel from the action click.
  chrome.sidePanel.open({ windowId: tab.windowId }).catch(() => {});
});

/**
 * Relay a command to the content script in `tabId`.
 * The side panel calls this through `chrome.runtime.sendMessage`.
 */
chrome.runtime.onMessage.addListener((msg, sender, sendResponse) => {
  if (!msg || msg.__broker !== true) return undefined;
  if (msg.kind === 'relay') {
    chrome.tabs.sendMessage(msg.tabId, msg.envelope).then(
      (reply) => sendResponse({ ok: true, reply }),
      (err) => sendResponse({ ok: false, error: String(err && err.message ? err.message : err) })
    );
    return true; // async response
  }
  if (msg.kind === 'query-tab') {
    chrome.tabs.query({ active: true, currentWindow: true }).then((tabs) => {
      sendResponse({ ok: true, tab: tabs[0] ? { id: tabs[0].id, url: tabs[0].url, title: tabs[0].title } : null });
    });
    return true;
  }
  return undefined;
});
