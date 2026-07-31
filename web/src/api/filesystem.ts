/**
 * 后端目录浏览器 API：GET /filesystem/volumes, /filesystem/directories。
 */

import { get } from './client';
import type { Volume, DirectoryEntry } from '@/types';

interface ItemListResponse<T> {
  items: T[];
}

export const fetchVolumes = async () => {
  const response = await get<ItemListResponse<Volume>>('/filesystem/volumes');
  return response.items;
};

export const fetchDirectories = async (path: string) => {
  const response = await get<ItemListResponse<DirectoryEntry>>(
    '/filesystem/directories',
    { params: { path } },
  );
  return response.items;
};
