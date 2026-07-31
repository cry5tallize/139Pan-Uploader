/**
 * 139 个人网盘 API，对应 BACKEND_API.md "139 个人网盘"章节。
 */

import { get, post, del } from './client';
import type {
  CloudStatus,
  CloudQuota,
  CloudEntryListResponse,
  CloudRef,
  CreateCloudFolderRequest,
  RenameCloudRequest,
  CopyMoveCloudRequest,
  DeleteCloudRequest,
  CloudDownloadResponse,
} from '@/types';

/** GET /cloud/status */
export const fetchCloudStatus = () => get<CloudStatus>('/cloud/status');

/** POST /cloud/refresh —— 手动刷新凭据。 */
export const refreshCloud = () => post<CloudStatus>('/cloud/refresh');

/** GET /cloud/quota */
export const fetchCloudQuota = () => get<CloudQuota>('/cloud/quota');

/** GET /cloud/entries?parentId=&cursor=&pageSize= */
export const listCloudEntries = (params: {
  parentId: string;
  cursor?: string;
  pageSize?: number;
}) =>
  get<CloudEntryListResponse>('/cloud/entries', {
    params: {
      parentId: params.parentId,
      cursor: params.cursor ?? '',
      pageSize: params.pageSize ?? 100,
    },
  });

/** POST /cloud/folders */
export const createCloudFolder = (body: CreateCloudFolderRequest) =>
  post<void>('/cloud/folders', body);

/** POST /cloud/rename */
export const renameCloudEntry = (body: RenameCloudRequest) =>
  post<void>('/cloud/rename', body);

/** POST /cloud/copy */
export const copyCloudEntry = (body: CopyMoveCloudRequest) =>
  post<void>('/cloud/copy', body);

/** POST /cloud/move */
export const moveCloudEntry = (body: CopyMoveCloudRequest) =>
  post<void>('/cloud/move', body);

/** DELETE /cloud/entries */
export const deleteCloudEntries = (body: DeleteCloudRequest) =>
  del<void>('/cloud/entries', body);

/** GET /cloud/download?id= */
export const fetchCloudDownloadUrl = (id: string) =>
  get<CloudDownloadResponse>('/cloud/download', { params: { id } });

/** 根目录 ID 固定为 '/'（PersonalNew 空间）。 */
export const CLOUD_ROOT_ID = '/';

/** 构造云端引用。 */
export const cloudRef = (id: string, isDir: boolean): CloudRef => ({
  id,
  isDir,
});
