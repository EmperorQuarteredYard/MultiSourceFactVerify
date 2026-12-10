// 错误模型：只保留服务端下发的 code / message；前端不硬编码业务文案。
export interface ApiErrorInit {
  code: string;
  message: string;
  status: number;
  data?: unknown;
  traceId?: string;
  detail?: string;
}

export class ApiError extends Error {
  readonly code: string;
  readonly status: number;
  readonly data: unknown;
  readonly traceId?: string;
  readonly detail?: string;

  constructor(init: ApiErrorInit) {
    super(init.message);
    this.name = 'ApiError';
    this.code = init.code;
    this.status = init.status;
    this.data = init.data;
    this.traceId = init.traceId;
    this.detail = init.detail;
  }

  /** E_VALIDATION 的 data.fields：字段 → 原因。 */
  get fields(): Record<string, string> {
    const data = this.data as { fields?: Record<string, string> } | null;
    return data?.fields ?? {};
  }

  /** E_RETRY_LIMIT 的 data.scope：task / user，文案要区分是哪一层。 */
  get retryScope(): 'task' | 'user' | undefined {
    const data = this.data as { scope?: 'task' | 'user' } | null;
    return data?.scope;
  }
}

/** 仅传输层失败使用本地文案；业务错误一律用服务端 message。 */
export const LOCAL_MESSAGES = {
  E_NETWORK: '网络异常，请检查连接后重试',
  E_TIMEOUT: '请求超时，请稍后重试',
  E_UNKNOWN: '客户端异常，请刷新页面重试',
} as const;

export function isApiError(err: unknown): err is ApiError {
  return err instanceof ApiError;
}

export function errorMessage(err: unknown): string {
  if (err instanceof ApiError) return err.message;
  if (err instanceof Error && err.message) return err.message;
  return LOCAL_MESSAGES.E_UNKNOWN;
}
