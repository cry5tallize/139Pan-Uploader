/**
 * 139 个人网盘相关类型，对应 BACKEND_API.md 的"139 个人网盘"章节。
 * 注意：云端对象 id 必须视为不透明值，前端不得从名称构造。
 */

/** 云端对象引用。 */
export interface CloudRef {
  id: string;
  isDir: boolean;
}

/** 云端文件/目录条目。 */
export interface CloudEntry {
  id: string;
  name: string;
  size: number;
  isDir: boolean;
  createdAt: string;
  updatedAt: string;
}

/** 云端列表响应：GET /cloud/entries。 */
export interface CloudEntryListResponse {
  items: CloudEntry[];
  nextCursor?: string;
  complete: boolean;
}

/** 云端连接状态：GET /cloud/status。 */
export interface CloudStatus {
  connected: boolean;
}

/** 容量信息：GET /cloud/quota。 */
export interface CloudQuota {
  totalBytes: number;
  usedBytes: number;
}

/** 创建云端目录请求：POST /cloud/folders。 */
export interface CreateCloudFolderRequest {
  parent: CloudRef;
  name: string;
}

/** 重命名云端对象请求：POST /cloud/rename。 */
export interface RenameCloudRequest {
  source: CloudRef;
  name: string;
}

/** 复制/移动云端对象请求：POST /cloud/copy, /cloud/move。 */
export interface CopyMoveCloudRequest {
  source: CloudRef;
  target: CloudRef;
}

/** 批量移入回收站请求：DELETE /cloud/entries。 */
export interface DeleteCloudRequest {
  items: CloudRef[];
}

/** 下载链接响应：GET /cloud/download。 */
export interface CloudDownloadResponse {
  url: string;
}
