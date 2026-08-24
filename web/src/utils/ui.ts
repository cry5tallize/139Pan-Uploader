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

/**
 * 兼容 HTTP 局域网访问的文本复制。
 * Clipboard API 只在安全上下文可用，普通 HTTP 地址回退到 textarea 复制。
 */
export async function copyText(value: string): Promise<boolean> {
  if (navigator.clipboard?.writeText) {
    try {
      await navigator.clipboard.writeText(value);
      return true;
    } catch {
      // 浏览器可能存在 API 但拒绝当前页面权限，继续使用兼容方案。
    }
  }

  const textarea = document.createElement('textarea');
  textarea.value = value;
  textarea.readOnly = true;
  textarea.setAttribute('aria-hidden', 'true');
  textarea.style.position = 'fixed';
  textarea.style.left = '-9999px';
  textarea.style.opacity = '0';
  document.body.appendChild(textarea);
  textarea.select();
  textarea.setSelectionRange(0, value.length);
  let copied = false;
  try {
    copied = document.execCommand('copy');
  } catch {
    copied = false;
  } finally {
    textarea.remove();
  }
  return copied;
}

/** 复制失败时展示完整文本，避免成功操作被误报为失败。 */
export async function copyOrShow(value: string, title = '分享链接'): Promise<void> {
  if (await copyText(value)) {
    toastSuccess('分享链接已复制');
    return;
  }
  await ElMessageBox.alert(value, title, {
    confirmButtonText: '关闭',
    showClose: true,
  });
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
