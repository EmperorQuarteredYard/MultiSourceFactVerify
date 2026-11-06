'use strict';

/**
 * Side-panel page bridge tests (03 §2.1, §4.6, §6).
 *
 * What is under test is the seam that used to be missing: the side panel has no
 * direct access to the job platform, so every read / write / submit / probe goes
 * through `sidepanel/page-bridge.js`, which either relays to the background
 * worker (real mode) or drives the sample iframe (demo mode).
 *
 * These tests use a fake `chrome.runtime` and a fake iframe. They do not prove
 * the real extension works in Chrome — that needs the store build — but they do
 * fix the contract between the panel and the worker.
 */

const test = require('node:test');
const assert = require('node:assert/strict');
const path = require('node:path');

const ROOT = path.resolve(__dirname, '..', '..');

function freshBridge() {
  const file = path.join(ROOT, 'extension/sidepanel/page-bridge.js');
  delete require.cache[require.resolve(file)];
  const bridge = require(file);
  return bridge;
}

/** A `chrome` stub that records broker messages and answers from `handlers`. */
function installChrome(handlers) {
  const sent = [];
  const chrome = {
    runtime: {
      lastError: null,
      sendMessage(msg, cb) {
        sent.push(msg);
        const h = handlers[msg.kind];
        if (!h) {
          cb({ ok: false, error: 'no handler for ' + msg.kind });
          return;
        }
        Promise.resolve(h(msg)).then((reply) => cb(reply));
      },
    },
  };
  global.chrome = chrome;
  return { chrome, sent };
}

function demoFrame(text) {
  const adapter = {
    readTaskId: () => '208272',
    readFactId: () => 'N9001',
    readClaim: () => '公司于 1999 年成立于深圳',
    writeResult: (r) => ({ ok: true, failed: [] }),
    clickSubmitAndContinue: () => true,
    clickSubmitAndStop: () => true,
  };
  return {
    contentWindow: {
      MSFVPageAdapter: adapter,
      advanceFact() {},
      document: { body: { innerText: text } },
    },
  };
}

const probe = {
  hitRawKeyText(fragments, pageText) {
    return fragments.map((f) => String(pageText).includes(String(f)));
  },
  summariseResult(hits) {
    if (!hits.length) return { result: 'na', hits: 0, total: 0 };
    const found = hits.filter(Boolean).length;
    if (found === hits.length) return { result: 'all', hits: found, total: hits.length };
    if (found === 0) return { result: 'none', hits: 0, total: hits.length };
    return { result: 'partial', hits: found, total: hits.length };
  },
};

test('live mode relays reads to the bound tab through the worker', async () => {
  delete global.chrome;
  const { sent } = installChrome({
    relay: () => ({ ok: true, reply: { task_id: '208272', fact_id: 'N0021', claim: '陈述' } }),
  });
  global.MSFVEvidenceProbe = probe;

  const bridge = freshBridge();
  const page = bridge.make({ mode: 'live', tabId: () => 42 });
  const read = await page.read();

  assert.deepEqual(read, { task_id: '208272', fact_id: 'N0021', claim: '陈述' });
  assert.equal(sent.length, 1);
  assert.equal(sent[0].__broker, true);
  assert.equal(sent[0].kind, 'relay');
  assert.equal(sent[0].tabId, 42);
  assert.deepEqual(sent[0].envelope, { __broker: true, kind: 'read', payload: {} });
});

test('live mode focuses the tab before writing (03 §7.2)', async () => {
  installChrome({
    'focus-tab': () => ({ ok: true, tabId: 42 }),
    relay: () => ({ ok: true, reply: { ok: true, failed: [], attempts: 1 } }),
  });

  const bridge = freshBridge();
  const page = bridge.make({ mode: 'live', tabId: () => 42 });
  const res = await page.write({ adoption_status: 'adopt', explanation: 'x', links: [] });

  assert.deepEqual(res, { ok: true, failed: [], attempts: 1 });
});

