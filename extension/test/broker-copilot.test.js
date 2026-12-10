import test from 'node:test';
import assert from 'node:assert/strict';
import { connectionState, envelope, fanout, isBrokerMessage, isResponseTo } from '../src/broker.js';
import { createProbeCache, judgeProbe, probeUrl } from '../src/copilot.js';

test('信封：必须带 __broker、合法 kind / channel', () => {
  const msg = envelope('cmd', 'page', { a: 1 }, { reqId: 'r1', source: 'sidepanel' });
  assert.deepEqual(msg, { __broker: true, kind: 'cmd', channel: 'page', payload: { a: 1 }, reqId: 'r1', source: 'sidepanel' });
  assert.equal(isBrokerMessage(msg), true);
  assert.equal(isBrokerMessage({ kind: 'cmd' }), false);
  assert.throws(() => envelope('bad', 'page'));
  assert.throws(() => envelope('cmd', 'bad'));
});

test('广播按通道扇出；响应按 reqId 配对', () => {
  const boxes = [{ channel: 'page', inbox: [] }, { channel: ['page', 'probe'], inbox: [] }, { channel: 'tabs', inbox: [] }];
  const msg = envelope('evt', 'page', {});
  const out = fanout(boxes, msg);
  assert.equal(out[0].inbox.length, 1);
  assert.equal(out[1].inbox.length, 1);
  assert.equal(out[2].inbox.length, 0);

  const req = envelope('cmd', 'probe', {}, { reqId: 'r1' });
  assert.equal(isResponseTo(envelope('res', 'probe', {}, { reqId: 'r1' }), req), true);
  assert.equal(isResponseTo(envelope('res', 'tabs', {}, { reqId: 'r1' }), req), false);
});

test('连接状态：断线 / 连接中 / 在线 / 心跳超时', () => {
  assert.equal(connectionState({ connected: false, now: 100 }), 'offline');
  assert.equal(connectionState({ connected: true, now: 100 }), 'connecting');
  assert.equal(connectionState({ connected: true, lastPongAt: 100, now: 1000 }), 'online');
  assert.equal(connectionState({ connected: true, lastPongAt: 0, now: 61_000 }), 'stale');
});

test('探测缓存 5 分钟过期', () => {
  let t = 0;
  const cache = createProbeCache({ ttlMs: 1000, now: () => t });
  cache.set('https://a.test', { ok: 1 });
  assert.deepEqual(cache.get('https://a.test'), { ok: 1 });
  t = 1001;
  assert.equal(cache.get('https://a.test'), null);
});

test('probeUrl：读取正文与最终 URL，异常返回 n/a 输入', async () => {
  const probe = await probeUrl('https://a.test', {
    fetchImpl: async () => ({
      status: 200,
      url: 'https://a.test/final',
      headers: { get: () => 'text/html; charset=utf-8' },
      text: async () => '<html><title>关于我们</title><body>成立于 2001 年</body></html>',
    }),
  });
  assert.equal(probe.status, 200);
  assert.equal(probe.finalUrl, 'https://a.test/final');
  const verdict = judgeProbe({ probe, rawKeyTexts: ['2001'] });
  assert.equal(verdict.pageState, 'ok');
  assert.equal(verdict.hit.result, 'all');
  assert.equal(verdict.body, 'green');
  assert.equal(verdict.autoUnrelated, false);

  const failed = await probeUrl('https://b.test', { fetchImpl: async () => { throw new Error('network'); } });
  assert.equal(failed.status, 0);
  assert.equal(judgeProbe({ probe: failed, rawKeyTexts: [] }).pageState, 'n/a');
});

test('judgeProbe：登录页不自动置无关，下载类不改状态', () => {
  const login = judgeProbe({
    probe: { status: 200, finalUrl: 'https://a.test/login', contentType: 'text/html', bodyText: '<form><input type="password"></form>' },
    rawKeyTexts: ['2001'],
  });
  assert.equal(login.pageState, 'login_required');
  assert.equal(login.autoUnrelated, false);

  const download = judgeProbe({
    probe: { status: 200, finalUrl: 'https://a.test/f.zip', contentType: 'application/zip', bodyText: '' },
    rawKeyTexts: ['2001'],
  });
  assert.equal(download.pageState, 'download');
  assert.equal(download.autoUnrelated, false);
});
