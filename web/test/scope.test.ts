/**
 * Panel scoping rules (03 §8): with two side panels open, an event or an item
 * of the other task must never reach this panel's current item or the bound
 * work-platform tab.
 */
import { describe, expect, it } from 'vitest';
import {
  clientMsgId, eventItemId, eventTaskId, isOwnEvent, ownsItem, pickCurrent,
} from '../../extension/sidepanel/src/scope';

const A = 'batch38';
const B = 'batch39';

const item = (id: string, task: string) => ({ item_id: id, task_id: task });

describe('event ownership', () => {
  it('reads the task id from a wrapped item or a bare field', () => {
    expect(eventTaskId({ payload: { item: { task_id: A } } })).toBe(A);
    expect(eventTaskId({ payload: { task_id: A } })).toBe(A);
    expect(eventTaskId({ payload: { item: { item_id: 'it_1' } } })).toBeUndefined();
  });

  it('prefers external_task_id on task.state, where task_id is internal', () => {
    const frame = { type: 'task.state', payload: { task_id: 't_abc', external_task_id: A } };
    expect(eventTaskId(frame)).toBe(A);
  });

  it('owns an item event only when the task id matches', () => {
    const state = { taskId: A, items: [item('it_a', A)] };
    expect(isOwnEvent(state, { payload: { item: { item_id: 'it_a', task_id: A } } })).toBe(true);
    expect(isOwnEvent(state, { payload: { item: { item_id: 'it_b', task_id: B } } })).toBe(false);
  });

  it('owns a task.state of this panel and ignores the other panel’s', () => {
    const state = { taskId: A, items: [] };
    expect(isOwnEvent(state, { type: 'task.state', payload: { task_id: A } })).toBe(true);
    expect(isOwnEvent(state, { type: 'task.state', payload: { task_id: B } })).toBe(false);
  });

  it('owns an error frame without a task id only when the item is known', () => {
    const state = { taskId: A, items: [item('it_a', A)] };
    expect(isOwnEvent(state, { type: 'error', payload: { item_id: 'it_a', code: 'E_INTERNAL' } })).toBe(true);
    expect(isOwnEvent(state, { type: 'error', payload: { item_id: 'it_b', code: 'E_INTERNAL' } })).toBe(false);
  });

  it('drops everything until the panel knows its task id', () => {
    const state = { taskId: null, items: [] };
    expect(isOwnEvent(state, { payload: { item: { item_id: 'it_a', task_id: A } } })).toBe(false);
  });

  it('drops an event that identifies neither a task nor a known item', () => {
    const state = { taskId: A, items: [] };
    expect(isOwnEvent(state, { payload: { code: 'E_INTERNAL' } })).toBe(false);
    expect(eventItemId({ payload: { item_id: '' } })).toBeUndefined();
  });
});

describe('outgoing operations', () => {
  it('refuses to submit an item of another task', () => {
    const state = { taskId: A, items: [] };
    expect(ownsItem(state, item('it_a', A))).toBe(true);
    expect(ownsItem(state, item('it_b', B))).toBe(false);
    expect(ownsItem(state, null)).toBe(false);
  });

  it('never falls back to another task’s item as current', () => {
    const items = [item('it_b', B), item('it_a', A)];
    expect(pickCurrent({ taskId: A, items, currentId: null })).toEqual(item('it_a', A));
    expect(pickCurrent({ taskId: A, items: [item('it_b', B)], currentId: null })).toBeNull();
    expect(pickCurrent({ taskId: A, items, currentId: 'it_a' })).toEqual(item('it_a', A));
    // A stale selection of the other task must not win.
    expect(pickCurrent({ taskId: A, items, currentId: 'it_b' })).toEqual(item('it_a', A));
    expect(pickCurrent({ taskId: null, items, currentId: 'it_a' })).toBeNull();
  });

  it('gives two panels different client message ids', () => {
    expect(clientMsgId(A, 'claim', 1, 'x')).not.toBe(clientMsgId(B, 'claim', 1, 'x'));
  });
});
