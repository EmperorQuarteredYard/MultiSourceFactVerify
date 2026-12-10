// page-process：注入作业平台页面的 content script（经典脚本，由 esbuild 打包为 IIFE）。
import { isBrokerMessage, envelope } from './broker.js';
import {
  findSubmitButton,
  isReady,
  readBatchId,
  readFactId,
  readQuery,
  readText,
  waitForAccepted,
  watchTaskChange,
  writeResult,
} from './page-adapter.js';
import { judgeHits } from './judge.js';

const SOURCE = 'page-process';

function reply(reqId, payload) {
  return envelope('res', 'page', payload, { reqId, source: SOURCE });
}

async function handleCommand(msg) {
  const payload = msg.payload ?? {};
  switch (payload.action) {
    case 'read': {
      const batch = readBatchId(document, location.href);
      return {
        batchId: batch.batchId,
        candidates: batch.candidates,
        factId: readFactId(document),
        text: readText(document),
        query: readQuery(document),
        ready: isReady(document),
      };
    }
    case 'write':
      return writeResult(document, payload.result ?? {});
    case 'submit': {
      const button = findSubmitButton(document, payload.submitAction ?? 'continue');
      if (!button) return { clicked: false, accepted: false, reason: 'button_not_found' };
      const beforeText = String(button.textContent ?? '').trim();
      button.click();
      const accepted = await waitForAccepted({ doc: document, button, beforeText });
      return { clicked: true, accepted, reason: accepted ? null : 'not_accepted' };
    }
    case 'judge': {
      const text = document.body?.innerText ?? '';
      const title = document.title ?? '';
      const hit = judgeHits(payload.rawKeyTexts ?? [], `${title}\n${text}`);
      return { ready: true, hits: hit.hits, hitResult: hit.result, title, snippet: text.slice(0, 2000) };
    }
    default:
      return { error: 'unknown_action' };
  }
}

chrome.runtime.onMessage.addListener((msg, _sender, sendResponse) => {
  if (!isBrokerMessage(msg) || msg.channel !== 'page' || msg.kind !== 'cmd') return false;
  handleCommand(msg)
    .then((data) => sendResponse(reply(msg.reqId, data)))
    .catch((err) => sendResponse(reply(msg.reqId, { error: String(err?.message ?? err) })));
  return true;
});

// 题目变化：MutationObserver + 2 秒兜底；只在页面有平台卡片时启用。
if (document.querySelector('.ant-pro-card')) {
  watchTaskChange(document, (factText) => {
    chrome.runtime.sendMessage(
      envelope('evt', 'page', { action: 'task.changed', text: factText, factId: readFactId(document) }, { source: SOURCE }),
    );
  });
}
