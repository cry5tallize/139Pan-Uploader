/**
 * 上传任务 API，对应 BACKEND_API.md "上传任务"章节。
 */

import { del, get, post } from './client';
import type {
  CreateUploadRequest,
  UploadTask,
  TransferListResponse,
  DeleteTransferResult,
  ClearTransfersResult,
  TransferPriorityRequest,
  TransferSnapshot,
} from '@/types';

/** POST /transfers/uploads —— 成功返回 202 + UploadTask。 */
export const createUpload = (body: CreateUploadRequest) =>
  post<UploadTask>('/transfers/uploads', body);

/** GET /transfers */
export const listTransfers = () => get<TransferListResponse>('/transfers');

/** GET /transfers/{id} */
export const fetchTransfer = (id: string) =>
  get<UploadTask>(`/transfers/${encodeURIComponent(id)}`);

/** POST /transfers/{id}/cancel */
export const cancelTransfer = (id: string) =>
  post<void>(`/transfers/${encodeURIComponent(id)}/cancel`);

export const pauseTransfer = (id: string) =>
  post<UploadTask>(`/transfers/${encodeURIComponent(id)}/pause`);

export const resumeTransfer = (id: string) =>
  post<UploadTask>(`/transfers/${encodeURIComponent(id)}/resume`);

export const moveTransfer = (id: string, body: TransferPriorityRequest) =>
  post<UploadTask>(`/transfers/${encodeURIComponent(id)}/priority`, body);

export const retryTransfer = (id: string) =>
  post<UploadTask>(`/transfers/${encodeURIComponent(id)}/retry`);

export const pauseAllTransfers = () =>
  post<TransferSnapshot>('/transfers/pause-all');

export const resumeAllTransfers = () =>
  post<TransferSnapshot>('/transfers/resume-all');

export const cancelAllTransfers = () =>
  post<TransferSnapshot>('/transfers/cancel-all');

/** DELETE /transfers/{id} */
export const deleteTransfer = (id: string) =>
  del<DeleteTransferResult>(`/transfers/${encodeURIComponent(id)}`);

/** DELETE /transfers */
export const clearTerminalTransfers = () =>
  del<ClearTransfersResult>('/transfers');
