/**
 * Panel scoping by task id (03 §8, B1).
 *
 * Several side panels can run at once, each bound to a different work platform
 * tab, and every panel shares one WebSocket event stream per user (06 §3.2).
 * Without a scope, panel B would take panel A's item as "current" and write
 * A's result into B's page. The rule therefore is:
 *
 *   - an event is owned only when its `task_id` equals this panel's;
 *   - an event with no `task_id` (some `error` frames) is owned only when its
 *     `item_id` is already known to this panel;
 *   - everything else is counted, never applied (03 §8: an event of unknown
 *     origin is dropped).
 *
 * These are pure functions so the rules can be tested without a socket.
 */

export interface ScopeItem {
  item_id: string;
  task_id: string;
}

export interface ScopeState {
  taskId: string | null;
  items: ScopeItem[];
}

/** Which task an event belongs to, or undefined when it does not say. */
export function eventTaskId(frame: any): string | undefined {
  const payload = frame?.payload;
  if (!payload) return undefined;
  // `task.state` / `task.done` carry the internal id in `task_id` and the
  // platform id in `external_task_id`; the panel scopes on the latter (06 §3.3).
  const external = payload.external_task_id;
  if (typeof external === 'string' && external) return external;
  const fromItem = payload.item?.task_id;
  if (typeof fromItem === 'string' && fromItem) return fromItem;
  const direct = payload.task_id;
  if (typeof direct === 'string' && direct) return direct;
  return undefined;
}

/** Which item an event refers to, or undefined when it does not say. */
export function eventItemId(frame: any): string | undefined {
  const payload = frame?.payload;
  if (!payload) return undefined;
  for (const key of ['item_id']) {
    const v = payload[key];
    if (typeof v === 'string' && v) return v;
  }
  const nested = payload.item?.item_id;
  if (typeof nested === 'string' && nested) return nested;
  return undefined;
}

/**
 * Whether this panel may apply the event.
 *
 * A panel without a task id applies nothing: until the page has been read, it
 * cannot tell its own events from another panel's.
 */
export function isOwnEvent(state: ScopeState, frame: any): boolean {
  if (!state.taskId) return false;
  const taskId = eventTaskId(frame);
  if (taskId !== undefined) return taskId === state.taskId;
  const itemId = eventItemId(frame);
  if (itemId !== undefined) return state.items.some((it) => it.item_id === itemId);
  return false;
}

/**
 * Whether an item may be shown/submitted by this panel. Used on every outgoing
 * message, so a stale `currentId` can never write another task's result into
 * the bound tab.
 */
export function ownsItem(state: ScopeState, item: ScopeItem | null | undefined): boolean {
  return !!item && !!state.taskId && item.task_id === state.taskId;
}

/**
 * The panel's current item among the items it owns.
 *
 * Unlike a plain `find(...) || items[0]`, this never falls back to an item of
 * another task: with two panels open that fallback is exactly the cross-write
 * path this module exists to close.
 */
export function pickCurrent<T extends ScopeItem>(state: { taskId: string | null; items: T[]; currentId: string | null }): T | null {
  if (!state.taskId) return null;
  const own = state.items.filter((it) => it.task_id === state.taskId);
  if (!own.length) return null;
  return own.find((it) => it.item_id === state.currentId) || own[0];
}

/** Per-panel client message id: two panels must not collide in the idem table. */
export function clientMsgId(scope: string, kind: string, now: number, nonce: string): string {
  return `cm_${scope}_${kind}_${now}_${nonce}`;
}
