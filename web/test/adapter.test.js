'use strict';

/**
 * Adapter + probe tests (03 §2.2, §4.2–4.3).
 *
 * The DOM here is hand-built to the selector table the adapter targets, which
 * is the point: it fixes what "the page we expect" means. It is NOT evidence
 * about the real platform — that DOM has never been verified (03 §2.2).
 */

const test = require('node:test');
const assert = require('node:assert/strict');

const dom = require('../../tools/dom-stub.js');

function freshModules() {
  dom.install();
  // The adapter/probe read `document` at call time, so reload them per test.
  for (const f of ['../../extension/src/selectors.js', '../../extension/src/claim-adapter.js', '../../extension/src/evidence-probe.js']) {
    delete require.cache[require.resolve(f)];
  }
  const selectors = require('../../extension/src/selectors.js');
  const adapter = require('../../extension/src/claim-adapter.js');
  const probe = require('../../extension/src/evidence-probe.js');
  return { selectors, adapter, probe };
}

function buildPlatformPage() {
  const doc = global.document;
  const body = doc.body;

  const card = (title, bodyHtmlOrNodes) => {
    const root = doc.createElement('div');
    root.classList.add('ant-pro-card');
    const head = doc.createElement('div');
    head.classList.add('ant-pro-card-title');
    const titleEl = doc.createElement('span');
    titleEl.textContent = title;
    head.appendChild(titleEl);
    root.appendChild(head);
    const bodyEl = doc.createElement('div');
    bodyEl.classList.add('ant-pro-card-body');
    const content = doc.createElement('div');
    content.classList.add('content');
    bodyEl.appendChild(content);
    if (typeof bodyHtmlOrNodes === 'string') {
      const valueEl = doc.createElement('div');
      valueEl.classList.add('llm-mt-8');
      valueEl.classList.add('llm-mb-3');
      valueEl.textContent = bodyHtmlOrNodes;
      content.appendChild(valueEl);
    }
    root.appendChild(bodyEl);
    body.appendChild(root);
    return content;
  };

  card('Fact_ID', 'N0021');
  card('待改写事实点', '公司于 1999 年成立于深圳');

  const radios = doc.createElement('fieldset');
  radios.id = 'adoption_status';
  for (const [label, value] of [['采纳', 'adopt'], ['改写', 'rewrite'], ['无法确定', 'undetermined']]) {
    const wrap = doc.createElement('label');
    const input = doc.createElement('input');
    input.setAttribute('type', 'radio');
    input.setAttribute('value', value);
    wrap.appendChild(input);
    wrap.appendChild(doc.createTextNode(label));
    radios.appendChild(wrap);
  }
  body.appendChild(radios);

  for (const id of ['rewritten_fact', 'verification_explanation', 'evidence_link']) {
    const area = doc.createElement('textarea');
    area.id = id;
    body.appendChild(area);
  }

  for (const label of ['提交并继续抢单', '提交并停止抢单']) {
    const btn = doc.createElement('button');
    btn.textContent = label;
    body.appendChild(btn);
  }
}

test('selector table is versioned and has no generated class names', () => {
  const { selectors } = freshModules();
  assert.equal(typeof selectors.version, 'number');
  const flat = JSON.stringify(selectors);
  // 02 §1.1 / 03 §2.2: never locate by hash-like generated class names.
  assert.ok(!/css-[a-z0-9]{6,}/.test(flat), 'selector table contains a generated css- class');
  assert.ok(!/___[A-Za-z]+/.test(flat), 'selector table contains a hashed module class');
});

test('adapter reads task id, fact id and claim', () => {
  const { adapter } = freshModules();
  buildPlatformPage();
  assert.equal(adapter.readFactId(), 'N0021');
  assert.equal(adapter.readClaim(), '公司于 1999 年成立于深圳');
  assert.equal(adapter.isReady(), true);
  assert.deepEqual(adapter.candidateTitles(), ['Fact_ID', '待改写事实点']);
});

test('adapter writes every field and reports success', () => {
  const { adapter } = freshModules();
  buildPlatformPage();
  const result = adapter.writeResult({
    adoption_status: 'rewrite',
    rewritten_claim: '公司于 2001 年成立于深圳',
    explanation: '查证说明正文',
    links: ['https://a.example/1', 'https://b.example/2'],
  });
  assert.deepEqual(result, { ok: true, failed: [] });
  assert.equal(global.document.getElementById('rewritten_fact').value, '公司于 2001 年成立于深圳');
  assert.equal(global.document.getElementById('verification_explanation').value, '查证说明正文');
  assert.equal(global.document.getElementById('evidence_link').value, 'https://a.example/1\nhttps://b.example/2');
  const checked = global.document.querySelector('#adoption_status input[type=radio]:checked');
  assert.equal(checked.value, 'rewrite');
});

