/**
 * 上传任务相关类型，对应 BACKEND_API.md 的"上传任务"章节。
 */

import type { LocalPathRef } from './file';
import type { CloudRef } from './cloud';

/** 任务状态枚举。 */
export type TaskStatus =
  | 'queued'
  | 'scanning'
  | 'hashing'
  | 'uploading'
  | 'pausing'
  | 'paused'
  | 'completed'
  | 'partially_failed'
  | 'failed'
  | 'cancelled';

/** 任务文件清单中的一项（含排队/活跃/终态文件）。 */
export interface CurrentFile {
  name: string;
  size: number;
  completed: number;
  confirmed: number;
  speed: number;
  phase: string;
  hashed: number;
  hashSpeed: number;
  /**
   * 文件级状态：queued / hashing / uploading / completed / failed / cancelled。
   * 旧持久化数据可能缺失，使用时需兜底。
   */
  status?: string;
}

/** 单文件失败信息。 */
export interface TaskError {
  path: string;
  message: string;
}

/** 上传任务完整对象。 */
export interface UploadTask {
  id: string;
  status: TaskStatus;
  createdAt: string;
  updatedAt: string;
  totalFiles: number;
  completedFiles: number;
  failedFiles: number;
  totalBytes: number;
  uploadedBytes: number;
  confirmedBytes: number;
  speed: number;
  hashSpeed: number;
  queuedFiles: number;
  activeFiles: number;
  queuePosition: number;
  etaSeconds: number | null;
  queueOrder: number;
  sources: LocalPathRef[];
  target: CloudRef;
  retryOf?: string;
  retryable: boolean;
  currentFiles: CurrentFile[];
  errors: TaskError[];
}

/** 任务列表响应：GET /transfers。 */
export interface TransferListResponse {
  items: UploadTask[];
  summary: TransferSummary;
}

/** SSE transfers 事件载荷。 */
export interface TransfersEventPayload {
  items: UploadTask[];
  summary: TransferSummary;
}

export interface TransferSummary {
  activeTasks: number;
  queuedTasks: number;
  pausedTasks: number;
  failedTasks: number;
  activeFiles: number;
  queuedFiles: number;
  speed: number;
  hashSpeed: number;
  confirmedBytes: number;
  totalBytes: number;
  etaSeconds: number | null;
}

export interface TransferSnapshot {
  items: UploadTask[];
  summary: TransferSummary;
}

export interface TransferPriorityRequest {
  direction: 'up' | 'down' | 'top';
}

export interface DeleteTransferResult {
  pending: boolean;
}

export interface ClearTransfersResult {
  deleted: number;
}

/** 创建上传任务请求：POST /transfers/uploads。 */
export interface CreateUploadRequest {
  sources: LocalPathRef[];
  target: CloudRef;
}
