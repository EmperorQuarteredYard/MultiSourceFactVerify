// 契约化的接口清单：页面只从这里取接口，不自拼路径（04 §9）。
import type { ApiBody, ApiData } from '../types/contracts';
import type { Client, QueryValue } from './client';
import type { SessionStore } from './session';

export type Rigor = 'full' | 'norm' | 'lite';
export type UserState = 'processing' | 'pending' | 'done' | 'archived';

export interface Paging {
  cursor?: string | number;
  limit?: number;
}

export function createApi(client: Client) {
  const call = client.call.bind(client) as Client['call'];

  return {
    client,
    auth: {
      signupPolicy: () => call('GET /api/v1/auth/signup-policy', { auth: 'none' }),
      register: (body: ApiBody['POST /api/v1/auth/register']) =>
        call('POST /api/v1/auth/register', { body, auth: 'none' }),
      login: (body: ApiBody['POST /api/v1/auth/login']) => call('POST /api/v1/auth/login', { body, auth: 'none' }),
      logout: () => call('POST /api/v1/auth/logout'),
      forgotPassword: (email: string) =>
        client.raw<null>('POST', '/api/v1/auth/password/forgot', { body: { email }, auth: 'none' }),
      resetPassword: (token: string, new_password: string) =>
        client.raw<null>('POST', '/api/v1/auth/password/reset', { body: { token, new_password }, auth: 'none' }),
      changePassword: (old_password: string, new_password: string) =>
        client.raw<null>('POST', '/api/v1/auth/password/change', { body: { old_password, new_password } }),
    },
    me: {
      get: () => call('GET /api/v1/me'),
      preferences: (body: ApiBody['PATCH /api/v1/me/preferences']) =>
        call('PATCH /api/v1/me/preferences', { body }),
      inviteUpgrade: (invite_code: string) =>
        call('POST /api/v1/me/invite-upgrade', { body: { invite_code } }),
    },
    keys: {
      list: (paging: Paging = {}) => call('GET /api/v1/keys', { query: pagingQuery(paging) }),
      create: (note: string) => call('POST /api/v1/keys', { body: { note } }),
      disable: (key_id: string) =>
        call('PATCH /api/v1/keys/:key_id', { params: { key_id }, body: { status: 'disabled' } }),
      remove: (key_id: string) => call('DELETE /api/v1/keys/:key_id', { params: { key_id } }),
    },
    credits: {
      balance: () => call('GET /api/v1/credits/balance'),
      ledger: (paging: Paging & { type?: string; from?: string; to?: string } = {}) =>
        call('GET /api/v1/credits/ledger', {
          query: { ...pagingQuery(paging), type: paging.type, from: paging.from, to: paging.to },
        }),
      consume: (paging: Paging & { key_id?: string; batch_id?: string; from?: string; to?: string } = {}) =>
        call('GET /api/v1/credits/consume', {
          query: {
            ...pagingQuery(paging),
            key_id: paging.key_id,
            batch_id: paging.batch_id,
            from: paging.from,
            to: paging.to,
          },
        }),
      // 暂无成功契约样本：充值通道未接入，订单查询只会 404（类型手写，补齐契约后替换）。
      recharge: (amount_yuan: number) =>
        client.raw<null>('POST', '/api/v1/credits/recharge', { body: { amount_yuan }, idempotent: true }),
      order: (order_id: string) =>
        client.raw<OrderView>('GET', '/api/v1/orders/:order_id', { params: { order_id } }),
    },
    batches: {
      list: (paging: Paging & { stage?: string; from?: string; to?: string } = {}) =>
        call('GET /api/v1/batches', {
          query: { ...pagingQuery(paging), stage: paging.stage, from: paging.from, to: paging.to },
        }),
      create: (body: ApiBody['POST /api/v1/batches']) =>
        call('POST /api/v1/batches', { body, idempotent: true }),
      detail: (ref: string) => call('GET /api/v1/batches/:batch', { params: { batch: ref } }),
      patch: (ref: string, body: ApiBody['PATCH /api/v1/batches/:batch']) =>
        call('PATCH /api/v1/batches/:batch', { params: { batch: ref }, body }),
      pause: (ref: string) => call('POST /api/v1/batches/:batch/pause', { params: { batch: ref } }),
      resume: (ref: string) => call('POST /api/v1/batches/:batch/resume', { params: { batch: ref } }),
      stop: (ref: string) => call('POST /api/v1/batches/:batch/stop', { params: { batch: ref } }),
      intake: (ref: string, tasks: NonNullable<ApiBody['POST /api/v1/batches/:batch/tasks']>['tasks']) =>
        call('POST /api/v1/batches/:batch/tasks', {
          params: { batch: ref },
          body: { tasks },
          idempotent: true,
        }),
      tasks: (ref: string, paging: Paging & { state?: UserState; status?: string; row_seq?: number; updated_since?: string } = {}) =>
        call('GET /api/v1/batches/:batch/tasks', {
          params: { batch: ref },
          query: {
            ...pagingQuery(paging),
            state: paging.state,
            status: paging.status,
            row_seq: paging.row_seq,
            updated_since: paging.updated_since,
          },
        }),
      stats: (ref: string, date?: string) =>
        call('GET /api/v1/batches/:batch/stats', { params: { batch: ref }, query: { date } }),
      exportData: (ref: string, cursor = 0, limit = 2000) =>
        call('GET /api/v1/batches/:batch/export-data', {
          params: { batch: ref },
          query: { cursor, limit },
        }),
    },
    tasks: {
      get: (task_id: string) => call('GET /api/v1/tasks/:task', { params: { task: task_id } }),
      byFact: (batch_id: string, fact_id: string) =>
        call('GET /api/v1/tasks', { query: { batch_id, fact_id } }),
      patch: (task_id: string, body: ApiBody['PATCH /api/v1/tasks/:task']) =>
        call('PATCH /api/v1/tasks/:task', { params: { task: task_id }, body }),
      remove: (task_id: string) => call('DELETE /api/v1/tasks/:task', { params: { task: task_id } }),
      versions: (task_id: string, limit = 20) =>
        call('GET /api/v1/tasks/:task/versions', { params: { task: task_id }, query: { limit } }),
      retry: (task_id: string, reason?: string) =>
        call('POST /api/v1/tasks/:task/retry', {
          params: { task: task_id },
          body: { reason },
          idempotent: true,
        }),
      recheck: (task_id: string, rigor?: Rigor) =>
        call('POST /api/v1/tasks/:task/recheck', {
          params: { task: task_id },
          body: { rigor },
          idempotent: true,
        }),
    },
    feedback: {
      submit: (items: NonNullable<ApiBody['POST /api/v1/feedback']>['items']) =>
        call('POST /api/v1/feedback', { body: { items }, idempotent: true }),
    },
  };
}

export type Api = ReturnType<typeof createApi>;

function pagingQuery(paging: Paging): Record<string, QueryValue> {
  return { cursor: paging.cursor, limit: paging.limit };
}

/** 暂无契约样本的订单视图（Payment 通道接入后再补契约）。 */
export interface OrderView {
  order_id: string;
  status: string;
  amount_yuan: number;
  credits: number;
  paid_at: string | null;
}

export type ApiDataOf<K extends keyof ApiData> = ApiData[K];
export type SessionOf = SessionStore;
