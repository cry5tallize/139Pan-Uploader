/**
 * 文件系统相关类型：后端目录浏览器 + 本地文件浏览/操作。
 */

/** Windows 盘符 / 卷信息：GET /filesystem/volumes。 */
export interface Volume {
  name: string;
  path: string;
  readable: boolean;
  writable: boolean;
}

/** 目录条目：GET /filesystem/directories。 */
export interface DirectoryEntry {
  name: string;
  path: string;
  readable: boolean;
  writable: boolean;
}

/** 本地排序字段。 */
export type LocalSortField = 'name' | 'size' | 'modifiedAt';

/** 本地文件条目：GET /local/entries 返回的 items 元素。 */
export interface LocalEntry {
  name: string;
  path: string;
  isDir: boolean;
  size: number;
  modifiedAt: string;
  writable: boolean;
}

/** 本地条目列表响应。 */
export interface LocalEntryListResponse {
  items: LocalEntry[];
  total: number;
  nextOffset?: number;
}

/** 本地路径引用：rootId + 相对 path（'/' 分隔，根目录为空字符串）。 */
export interface LocalPathRef {
  rootId: string;
  path: string;
}

/** 创建目录请求：POST /local/folders。 */
export interface CreateLocalFolderRequest {
  parent: LocalPathRef;
  name: string;
}

/** 重命名请求：POST /local/rename。 */
export interface RenameLocalRequest {
  source: LocalPathRef;
  name: string;
}

/** 复制/移动请求：POST /local/copy, /local/move。 */
export interface CopyMoveLocalRequest {
  source: LocalPathRef;
  target: LocalPathRef;
}

/** 批量删除请求：DELETE /local/entries。 */
export interface DeleteLocalRequest {
  items: LocalPathRef[];
}
