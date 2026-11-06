/**
 * MV3 service worker.
 *
 * Scope: open the side panel on the action click and relay messages between the
 * side panel and content scripts. Tab-group management and navigation/download
 * capture (03 §2.1) live in the side panel; see docs/design/14 for the platform's
 * page structure.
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
  // Saving an exported workbook (B4: the client builds the file). A data: URL
  // created here keeps the side panel's document out of the download path, which
  // MV3 otherwise blocks for panel-owned anchors.
  if (msg.kind === 'download') {
    const url = `data:${msg.mimeType};base64,${msg.dataBase64}`;
    chrome.downloads.download({ url, filename: msg.fileName, saveAs: false }).then(
      (id) => sendResponse({ ok: true, downloadId: id }),
      (err) => sendResponse({ ok: false, error: String(err && err.message ? err.message : err) })
    );
    return true; // async response
  }
  return undefined;
});
