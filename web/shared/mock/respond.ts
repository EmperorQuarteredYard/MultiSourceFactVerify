// 演示模式的应答与分页助手：world 与 admin 共用。
import type { DemoResponse } from '../api/client';

export function ok(data: unknown, status = 200, message = '成功'): DemoResponse {
  return { status, body: { code: 'OK', message, data } };
}

export function fail(status: number, code: string, message: string, data: unknown = null): DemoResponse {
  return {
    status,
    body: { code, message, data, trace_id: `tr_demo_${Math.random().toString(36).slice(2, 8)}` },
  };
}

export function validation(fields: Record<string, string>): DemoResponse {
  return fail(400, 'E_VALIDATION', '参数错误', { fields });
}

export function paginate<T>(rows: T[], query: Record<string, string>, defaultLimit = 50, maxLimit = 200) {
  const limit = Math.min(Math.max(Number(query.limit) || defaultLimit, 1), maxLimit);
  const offset = Math.max(Number(query.cursor) || 0, 0);
  const slice = rows.slice(offset, offset + limit);
  const next = offset + limit < rows.length ? String(offset + limit) : null;
  return { items: slice, next_cursor: next, total: null };
}

/** 管理端用内部 id 游标（与 06/06 一致）。 */
export function paginateById<T extends { id: number }>(rows: T[], query: Record<string, string>, defaultLimit = 50) {
  const limit = Math.min(Math.max(Number(query.limit) || defaultLimit, 1), 200);
  const cursor = Number(query.cursor) || 0;
  const sorted = rows.slice().sort((a, b) => b.id - a.id);
  const rest = cursor > 0 ? sorted.filter((r) => r.id < cursor) : sorted;
  const slice = rest.slice(0, limit);
  const next = rest.length > limit ? slice[slice.length - 1].id : null;
  return { items: slice, next_cursor: next, total: null };
}

export function iso(ms: number): string {
  return new Date(ms).toISOString();
}
