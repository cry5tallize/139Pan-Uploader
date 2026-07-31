/**
 * SSE：连接 /api/v1/events，监听 transfers 事件。
 *
 * - EventSource 自动重连，无需手动重试；
 * - 断线后由调用方在 onRecover 里 GET /transfers 主动恢复快照；
 * - 提供 close() 在组件卸载或后端未初始化时清理。
 */

import { ref, onScopeDispose } from 'vue';
import type { TransfersEventPayload, UploadTask } from '@/types';

export interface UseSseOptions {
  /** 收到 transfers 事件时回调。 */
  onTransfers?: (items: UploadTask[]) => void;
  /** 出错时回调（EventSource 会自动重连，无需在此重试）。 */
  onError?: () => void;
  /** 打开连接。 */
  onOpen?: () => void;
}

export function useTransfersSse(options: UseSseOptions = {}) {
  const connected = ref(false);
  let source: EventSource | null = null;

  const start = () => {
    if (source) return;
    // SSE 不携带自定义 header，依赖 cookie/Origin。后端允许 localhost:3000。
    source = new EventSource('/api/v1/events');

    source.onopen = () => {
      connected.value = true;
      options.onOpen?.();
    };
    source.onerror = () => {
      connected.value = false;
      options.onError?.();
      // EventSource 会自动重连，不需要手动 source.close()
    };
    source.addEventListener('transfers', (ev) => {
      try {
        const payload = JSON.parse(
          (ev as MessageEvent).data,
        ) as TransfersEventPayload;
        options.onTransfers?.(payload.items ?? []);
      } catch {
        /* 忽略解析失败 */
      }
    });
  };

  const stop = () => {
    if (source) {
      source.close();
      source = null;
      connected.value = false;
    }
  };

  // 组件作用域内自动清理
  onScopeDispose(() => stop());

  return { connected, start, stop };
}
