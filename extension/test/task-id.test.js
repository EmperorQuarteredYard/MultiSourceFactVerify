import test from 'node:test';
import assert from 'node:assert/strict';
import { belongsToBatch, extractBatchId, extractTaskIdFromUrl, normalizeTitle } from '../src/task-id.js';

test('batch_id：从前后缀都会变化的标题中取中间段', () => {
  const r = extractBatchId('快速模式自动化评测-事实校验主需_batch38_703_1113_万象 /53ff');
  assert.equal(r.batchId, 'batch38');
  assert.equal(normalizeTitle('  快速  模式 '), '快速 模式');
});

test('batch_id：多个不同值或没有命中都返回 null，不猜', () => {
  assert.equal(extractBatchId('_batch1_ 与 _batch2_').batchId, null);
  assert.deepEqual(extractBatchId('_batch1_ 与 _batch2_').candidates, ['batch1', 'batch2']);
  assert.equal(extractBatchId('没有批次').batchId, null);
});

test('同一个值重复出现仍可识别', () => {
  assert.equal(extractBatchId('_batch38_ 和 _batch38_').batchId, 'batch38');
});

test('URL 兜底 /task/<id>', () => {
  assert.equal(extractTaskIdFromUrl('https://x.test/task/abc-1'), 'abc-1');
  assert.equal(extractTaskIdFromUrl('https://x.test/other'), null);
});

test('事件按批次归域', () => {
  assert.equal(belongsToBatch('batch38', 'batch38'), true);
  assert.equal(belongsToBatch('batch39', 'batch38'), false);
  assert.equal(belongsToBatch(null, 'batch38'), false);
});
