/**
 * 初始化与设置 API，对应 BACKEND_API.md "初始化"与"设置"章节。
 */

import { get, post, patch, del } from './client';
import type {
  BootstrapStatus,
  BootstrapRequest,
  SettingsView,
  UpdateUploadRequest,
  UpdateYun139Request,
  MutateLocalRootRequest,
} from '@/types';

/** GET /bootstrap/status */
export const fetchBootstrapStatus = () =>
  get<BootstrapStatus>('/bootstrap/status');

/** POST /bootstrap —— 成功返回 201 + SettingsView。 */
export const submitBootstrap = (body: BootstrapRequest) =>
  post<SettingsView>('/bootstrap', body);

/** GET /settings */
export const fetchSettings = () => get<SettingsView>('/settings');

/** PATCH /settings/upload */
export const updateUploadSettings = (body: UpdateUploadRequest) =>
  patch<SettingsView>('/settings/upload', body);

/** PATCH /settings/yun139 */
export const updateYun139Credentials = (body: UpdateYun139Request) =>
  patch<SettingsView>('/settings/yun139', body);

/** GET /settings/local-roots */
export const fetchLocalRoots = () => get<SettingsView>('/settings/local-roots');

/** POST /settings/local-roots —— 成功返回 201 + SettingsView。 */
export const addLocalRoot = (body: MutateLocalRootRequest) =>
  post<SettingsView>('/settings/local-roots', body);

/** PATCH /settings/local-roots/{id} */
export const updateLocalRoot = (id: string, body: MutateLocalRootRequest) =>
  patch<SettingsView>(`/settings/local-roots/${encodeURIComponent(id)}`, body);

/** DELETE /settings/local-roots/{id}?revision= */
export const removeLocalRoot = (id: string, revision: number) =>
  del<SettingsView>(
    `/settings/local-roots/${encodeURIComponent(id)}?revision=${revision}`,
  );
