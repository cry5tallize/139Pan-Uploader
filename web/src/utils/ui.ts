/**
 * 统一 UI 反馈：封装 ElMessage / ElMessageBox。
 *
 * - 后端 ApiError 自动提取 code + message；
 * - 危险操作（如本地永久删除）强制二次确认；
 * - 错误时不清空用户输入，仅提示。
 */

import { type MessageParams } from 'element-plus';
import { ApiError } from '@/types';

/** 友好的错误提示。 */
export function toastError(err: unknown, fallback = '操作失败'): void {
  if (err instanceof ApiError) {
    ElMessage({
      type: 'error',
      message: err.message || `${err.code}（${err.status}）`,
      duration: 4000,
      showClose: true,
    } as MessageParams);
    return;
  }
  if (err instanceof Error && err.message) {
    ElMessage({
      type: 'error',
      message: err.message,
      duration: 4000,
      showClose: true,
    } as MessageParams);
    return;
  }
  ElMessage({
    type: 'error',
    message: fallback,
    duration: 4000,
    showClose: true,
  } as MessageParams);
}

export function toastSuccess(message: string): void {
  ElMessage({ type: 'success', message, duration: 2200 } as MessageParams);
}

export function toastInfo(message: string): void {
  ElMessage({ type: 'info', message, duration: 2200 } as MessageParams);
}

export function toastWarning(message: string): void {
  ElMessage({ type: 'warning', message, duration: 3200 } as MessageParams);
}

/** 危险操作二次确认（如永久删除）。返回 true 表示用户确认。 */
export async function confirmDangerous(
  message: string,
  title = '危险操作',
  opts: { confirmText?: string; cancelText?: string } = {},
): Promise<boolean> {
  try {
    await ElMessageBox.confirm(message, title, {
      type: 'error',
      confirmButtonText: opts.confirmText ?? '确认删除',
      cancelButtonText: opts.cancelText ?? '取消',
      confirmButtonClass: 'el-button--danger',
      draggable: false,
    });
    return true;
  } catch {
    return false;
  }
}

/** 普通确认。 */
export async function confirmAction(
  message: string,
  title = '请确认',
  opts: { confirmText?: string; cancelText?: string } = {},
): Promise<boolean> {
  try {
    await ElMessageBox.confirm(message, title, {
      type: 'warning',
      confirmButtonText: opts.confirmText ?? '确认',
      cancelButtonText: opts.cancelText ?? '取消',
      draggable: false,
    });
    return true;
  } catch {
    return false;
  }
}

/** 输入对话框（用于重命名/新建目录）。返回字符串或 null。 */
export async function promptText(
  title: string,
  opts: {
    defaultValue?: string;
    placeholder?: string;
    confirmText?: string;
    cancelText?: string;
    validator?: (v: string) => string | true;
    inputType?: 'text' | 'textarea';
  } = {},
): Promise<string | null> {
  try {
    const res = await ElMessageBox.prompt(opts.placeholder ?? '请输入', title, {
      confirmButtonText: opts.confirmText ?? '确认',
      cancelButtonText: opts.cancelText ?? '取消',
      inputValue: opts.defaultValue ?? '',
      inputType: opts.inputType ?? 'text',
      inputValidator: opts.validator ?? ((v) => !!v?.trim() || '不能为空'),
      draggable: false,
    });
    return (res.value as string) ?? null;
  } catch {
    return null;
  }
}
