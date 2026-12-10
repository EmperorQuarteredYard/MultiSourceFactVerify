import test from 'node:test';
import assert from 'node:assert/strict';
import { JSDOM } from 'jsdom';
import {
  dedupeLinks,
  findSubmitButton,
  isReady,
  isSubmitBusy,
  normalizeUrl,
  readBatchId,
  readFactId,
  readQuery,
  readResult,
  readText,
  verifyResult,
  waitForAccepted,
  watchTaskChange,
  writeResult,
} from '../src/page-adapter.js';

const HTML = `<!doctype html><html><body>
  <span class="ant-page-header-heading-title">快速模式自动化评测-事实校验主需_batch38_703_1113_万象</span>
  <div class="ant-pro-card">
    <div class="ant-pro-card-title"><span style="margin-left: 10px">Fact_ID</span></div>
    <div class="ant-pro-card-body"><div class="content"><div class="llm-mt-8 llm-mb-3">N0021</div></div></div>
  </div>
  <div class="ant-pro-card">
    <div class="ant-pro-card-title"><span style="margin-left: 10px">待改写事实点</span></div>
    <div class="ant-pro-card-body"><div class="content"><div class="llm-mt-8 llm-mb-3">公司于 2001 年成立于深圳</div></div></div>
  </div>
  <div class="ant-pro-card">
    <div class="ant-pro-card-title"><span style="margin-left: 10px">完整Query</span></div>
    <div class="ant-pro-card-body"><div class="content"><div class="llm-mt-8 llm-mb-3">公司 成立 深圳 查询串</div></div></div>
  </div>
  <div id="adoption_status">
    <label><input type="radio" name="adoption" value="采纳"></label>
    <label><input type="radio" name="adoption" value="改写"></label>
    <label><input type="radio" name="adoption" value="无法确定"></label>
  </div>
  <textarea id="rewritten_fact"></textarea>
  <textarea id="verification_explanation"></textarea>
  <textarea id="evidence_link"></textarea>
  <button class="submit-btn primary-submit">提交并继续抢单</button>
  <button class="submit-btn">提交并停止抢单</button>
</body></html>`;

function makeDoc(html = HTML) {
  return new JSDOM(html).window.document;
}

test('读取页面：batch_id / fact_id / 陈述 / Query / ready', () => {
  const doc = makeDoc();
  assert.equal(readBatchId(doc).batchId, 'batch38');
  assert.equal(readFactId(doc), 'N0021');
  assert.equal(readText(doc), '公司于 2001 年成立于深圳');
  assert.equal(readQuery(doc), '公司 成立 深圳 查询串');
  assert.equal(isReady(doc), true);
});

test('batch_id 取不到时返回 null，不填默认值', () => {
  const doc = makeDoc('<h1>没有批次</h1>');
  assert.equal(readBatchId(doc).batchId, null);
  assert.equal(readBatchId(doc, 'https://x.test/task/abc').batchId, 'abc');
});

test('写入：采纳 / 说明 / 证据去重，改写仅 rewrite 时写', () => {
  const doc = makeDoc();
  doc.querySelector('#rewritten_fact').value = '旧值';
  const out = writeResult(doc, {
    adoptionStatus: 'adopt',
    rewrittenText: '不应写入',
    explanation: '  官网可查  ',
    evidenceLinks: ['https://a.test/x#frag', 'https://a.test/x', 'https://b.test/y'],
  });
  assert.deepEqual(out, { ok: true, failed: [] });
  assert.equal(readResult(doc).adoptionStatus, 'adopt');
  assert.equal(doc.querySelector('#rewritten_fact').value, '旧值');
  assert.equal(doc.querySelector('#evidence_link').value, 'https://a.test/x#frag\nhttps://b.test/y');
  assert.deepEqual(verifyResult(doc, {
    adoptionStatus: 'adopt', explanation: '官网可查', evidenceLinks: ['https://a.test/x', 'https://b.test/y'],
  }), []);
});

test('改写时写入改写后事实点，并对不一致逐字段报错', () => {
  const doc = makeDoc();
  writeResult(doc, { adoptionStatus: 'rewrite', rewrittenText: '新陈述', explanation: '说明', evidenceLinks: [] });
  assert.equal(doc.querySelector('#rewritten_fact').value, '新陈述');
  const failed = verifyResult(doc, { adoptionStatus: 'adopt', explanation: '另一段', evidenceLinks: ['https://x.test'] });
  assert.deepEqual(failed.sort(), ['adoption_status', 'evidence_link', 'verification_explanation']);
});

test('URL 归一与去重', () => {
  assert.equal(normalizeUrl('HTTPS://A.Test/x/#h'), 'https://a.test/x');
  assert.deepEqual(dedupeLinks(['https://a.test', 'https://a.test/', 'https://b.test']), ['https://a.test', 'https://b.test']);
});

test('提交按钮按文本全等匹配，忙碌判据覆盖 disabled / loading / 图标', () => {
  const doc = makeDoc();
  assert.equal(findSubmitButton(doc, 'continue')?.textContent, '提交并继续抢单');
  assert.equal(findSubmitButton(doc, 'stop')?.textContent, '提交并停止抢单');
  const btn = doc.querySelector('button');
  assert.equal(isSubmitBusy(btn), false);
  btn.disabled = true;
  assert.equal(isSubmitBusy(btn), true);
});

test('提交是否生效：按钮消失 / 变忙 / 出现反馈 / 表单清空', async () => {
  const doc = makeDoc();
  const button = findSubmitButton(doc, 'continue');
  const originalText = button.textContent;
  setTimeout(() => button.remove(), 20);
  assert.equal(await waitForAccepted({ doc, button, beforeText: originalText, intervalMs: 5, timeoutMs: 300 }), true);

  const doc2 = makeDoc();
  const button2 = findSubmitButton(doc2, 'continue');
  assert.equal(await waitForAccepted({ doc: doc2, button: button2, beforeText: button2.textContent, intervalMs: 5, timeoutMs: 30 }), false);
});

test('监听题目变化：MutationObserver + 定时兜底，只回调一次', () => {
  const doc = makeDoc();
  let callback = null;
  const cancel = watchTaskChange(doc, (text) => { callback = text; }, {
    setIntervalImpl: (fn) => { globalThis.__tick = fn; return 1; },
    clearIntervalImpl: () => {},
  });
  doc.querySelectorAll('.llm-mt-8.llm-mb-3')[1].textContent = '新陈述';
  globalThis.__tick();
  assert.equal(callback, '新陈述');
  globalThis.__tick();
  assert.equal(callback, '新陈述');
  cancel();
});
