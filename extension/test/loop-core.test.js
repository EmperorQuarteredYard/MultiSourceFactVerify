import test from 'node:test';
import assert from 'node:assert/strict';
import {
  applyEvent,
  canWrite,
  clientMsgId,
  initialState,
  makeHello,
  makeProbeReport,
  makeReview,
  makeTaskSubmit,
  nextReconnectDelay,
  queueHead,
  reviewActionFor,
} from '../src/loop-core.js';

test('hello / task.submit / task.review / probe.report 信封', () => {
  assert.deepEqual(makeHello({ appKey: 'ak_x', lastEventId: 3 }), {
    v: 1, type: 'hello', payload: { app_key: 'ak_x', client_version: '0.1.0', last_event_id: 3 },
  });
  assert.throws(() => makeHello({ appKey: '' }));

  const submit = makeTaskSubmit({ batchId: 'batch38', factId: 'N1', taskText: '陈述', rigor: 'full', clientMsgId: 'cm_1' });
  assert.equal(submit.type, 'task.submit');
  assert.equal(submit.payload.annotation_tasks[0].batch_id, 'batch38');
  assert.throws(() => makeTaskSubmit({ factId: '', taskText: 'x', clientMsgId: 'c' }));

  assert.deepEqual(makeReview({ taskId: 'at_1', action: 'confirm', externalAction: 'continue' }), {
    v: 1, type: 'task.review', payload: { task_id: 'at_1', action: 'confirm', external_action: 'continue' },
  });
  assert.equal(makeReview({ taskId: 'at_1', action: 'skip', externalAction: 'continue' }).payload.external_action, undefined);

  const probe = makeProbeReport({ taskId: 'at_1', clientMsgId: 'cm_p', results: [{ content_id: 'ct_1', page_state: 'ok', hit_result: 'all' }] });
  assert.equal(probe.type, 'probe.report');
  assert.match(clientMsgId(), /^cm_\d+_[a-z0-9]+$/);
});

test('事件归域：其他批次不切换当前任务', () => {
  let state = initialState();
  state = applyEvent(state, { type: 'hello_ack', payload: { user_id: 'u1', authority: 'cobuilder', rigors: ['full'], selectors_version: 5 } }, 'batch38').state;
  assert.equal(state.connected, true);
  assert.equal(state.selectorsVersion, 5);

  const other = applyEvent(state, { type: 'task.created', event_id: 2, payload: { task: { task_id: 'at_2', batch_id: 'batch39', fact_id: 'N2' } } }, 'batch38');
  assert.equal(other.applied, false);
  assert.equal(other.otherWindow, true);
  assert.equal(other.state.currentTask, null);

  const own = applyEvent(state, { type: 'task.created', event_id: 3, payload: { task: { task_id: 'at_1', batch_id: 'batch38', fact_id: 'N1', row_seq: 2 } } }, 'batch38');
  assert.equal(own.state.currentTask.task_id, 'at_1');
  assert.equal(own.state.lastEventId, 3);

  const second = applyEvent(own.state, { type: 'task.created', event_id: 4, payload: { task: { task_id: 'at_2', batch_id: 'batch38', fact_id: 'N2', row_seq: 1 } } }, 'batch38');
  assert.equal(second.state.queue.length, 2);
  assert.equal(queueHead(second.state.queue).row_seq, 1);
});

test('重复 event_id 不推进游标；batch.state 归域；E_KEY_INVALID 进未授权态', () => {
  let state = { ...initialState(), lastEventId: 10, connected: true };
  state = applyEvent(state, { type: 'pong', event_id: 10 }, 'batch38').state;
  assert.equal(state.lastEventId, 10);

  const otherBatch = applyEvent(state, { type: 'batch.state', event_id: 11, payload: { batch_id: 'batch39', stage: 'running' } }, 'batch38');
  assert.equal(otherBatch.applied, false);

  const own = applyEvent(state, { type: 'batch.state', event_id: 12, payload: { batch_id: 'batch38', stage: 'running', progress: 0.5 } }, 'batch38');
  assert.equal(own.state.batch.stage, 'running');

  const bad = applyEvent(own.state, { type: 'error', payload: { code: 'E_KEY_INVALID', message: 'invalid' } }, 'batch38');
  assert.equal(bad.state.authorized, false);
  assert.equal(canWrite(bad.state), false);
});

test('断线禁用写操作；submit 间隔与重试动作', () => {
  assert.equal(canWrite({ connected: false, authorized: true }), false);
  assert.equal(canWrite({ connected: true, authorized: false }), false);
  assert.equal(canWrite({ connected: true, authorized: true }), true);
  assert.deepEqual(reviewActionFor({ action: 'continue', accepted: true }), { action: 'confirm', externalAction: 'continue' });
  assert.deepEqual(reviewActionFor({ action: 'continue', accepted: false }), { action: 'confirm', externalAction: 'failed' });
  assert.deepEqual(reviewActionFor({ action: 'skip' }), { action: 'skip' });
  assert.deepEqual([0, 1, 2, 3, 4, 5, 9].map(nextReconnectDelay), [1000, 2000, 4000, 8000, 16000, 30000, 30000]);
});
