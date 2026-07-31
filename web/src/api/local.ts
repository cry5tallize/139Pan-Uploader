/**
 * 本地文件 API，对应 BACKEND_API.md "本地文件"章节。
 */

import { get, post, del } from './client';
import type {
  LocalEntryListResponse,
  LocalSortField,
  SortDirection,
  LocalPathRef,
  CreateLocalFolderRequest,
  RenameLocalRequest,
  CopyMoveLocalRequest,
  DeleteLocalRequest,
} from '@/types';

export interface ListLocalEntriesParams {
  rootId: string;
  path: string;
  offset?: number;
  limit?: number;
  sort?: LocalSortField;
  direction?: SortDirection;
}

/** GET /local/entries */
export const listLocalEntries = (params: ListLocalEntriesParams) =>
  get<LocalEntryListResponse>('/local/entries', {
    params: {
      rootId: params.rootId,
      path: params.path,
      offset: params.offset ?? 0,
      limit: params.limit ?? 100,
      sort: params.sort ?? 'name',
      direction: params.direction ?? 'asc',
    },
  });

/** POST /local/folders */
export const createLocalFolder = (body: CreateLocalFolderRequest) =>
  post<void>('/local/folders', body);

/** POST /local/rename */
export const renameLocalEntry = (body: RenameLocalRequest) =>
  post<void>('/local/rename', body);

/** POST /local/copy */
export const copyLocalEntry = (body: CopyMoveLocalRequest) =>
  post<void>('/local/copy', body);

/** POST /local/move */
export const moveLocalEntry = (body: CopyMoveLocalRequest) =>
  post<void>('/local/move', body);

/** DELETE /local/entries */
export const deleteLocalEntries = (body: DeleteLocalRequest) =>
  del<void>('/local/entries', body);

/** 构造由浏览器直接读取、支持 HTTP Range 的本地文件 URL。 */
export const localContentUrl = (reference: LocalPathRef): string => {
  const params = new URLSearchParams({
    rootId: reference.rootId,
    path: reference.path,
  });
  return `/api/v1/local/content?${params.toString()}`;
};

/** 把 LocalPathRef 序列化为可读面包屑段。 */
export const describeLocalPath = (ref: LocalPathRef): string => {
  if (!ref.path) return ref.rootId;
  return `${ref.rootId}/${ref.path}`;
};
