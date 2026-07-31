/**
 * 文件浏览器统一行类型：本地与云端条目都归一化为 FileRow，
 * 由父组件在加载时转换。原始终端对象保留在 raw 字段以便回传 API。
 */

import type { LocalEntry, CloudEntry } from '@/types';

export interface FileRow {
  /** 行唯一 key。本地用 `rootId|path`，云端用 cloud id。 */
  key: string;
  name: string;
  isDir: boolean;
  size: number;
  modifiedAt: string;
  /** 是否可写（本地由后端返回；云端默认 true）。 */
  writable: boolean;
  /** 原始终端对象，回传 API 时使用。 */
  raw: LocalEntry | CloudEntry;
}

export interface FileBreadcrumbItem {
  name: string;
  /** 点击跳转的标识。本地为 path 段累积，云端为目录 id。 */
  key: string;
}