test('adapter skips the rewrite box for non-rewrite outcomes (02 §1.1)', () => {
  const { adapter } = freshModules();
  buildPlatformPage();
  const result = adapter.writeResult({
    adoption_status: 'adopt',
    rewritten_claim: 'should not be written',
    explanation: '说明',
    links: [],
  });
  assert.deepEqual(result, { ok: true, failed: [] });
  assert.equal(global.document.getElementById('rewritten_fact').value, '');
});

test('adapter reports missing fields instead of throwing', () => {
  const { adapter } = freshModules();
  global.document.body = new dom.Element('body'); // empty page
  const result = adapter.writeResult({ adoption_status: 'rewrite', rewritten_claim: 'x', explanation: 'y', links: [] });
  assert.equal(result.ok, false);
  assert.ok(result.failed.includes('explanation'));
  assert.ok(result.failed.includes('evidence_links'));
});

test('adapter clicks the platform buttons by their label text', () => {
  const { adapter } = freshModules();
  buildPlatformPage();
  const buttons = global.document.querySelectorAll('button');
  const clicked = [];
  for (const b of buttons) b.addEventListener('click', () => clicked.push(b.textContent));
  assert.equal(adapter.clickSubmitAndContinue(), true);
  assert.equal(adapter.clickSubmitAndStop(), true);
  assert.deepEqual(clicked, ['提交并继续抢单', '提交并停止抢单']);
});

test('missing buttons return false rather than throwing', () => {
  const { adapter } = freshModules();
  global.document.body = new dom.Element('body');
  assert.equal(adapter.clickSubmitAndContinue(), false);
  assert.equal(adapter.clickSubmitAndStop(), false);
});

// ---- write verification (14 §5) -----------------------------------------

test('writeResult verifies that the values stuck, not just that they were set', () => {
  const { adapter } = freshModules();
  buildPlatformPage();
  // A React component that discards the write and re-renders its old value.
  const area = global.document.getElementById('verification_explanation');
  const proto = Object.getPrototypeOf(area);
  const original = Object.getOwnPropertyDescriptor(proto, 'value');
  Object.defineProperty(area, 'value', {
    configurable: true,
    get() { return 'stale'; },
    set() { /* swallow the write */ },
  });

  const res = adapter.writeResult({ adoption_status: 'adopt', explanation: '新说明', links: [] });
  assert.equal(res.ok, false);
  assert.ok(res.failed.includes('explanation'), 'a reverted write must be reported');
  // And the page is left as it was, which is what the caller now knows about.
  Object.defineProperty(area, 'value', original);
});

test('evidence links are deduped after normalisation before writing (14 §5)', () => {
  const { adapter } = freshModules();
  buildPlatformPage();
  const res = adapter.writeResult({
    adoption_status: 'adopt',
    explanation: '说明',
    links: ['https://a.example/x', 'https://a.example/x/', ' https://b.example/y ', '', 'https://b.example/y'],
  });
  assert.deepEqual(res, { ok: true, failed: [] });
  assert.equal(global.document.getElementById('evidence_link').value,
    'https://a.example/x\nhttps://b.example/y');
});

test('writeVerified retries a write that does not stick', async () => {
  const { adapter } = freshModules();
  buildPlatformPage();
  const area = global.document.getElementById('verification_explanation');
  const original = Object.getOwnPropertyDescriptor(global.HTMLTextAreaElement.prototype, 'value');
  // The stub shares one prototype between inputs and textareas, so only the
  // textarea path is intercepted. The first write to `area` is swallowed (a
  // React re-render discarding it); later ones survive.
  const seen = new Map();
  Object.defineProperty(global.HTMLTextAreaElement.prototype, 'value', {
    configurable: true,
    get() {
      if (this.tagName !== 'TEXTAREA') return original.get.call(this);
      const r = seen.get(this);
      return r ? r.value : '';
    },
    set(v) {
      if (this.tagName !== 'TEXTAREA') return original.set.call(this, String(v));
      const r = seen.get(this) || { count: 0, value: '' };
      r.count += 1;
      if (!(this === area && r.count === 1)) r.value = String(v);
      seen.set(this, r);
    },
  });

  const res = await adapter.writeVerified(
    { adoption_status: 'adopt', explanation: '会重写的说明', links: [] },
    { attempts: 3, intervalMs: 1, timeoutMs: 50 },
  );
  assert.equal(res.ok, true, 'the second attempt should stick');
  assert.equal(res.attempts, 2);
  assert.equal(area.value, '会重写的说明');
  Object.defineProperty(global.HTMLTextAreaElement.prototype, 'value', original);
});

test('adoption is matched by business value or by the Chinese label (14 §2)', () => {
  const { adapter } = freshModules();
  buildPlatformPage();
  // The page spells the value as the label, which is what the real platform does.
  const radios = global.document.querySelectorAll('#adoption_status input[type=radio]');
  radios[1].setAttribute('value', '改写');
  const res = adapter.writeResult({ adoption_status: 'rewrite', rewritten_claim: '新', explanation: '说明', links: [] });
  assert.equal(res.ok, true);
  assert.equal(global.document.querySelector('#adoption_status input[type=radio]:checked'), radios[1]);
});