test('live mode submits by clicking on the page and reports the platform reaction', async () => {
  const { sent } = installChrome({
    relay: (msg) => ({ ok: true, reply: msg.envelope.kind === 'stop'
      ? { ok: true, snapshot: {} }
      : { ok: false, reason: 'no_change' } }),
  });

  const bridge = freshBridge();
  const page = bridge.make({ mode: 'live', tabId: () => 7 });

  assert.equal((await page.submit('continue')).ok, false);
  assert.equal((await page.submit('stop')).ok, true);
  assert.deepEqual(sent.map((m) => m.envelope.kind), ['continue', 'stop']);
});

test('live mode probes an evidence tab and maps the worker verdict', async () => {
  installChrome({
    'probe-evidence': () => ({
      ok: true, page_state: 'error_custom', result: { result: 'none', hits: 0, total: 2 },
      signals: { title: '服务器错误' },
    }),
  });

  const bridge = freshBridge();
  const page = bridge.make({ mode: 'live', tabId: () => 9 });
  const res = await page.probe({ content_id: 'ct_1', link: 'https://x.example', raw_key_text: ['a', 'b'] });

  assert.equal(res.state, 'error_custom');
  assert.equal(res.hit.result, 'none');
  assert.equal(res.detail, '服务器错误');
});

test('a probe failure is reported as unreachable, never as fine', async () => {
  installChrome({
    'probe-evidence': () => ({ ok: false, error: 'Could not establish connection' }),
  });

  const bridge = freshBridge();
  const page = bridge.make({ mode: 'live', tabId: () => 9 });
  const res = await page.probe({ content_id: 'ct_1', link: 'https://x.example', raw_key_text: [] });

  assert.equal(res.state, 'error');
  assert.match(res.detail, /Could not establish/);
});

test('an unbound tab is refused instead of silently reading nothing', async () => {
  installChrome({ relay: () => ({ ok: true, reply: {} }) });

  const bridge = freshBridge();
  const page = bridge.make({ mode: 'live', tabId: () => null });

  await assert.rejects(() => page.read(), /没有绑定的目标标签页/);
  const res = await page.probe({ content_id: 'ct_1', link: 'x', raw_key_text: [] });
  assert.equal(res.state, 'ok');
  assert.equal(res.detail, '未绑定目标标签页');
});

test('demo mode drives the sample iframe and never touches chrome', async () => {
  const { sent } = installChrome({});
  global.MSFVEvidenceProbe = probe;

  const bridge = freshBridge();
  const frame = demoFrame('该公司成立于 2001 年，总部位于深圳');
  const page = bridge.make({ mode: 'demo', frame: () => frame });

  assert.deepEqual(await page.read(), { task_id: '208272', fact_id: 'N9001', claim: '公司于 1999 年成立于深圳' });
  assert.deepEqual(await page.write({ adoption_status: 'adopt', explanation: '', links: [] }), { ok: true, failed: [], attempts: 1 });
  assert.equal((await page.submit('continue')).ok, true);

  const res = await page.probe({ content_id: 'c1', link: 'https://a.example', raw_key_text: ['2001', '1999'] });
  assert.equal(res.state, 'ok');
  assert.equal(res.hit.result, 'partial');
  assert.equal(sent.length, 0, 'demo mode must not reach the background worker');
});

test('demo mode caches a probe per URL for 5 minutes (03 §4.5)', async () => {
  installChrome({});
  let calls = 0;
  global.MSFVEvidenceProbe = Object.assign({}, probe, {
    hitRawKeyText(fragments, pageText) { calls += 1; return probe.hitRawKeyText(fragments, pageText); },
  });

  const bridge = freshBridge();
  const page = bridge.make({ mode: 'demo', frame: () => demoFrame('内容') });

  await page.probe({ content_id: 'c1', link: 'https://same.example', raw_key_text: ['内容'] });
  await page.probe({ content_id: 'c2', link: 'https://same.example', raw_key_text: ['内容'] });
  assert.equal(calls, 1);

  await page.probe({ content_id: 'c3', link: 'https://other.example', raw_key_text: ['内容'] });
  assert.equal(calls, 2);
});
