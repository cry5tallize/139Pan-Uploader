/**
 * axios 实例与统一错误处理。
 *
 * - baseURL 不设，使用相对路径 `/api/v1/...`，dev 由 rsbuild 代理转发，生产由静态/统一服务处理；
 * - 请求拦截：JSON 请求自动设置 Content-Type；
 * - 响应拦截：把后端 ApiErrorBody 转成 ApiError 异常，并适配 204 / 空体；
 * - 503 NOT_INITIALIZED 在路由守卫统一处理，这里仅抛出。
 */

import axios, {
  type AxiosInstance,
  type AxiosRequestConfig,
  type InternalAxiosRequestConfig,
} from 'axios';
import { ApiError, type ApiErrorBody } from '@/types';

const instance: AxiosInstance = axios.create({
  baseURL: '/api/v1',
  timeout: 30000,
  headers: { Accept: 'application/json' },
});

instance.interceptors.request.use((config: InternalAxiosRequestConfig) => {
  if (config.data !== undefined && config.headers) {
    // 有请求体但未显式设置 Content-Type 时默认 JSON
    if (!config.headers['Content-Type']) {
      config.headers['Content-Type'] = 'application/json';
    }
  }
  return config;
});

instance.interceptors.response.use(
  (response) => {
    // 204 No Content 或空响应体
    if (
      response.status === 204 ||
      response.data === null ||
      response.data === ''
    ) {
      return { ...response, data: undefined as unknown };
    }
    return response;
  },
  (error) => {
    if (axios.isCancel(error)) {
      return Promise.reject(error);
    }
    // 网络错误 / 超时
    if (!error.response) {
      return Promise.reject(
        new ApiError('NETWORK_ERROR', error.message || '无法连接到后端服务', 0),
      );
    }
    const { status, data } = error.response;
    const body = data as Partial<ApiErrorBody> | undefined;
    const err = body?.error;
    return Promise.reject(
      new ApiError(
        err?.code ?? 'UNKNOWN_ERROR',
        err?.message ?? `请求失败（HTTP ${status}）`,
        status,
        err?.details ?? null,
      ),
    );
  },
);

/** 类型化 GET。 */
export async function get<T>(
  url: string,
  config?: AxiosRequestConfig,
): Promise<T> {
  const res = await instance.get<T>(url, config);
  return res.data as T;
}

/** 类型化 POST。 */
export async function post<T>(
  url: string,
  data?: unknown,
  config?: AxiosRequestConfig,
): Promise<T> {
  const res = await instance.post<T>(url, data, config);
  return res.data as T;
}

/** 类型化 PATCH。 */
export async function patch<T>(
  url: string,
  data?: unknown,
  config?: AxiosRequestConfig,
): Promise<T> {
  const res = await instance.patch<T>(url, data, config);
  return res.data as T;
}

/** 类型化 DELETE（带 body）。 */
export async function del<T>(
  url: string,
  data?: unknown,
  config?: AxiosRequestConfig,
): Promise<T> {
  const res = await instance.delete<T>(url, { ...config, data });
  return res.data as T;
}

export { instance as http };
