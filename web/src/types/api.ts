/**
 * API 通用类型：错误响应、分页、排序方向等。
 */

/** 后端统一错误响应体。 */
export interface ApiErrorBody {
  error: {
    code: string;
    message: string;
    details: unknown;
  };
}

/** 业务错误异常：由 axios 拦截器抛出，携带 code 与 HTTP 状态。 */
export class ApiError extends Error {
  public readonly code: string;
  public readonly status: number;
  public readonly details: unknown;

  constructor(
    code: string,
    message: string,
    status: number,
    details: unknown = null,
  ) {
    super(message);
    this.name = 'ApiError';
    this.code = code;
    this.status = status;
    this.details = details;
  }
}

/** 排序方向。 */
export type SortDirection = 'asc' | 'desc';