// ---- submit criteria (14 §4) --------------------------------------------

function stateOf(overrides) {
  return Object.assign({
    present: true, label: '提交并继续抢单', busy: false, feedback: 0,
    explanation: '说明', links: 'https://a.example',
  }, overrides);
}

test('submit is considered landed only when one of the five signals appears (14 §4)', () => {
  const { adapter } = freshModules();
  const prev = stateOf({});
  assert.equal(adapter.submitLanded(prev, stateOf({})), false, 'no change is not a submit');
  assert.equal(adapter.submitLanded(prev, stateOf({ present: false })), true, 'button gone');
  assert.equal(adapter.submitLanded(prev, stateOf({ busy: true })), true, 'button busy');
  assert.equal(adapter.submitLanded(prev, stateOf({ label: '提交中' })), true, 'label changed');
  assert.equal(adapter.submitLanded(prev, stateOf({ feedback: 1 })), true, 'feedback element');
  assert.equal(adapter.submitLanded(prev, stateOf({ explanation: '', links: '' })), true, 'form cleared');
});

test('a form that was already empty does not count as cleared', () => {
  const { adapter } = freshModules();
  const prev = stateOf({ explanation: '', links: '' });
  assert.equal(adapter.submitLanded(prev, stateOf({ explanation: '', links: '' })), false);
});

test('submitAndWait resolves ok=false when the platform ignores the click', async () => {
  const { adapter } = freshModules();
  buildPlatformPage(); // clicking the demo button does not change anything
  const res = await adapter.submitAndWait('continue', { timeoutMs: 30, intervalMs: 5 });
  assert.equal(res.ok, false);
  assert.equal(res.reason, 'no_change');
});

test('submitAndWait resolves ok=true when the button disappears', async () => {
  const { adapter } = freshModules();
  buildPlatformPage();
  const btn = Array.from(global.document.querySelectorAll('button'))
    .find((b) => b.textContent === '提交并继续抢单');
  btn.addEventListener('click', () => btn.remove());
  const res = await adapter.submitAndWait('continue', { timeoutMs: 200, intervalMs: 5 });
  assert.equal(res.ok, true);
});

// ---- raw_key_text matching (03 §4.3) ------------------------------------

test('raw_key_text is substring matching, not token matching', () => {
  const { probe } = freshModules();
  const text = '该公司成立于2001年，注册资本5000余万元，约12%的员工在深圳。';
  // Very short fragment in the middle of a run of characters.
  assert.deepEqual(probe.hitRawKeyText(['2001'], text), [true]);
  assert.deepEqual(probe.hitRawKeyText(['5000余'], text), [true]);
  assert.deepEqual(probe.hitRawKeyText(['约12%'], text), [true]);
  assert.deepEqual(probe.hitRawKeyText(['1999'], text), [false]);
});

test('normalisation only affects comparison (whitespace, width, case)', () => {
  const { probe } = freshModules();
  const text = 'Acme  Ｃｏｒｐｏｒａｔｉｏｎ  is here';
  assert.deepEqual(probe.hitRawKeyText(['acme corporation'], text), [true]);
  assert.deepEqual(probe.hitRawKeyText(['ACME'], text), [true]);
});

test('empty fragments never count as a hit', () => {
  const { probe } = freshModules();
  assert.deepEqual(probe.hitRawKeyText(['', '   '], 'any text'), [false, false]);
});

test('hit summary covers all/partial/none/na', () => {
  const { probe } = freshModules();
  assert.deepEqual(probe.summariseResult([true, true]), { result: 'all', hits: 2, total: 2, hit_rate: 1 });
  assert.deepEqual(probe.summariseResult([true, false]), { result: 'partial', hits: 1, total: 2, hit_rate: 0.5 });
  assert.deepEqual(probe.summariseResult([false, false]), { result: 'none', hits: 0, total: 2, hit_rate: 0 });
  // 03 §4.3: no fragments at all is n/a, never "none", and never divides by zero.
  const na = probe.summariseResult([]);
  assert.equal(na.result, 'na');
  assert.equal(na.hit_rate, null);
});

test('page classification covers 5xx, keyword errors and downloads', () => {
  const { probe } = freshModules();
  const doc = global.document;
  doc.body = new dom.Element('body');
  doc.body.textContent = '正常内容';
  assert.equal(probe.classify({ statusCode: 200 }), 'ok');
  assert.equal(probe.classify({ statusCode: 502 }), 'error');
  assert.equal(probe.classify({ contentType: 'application/pdf' }), 'download');
  assert.equal(probe.classify({ finalUrl: 'https://x.example/a/b.zip' }), 'download');

  doc.body.textContent = 'Bad Gateway';
  assert.equal(probe.classify({ statusCode: 200 }), 'error_custom');

  doc.body.textContent = '正常内容';
  const password = doc.createElement('input');
  password.setAttribute('type', 'password');
  doc.body.appendChild(password);
  assert.equal(probe.classify({ statusCode: 200 }), 'login_required');
});
