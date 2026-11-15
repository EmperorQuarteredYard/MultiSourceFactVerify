'use strict';

/**
 * task_id extraction (14 §1.1, 03 §2.2).
 *
 * The platform puts the task id inside the page header title text
 * (`快速模式自动化评测-事实校验主需_batch38_703_1113_万象`), not in a form
 * field. The prefix and suffixes around `_batch38_` change per batch, so the
 * adapter must locate it by pattern, and must fail closed (`null`) rather than
 * guess when the header is missing or ambiguous.
 *
 * Run with: cd extension && node --test test/task-id.test.js
 */

const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const { JSDOM } = require('jsdom');

const ROOT = path.join(__dirname, '..');
const SELECTORS = fs.readFileSync(path.join(ROOT, 'src', 'selectors.js'), 'utf8');
const ADAPTER = fs.readFileSync(path.join(ROOT, 'src', 'claim-adapter.js'), 'utf8');

/**
 * Load the two content scripts into a fresh document, the way Chrome injects
 * them. `outside-only` keeps jsdom's own scripts off and lets us eval ours.
 */
function load(bodyHtml, url) {
  const dom = new JSDOM(`<!doctype html><html><body>${bodyHtml}</body></html>`, {
    url: url || 'https://platform.example.com/',
    runScripts: 'outside-only',
  });
  dom.window.eval(SELECTORS);
  dom.window.eval(ADAPTER);
  return dom.window;
}

function header(title) {
  // The real markup measured on the platform (14 §1.1). `css-qifyub` is a
  // generated class and is deliberately present in the fixture so the test
  // proves nothing depends on it.
  return `<span class="ant-page-header-heading-title css-qifyub"><div>` +
    `<span data-spm-anchor-id="1fb0bc23.da70672.0.i0.63345e7dUqVf6Y">${title}</span>` +
    `<span><span aria-describedby=":rg:" data-spm-anchor-id="1fb0bc23.da70672.0.i5.63345e7dUqVf6Y">/53ff</span></span>` +
    '</div></span>';
}

test('reads the batch id from the page header title', () => {
  const w = load(header('快速模式自动化评测-事实校验主需_batch38_703_1113_万象'));
  assert.equal(w.MSFVPageAdapter.readTaskId(), 'batch38');
});

test('does not depend on the data-spm attributes or generated classes', () => {
  const w = load(
    '<span class="ant-page-header-heading-title"><div><span>任务_batch7_99_别的后缀</span></div></span>',
  );
  assert.equal(w.MSFVPageAdapter.readTaskId(), 'batch7');
});

test('keeps the batch token verbatim, including alphanumerics', () => {
  const w = load(header('甲_batchB12x_乙'));
  assert.equal(w.MSFVPageAdapter.readTaskId(), 'batchB12x');
});

test('returns null and reports the candidates when two batches disagree', () => {
  const w = load(header('甲_batch38_乙') + header('丙_batch39_丁'));
  assert.equal(w.MSFVPageAdapter.readTaskId(), null);
  const seen = Array.from(w.MSFVPageAdapter.candidateTaskIds());
  assert.deepEqual(seen.sort(), ['batch38', 'batch39']);
});

test('falls back to the /task/<id> URL when there is no header', () => {
  const w = load('<div>no header here</div>', 'https://platform.example.com/task/208272');
  assert.equal(w.MSFVPageAdapter.readTaskId(), '208272');
});

test('returns null rather than a placeholder when nothing identifies the task', () => {
  const w = load('<div>no header here</div>', 'https://platform.example.com/');
  assert.equal(w.MSFVPageAdapter.readTaskId(), null);
});

test('the sample page carries the real header shape', () => {
  const html = fs.readFileSync(path.join(ROOT, 'demo', 'platform.html'), 'utf8');
  const dom = new JSDOM(html, { url: 'file:///demo/platform.html', runScripts: 'outside-only' });
  dom.window.eval(SELECTORS);
  dom.window.eval(ADAPTER);
  assert.equal(dom.window.MSFVPageAdapter.readTaskId(), 'batch38');
  // The invented attribute must be gone: it would silently mask a broken
  // header selector in live mode.
  assert.equal(dom.window.document.querySelector('[data-msfv-task-id]'), null);
});
