/**
 * 设置与初始化相关类型，对应 BACKEND_API.md 的 Settings / Bootstrap 章节。
 */

/** 本地根目录权限模式。 */
export type RootMode = 'read-only' | 'read-write';

/** 本地根目录写入请求体中的对象。 */
export interface LocalRootInput {
  name: string;
  path: string;
  mode: RootMode;
}

/** SettingsView 中返回的本地根目录对象。 */
export interface LocalRoot {
  id: string;
  name: string;
  path: string;
  mode: RootMode;
  available: boolean;
}

/** 上传设置。 */
export interface UploadSettings {
  maxConcurrentFiles: number;
}

/** 139 凭据视图（脱敏）。 */
export interface Yun139SettingsView {
  account: string;
  configured: boolean;
  authorizationConfigured: boolean;
  passwordLoginConfigured: boolean;
  connected: boolean;
}

/** 完整 SettingsView，GET /settings 返回。 */
export interface SettingsView {
  version: number;
  revision: number;
  localRoots: LocalRoot[];
  upload: UploadSettings;
  yun139: Yun139SettingsView;
}

/** 139 凭据提交体（敏感字段，可只填部分）。 */
export interface Yun139CredentialsInput {
  authorization: string;
  account: string;
  username: string;
  password: string;
  mailCookies: string;
  userDomainId: string;
}

/** bootstrap 状态响应：GET /bootstrap/status。 */
export interface BootstrapStatus {
  initialized: boolean;
  configPath: string;
}

/** bootstrap 请求体：POST /bootstrap。 */
export interface BootstrapRequest {
  localRoots: LocalRootInput[];
  upload: UploadSettings;
  yun139?: Yun139CredentialsInput;
}

/** PATCH /settings/upload 请求体。 */
export interface UpdateUploadRequest {
  revision: number;
  maxConcurrentFiles: number;
}

/** PATCH /settings/yun139 请求体。 */
export interface UpdateYun139Request {
  revision: number;
  yun139: Yun139CredentialsInput;
}

/** POST/PATCH /settings/local-roots 请求体。 */
export interface MutateLocalRootRequest {
  revision: number;
  root: LocalRootInput;
}

/** DELETE /settings/local-roots/{id} 的 revision 通过 query 传递。 */
