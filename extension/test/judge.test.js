import test from 'node:test';
import assert from 'node:assert/strict';
import {
  canOverwrite,
  classifyPage,
  isDownloadContentType,
  isMicrosoftDocHost,
  judgeEvidence,
  judgeHits,
  nextEvent,
  normalizeForMatch,
} from '../src/judge.js';

test('raw_key_text 子串匹配：全部 / 部分 / 没有 / n/a', () => {
  assert.deepEqual(judgeHits(['2001', '深圳'], '该公司 2001 年成立于深圳').result, 'all');
  assert.deepEqual(judgeHits(['2001', '北京'], '该公司 2001 年成立于深圳').result, 'partial');
  assert.deepEqual(judgeHits(['北京'], '该公司 2001 年成立于深圳').result, 'none');
  assert.deepEqual(judgeHits([], '任意文本'), { hits: [], result: 'n/a', hitRate: null });
  assert.deepEqual(judgeHits(['  '], '任意文本').result, 'n/a');
});

test('归一化只用于比对：全角、空白、大小写、零宽', () => {
  assert.equal(normalizeForMatch('Ａ  Ｂ​'), 'a b');
  assert.equal(judgeHits(['ABC'], 'ａｂｃ').result, 'all');
  assert.equal(judgeHits(['a b'], 'a\n\nb').result, 'all');
});

test('命中率与极短片段不要求唯一', () => {
  const r = judgeHits(['2001'], '2001 与 2001');
  assert.equal(r.result, 'all');
  assert.equal(r.hitRate, 1);
});

test('页面状态：5xx / 自定义错误页 / 登录页 / 跳首页 / 下载 / 正常', () => {
  assert.equal(classifyPage({ status: 502 }), 'error');
  assert.equal(classifyPage({ status: 200, title: 'Bad Gateway' }), 'error_custom');
  assert.equal(classifyPage({ status: 200, snippet: '抱歉，页面不存在' }), 'error_custom');
  assert.equal(classifyPage({ status: 200, hasLoginForm: true }), 'login_required');
  assert.equal(classifyPage({ status: 200, finalUrl: 'https://site.test/', hasKeyHit: false }), 'redirect_home');
  assert.equal(classifyPage({ status: 200, finalUrl: 'https://site.test/', hasKeyHit: true }), 'ok');
  assert.equal(classifyPage({ status: 0 }), 'n/a');
});

test('Microsoft 文档域与二进制类型视为下载类', () => {
  assert.equal(isMicrosoftDocHost('https://docs.microsoft.com/x'), true);
  assert.equal(isMicrosoftDocHost('https://evil.test/docs.microsoft.com'), false);
  assert.equal(isDownloadContentType('application/octet-stream'), true);
  assert.equal(isDownloadContentType('application/pdf'), true);
  assert.equal(isDownloadContentType('text/html; charset=utf-8'), false);
});

test('染色与自动置无关：错误页红；下载/登录/n-a 不自动置无关', () => {
  const bad = judgeEvidence({ pageState: 'error', hitResult: 'none', authority: true });
  assert.equal(bad.prefix, 'red');
  assert.equal(bad.body, 'red');
  assert.equal(bad.autoUnrelated, true);
  assert.equal(bad.reason, 'page_error');

  for (const pageState of ['download', 'login_required', 'n/a', 'unchecked']) {
    const v = judgeEvidence({ pageState, hitResult: 'none' });
    assert.equal(v.autoUnrelated, false, pageState);
  }

  assert.equal(judgeEvidence({ pageState: 'ok', hitResult: 'partial', authority: false }).prefix, 'yellow');
  assert.equal(judgeEvidence({ pageState: 'ok', hitResult: 'all', authority: true }).prefix, 'green');
});

test('人工反馈不被 copilot 覆盖', () => {
  assert.equal(canOverwrite('human', 'copilot'), false);
  assert.equal(canOverwrite('copilot', 'human'), true);
  assert.equal(canOverwrite('model', 'copilot'), true);
});

test('事件序号：去重与缺口', () => {
  assert.deepEqual(nextEvent(10, 10), { apply: false, gap: false, lastEventId: 10 });
  assert.deepEqual(nextEvent(10, 12), { apply: true, gap: true, lastEventId: 12 });
  assert.deepEqual(nextEvent(10, 11), { apply: true, gap: false, lastEventId: 11 });
});
