# 后端 API 与前端联调说明

## 当前完成状态

当前已经完成 Gin 后端接口，包括：

- bootstrap 初始化状态和配置创建。
- 后端目录选择器。
- 本地目录授权、浏览和文件操作。
- 139 `PersonalNew` 个人网盘浏览和文件操作。
- 本地文件及目录上传、动态并发、任务查询、取消和 SSE 进度。
- 139 Token 自动刷新和凭据原子持久化。

当前**没有开发初始化页面或其他正式前端页面**。`web/` 仍是 Vue/Rsbuild 占位项目。后端只提供 JSON API，因此直接访问 `http://127.0.0.1:13005/` 会得到 `404`，不会显示初始化页面。

初始化页面后续应由前端实现，例如使用 `/setup` 路由，并根据 `GET /api/v1/bootstrap/status` 的结果自动跳转。

## 启动

```powershell
go run . --port 13005 --config .\config.json
```

服务监听 `0.0.0.0`，端口通过 `--port` 指定，默认是 `13005`。配置路径通过 `--config` 指定，默认是可执行文件旁的 `config.json`。所有业务接口使用 `/api/v1` 前缀；首次配置完成前，除初始化、目录选择和健康检查外的接口返回 `503`。局域网部署时应通过防火墙限制来源。

建议开发时始终显式指定配置路径，避免 `go run` 的临时可执行文件目录影响默认路径：

```powershell
go run . --port 13005 --config .\config.dev.json
```

开发前端允许的 Origin：

- `http://localhost:3000`
- `http://127.0.0.1:3000`

## 通用约定

- JSON 修改请求必须使用 `Content-Type: application/json`。
- JSON 请求最大 1 MiB，未知字段和尾随 JSON 会被拒绝。
- 本地路径只能使用 `rootId + path`，其中 `path` 是 `/` 分隔的相对路径；根目录使用空字符串。
- 个人网盘空间固定为 yun139 `PersonalNew`，根目录 ID 为 `/`。
- 设置响应不会返回密码、Mail Cookie 或完整 Authorization。

成功响应约定：

- 创建 bootstrap 配置或本地根目录：`201 Created`。
- 创建上传任务：`202 Accepted`。
- 查询或更新设置：`200 OK`。
- 文件变更成功且无响应体：`204 No Content`。
- SSE：`200 OK`，`Content-Type: text/event-stream`。

常见错误状态：

| HTTP | 错误码 | 含义 |
| --- | --- | --- |
| `400` | `INVALID_REQUEST` | JSON、路径、名称、端口或参数无效 |
| `401` | `INVALID_CREDENTIALS` | 139 凭据无效或过期 |
| `403` | `FORBIDDEN` | 本地目录只读、路径越权或 Origin 不允许 |
| `404` | `NOT_FOUND` | 本地、云端对象或任务不存在 |
| `409` | `CONFLICT` | revision 过期、名称冲突或目录正被任务使用 |
| `503` | `NOT_INITIALIZED` | 尚未完成 bootstrap |
| `503` | `CLOUD_UNAVAILABLE` | 配置存在，但 139 client 当前不可用 |
| `502` | `UPSTREAM_ERROR` | 139 或本地底层操作失败 |

错误格式：

```json
{
  "error": {
    "code": "INVALID_REQUEST",
    "message": "请求字段无效",
    "details": null
  }
}
```

## 初始化

### 初始化状态机

后端是否初始化只取决于指定的配置文件是否已经成功加载：

```text
配置文件不存在
  -> backend bootstrap 模式
  -> initialized=false
  -> 只允许 health、bootstrap、filesystem 接口
  -> POST /api/v1/bootstrap 成功
  -> 原子创建 config.json
  -> initialized=true
  -> 开放 settings、local、cloud、transfers 接口
```

需要注意：

- 配置文件不存在时进入 bootstrap 模式，后端仍会正常启动。
- 配置 JSON 损坏、版本错误或结构非法时，后端直接启动失败，不进入初始化页面。
- 配置存在但 139 暂时连接失败时，`initialized` 仍为 `true`；本地接口可用，`cloud/status.connected=false`。
- `POST /bootstrap` 可不提交 `yun139`，此时只初始化本地功能，不创建或启动 yun139 client。
- 提交完整 139 凭据时会真实连接 139 服务完成校验；只填写部分鉴权字段会返回 `400`。
- 初始化至少需要一个存在且可访问的本地目录。

### 前端如何进入初始化页面

前端入口启动后应先执行：

```ts
const response = await fetch('/api/v1/bootstrap/status');
const state = await response.json();

if (!state.initialized) {
  await router.replace('/setup');
} else {
  await router.replace('/');
}
```

前端还需要实现 `/setup` 页面；当前仓库尚未实现该页面。初始化页建议按以下顺序调用：

1. `GET /filesystem/volumes` 获取本机盘符。
2. `GET /filesystem/directories?path=...` 逐级选择目录。
3. 收集目录显示名和 `read-only`/`read-write` 权限。
4. 设置 `maxConcurrentFiles`，范围 `1-8`。
5. 选择暂不配置 139，或者填写 Authorization / 用户名、密码和 Mail Cookie。
6. `POST /bootstrap`。
7. 使用返回的 SettingsView 更新前端状态并跳转 `/`。

### 如何强制测试初始化流程

不要删除真实配置，启动时指定一个不存在的新路径：

```powershell
go run . --port 13005 --config .\config.bootstrap-test.json
```

然后检查：

```powershell
Invoke-RestMethod http://127.0.0.1:13005/api/v1/bootstrap/status
```

预期：

```json
{
  "initialized": false,
  "configPath": "D:\\code\\139Pan-Manager\\config.bootstrap-test.json"
}
```

### `GET /api/v1/bootstrap/status`

```json
{
  "initialized": false,
  "configPath": "D:\\app\\config.json"
}
```

### `POST /api/v1/bootstrap`

```json
{
  "localRoots": [
    {
      "name": "下载目录",
      "path": "D:\\Downloads",
      "mode": "read-write"
    }
  ],
  "upload": {
    "maxConcurrentFiles": 2
  }
}
```

`yun139` 是可选字段。省略时后端校验本地目录后原子创建配置，返回的 `yun139.configured` 和 `connected` 均为 `false`。后续通过 `PATCH /settings/yun139` 提交有效凭据后，后端会创建 yun139 client、连接 139 服务并启动 Token 自动刷新。

如初始化时提交 `yun139`，结构如下：

```json
{
  "yun139": {
    "authorization": "...",
    "account": "",
    "username": "",
    "password": "",
    "mailCookies": "",
    "userDomainId": ""
  }
}
```

成功返回 `201` 和脱敏后的 SettingsView：

```json
{
  "version": 1,
  "revision": 1,
  "localRoots": [
    {
      "id": "generated-root-id",
      "name": "下载目录",
      "path": "D:\\Downloads",
      "mode": "read-write",
      "available": true
    }
  ],
  "upload": {
    "maxConcurrentFiles": 2
  },
  "yun139": {
    "account": "139 account",
    "configured": true,
    "authorizationConfigured": true,
    "passwordLoginConfigured": false,
    "connected": true
  }
}
```

失败时不会创建配置文件，也不会替换当前 cloud client。

## 设置

```text
GET    /api/v1/settings
PATCH  /api/v1/settings/upload
PATCH  /api/v1/settings/yun139
GET    /api/v1/settings/local-roots
POST   /api/v1/settings/local-roots
PATCH  /api/v1/settings/local-roots/{id}
DELETE /api/v1/settings/local-roots/{id}?revision=2
```

更新上传并发：

```json
{
  "revision": 2,
  "maxConcurrentFiles": 4
}
```

并发范围为 `1-8`。提高限制会立即调度排队文件；降低限制不会取消正在上传的文件。

添加本地根目录：

```json
{
  "revision": 2,
  "root": {
    "name": "归档",
    "path": "E:\\Archive",
    "mode": "read-only"
  }
}
```

更新目录时使用相同结构。`mode` 只能是 `read-only` 或 `read-write`。任务正在使用目录时，改变路径/权限或移除目录返回 `409`。

更新 139 凭据：

```json
{
  "revision": 2,
  "yun139": {
    "authorization": "...",
    "account": "",
    "username": "",
    "password": "",
    "mailCookies": "",
    "userDomainId": ""
  }
}
```

候选凭据验证失败时保留原 client 和原配置。

## 后端目录选择器

```text
GET /api/v1/filesystem/volumes
GET /api/v1/filesystem/directories?path=D:\Projects
```

只返回目录，不返回文件；首版拒绝 UNC 网络路径和目录符号链接。

## 本地文件

### 浏览

```text
GET /api/v1/local/entries?rootId=downloads&path=movies&offset=0&limit=100&sort=name&direction=asc
```

`sort` 支持 `name`、`size`、`modifiedAt`；`direction` 支持 `asc`、`desc`；单页最多 500 项。

### 读取文件内容

```text
GET  /api/v1/local/content?rootId=downloads&path=movies/video.mp4
HEAD /api/v1/local/content?rootId=downloads&path=movies/video.mp4
```

响应支持标准 HTTP Range 请求，可用于视频播放、进度跳转和断点读取。目标必须是授权根目录内的普通文件。

### 创建目录

```text
POST /api/v1/local/folders
```

```json
{
  "parent": { "rootId": "downloads", "path": "movies" },
  "name": "2026"
}
```

### 重命名

```text
POST /api/v1/local/rename
```

```json
{
  "source": { "rootId": "downloads", "path": "old.txt" },
  "name": "new.txt"
}
```

### 复制或移动

```text
POST /api/v1/local/copy
POST /api/v1/local/move
```

```json
{
  "source": { "rootId": "downloads", "path": "file.txt" },
  "target": { "rootId": "archive", "path": "backup" }
}
```

`target` 表示目标目录。操作不会静默覆盖同名对象。

### 永久删除

```text
DELETE /api/v1/local/entries
```

```json
{
  "items": [
    { "rootId": "downloads", "path": "obsolete.txt" }
  ]
}
```

删除不可恢复，前端必须二次确认。

## 139 个人网盘

```text
GET    /api/v1/cloud/status
POST   /api/v1/cloud/refresh
GET    /api/v1/cloud/quota
GET    /api/v1/cloud/entries?parentId=/&cursor=&pageSize=100
POST   /api/v1/cloud/folders
POST   /api/v1/cloud/rename
POST   /api/v1/cloud/copy
POST   /api/v1/cloud/move
DELETE /api/v1/cloud/entries
GET    /api/v1/cloud/download?id={fileId}
```

云端引用：

```json
{ "id": "provider-object-id", "isDir": true }
```

创建目录：

```json
{
  "parent": { "id": "/", "isDir": true },
  "name": "Backup"
}
```

重命名：

```json
{
  "source": { "id": "provider-object-id", "isDir": false },
  "name": "new-name.txt"
}
```

复制和移动：

```json
{
  "source": { "id": "source-id", "isDir": false },
  "target": { "id": "target-folder-id", "isDir": true }
}
```

移入云端回收站：

```json
{
  "items": [
    { "id": "provider-object-id", "isDir": false }
  ]
}
```

下载接口返回临时地址：

```json
{ "url": "https://temporary-download-url" }
```

## 应用分享

分享记录保存在配置文件同目录的 `app.db` SQLite 数据库中，SQLite 驱动为 `modernc.org/sqlite`。配置仍保存在 `config.json`；旧版本的 `transfers.json` 会在首次启动时导入 SQLite，并保留 `.pre-sqlite.bak` 与 `.migrated` 文件。

管理接口需要应用已初始化：

```text
GET    /api/v1/shares
POST   /api/v1/shares
PATCH  /api/v1/shares/{id}
DELETE /api/v1/shares/{id}
POST   /api/v1/shares/{id}/rotate-token
```

创建分享：

```json
{
  "title": "项目资料",
  "object": { "id": "provider-object-id", "isDir": true },
  "password": "optional-password",
  "expiresAt": "2026-12-31T00:00:00Z"
}
```

创建一个包含多个文件或文件夹的分享时使用 `objects`；每个对象保留创建时的名称和大小：

```json
{
  "title": "项目资料",
  "objects": [
    {
      "object": { "id": "file-id", "isDir": false },
      "objectName": "说明.txt",
      "objectSize": 1024
    },
    {
      "object": { "id": "folder-id", "isDir": true },
      "objectName": "设计稿",
      "objectSize": 0
    }
  ],
  "password": "optional-password",
  "expiresAt": "2026-12-31T00:00:00Z"
}
```

`object` 单对象格式继续兼容。多对象分享的公开根目录展示全部已选对象；文件路径使用对象名称，文件夹内路径使用 `对象名称/子路径`。同一分享最多包含 500 个对象，且不允许重复对象或同名对象。

创建和轮换接口只在响应中返回一次应用分享 URL。数据库只保存 Token 哈希和密码哈希，不返回 139 Authorization 或内部凭据。

公开接口不需要管理端页面初始化：

```text
GET  /api/v1/public/shares/{token}
POST /api/v1/public/shares/{token}/unlock
GET  /api/v1/public/shares/{token}/entries?path=&ticket=
HEAD /api/v1/public/shares/{token}/content?path=&ticket=
GET  /api/v1/public/shares/{token}/content?path=&ticket=
```

分享内容实时读取 139 个人网盘。公开路径只能从分享根目录逐级解析，不能提交分享外的云端对象 ID。下载接口只由后端完成分享校验并获取 139 临时地址，响应 `{ "url": "..." }`；浏览器随后直接访问 139 下载，不经过本应用转发文件内容，也不由本应用承担大文件带宽。

分享页面地址为 `/s/{token}`，独立于管理端布局。密码分享先调用 `unlock` 获取短期访问票据，票据不放入分享 URL。单文件分享展示文件名、大小和下载说明；文件夹分享展示每个条目的名称、类型和大小。

## 上传任务

### 创建任务

```text
POST /api/v1/transfers/uploads
```

```json
{
  "sources": [
    { "rootId": "downloads", "path": "movie.mp4" },
    { "rootId": "downloads", "path": "photos" }
  ],
  "target": { "id": "/", "isDir": true }
}
```

返回 `202 Accepted`。目录会递归扫描，同名云端目录会合并；文件上传使用 139 服务端最终返回的名称。

### 查询和取消

```text
GET  /api/v1/transfers
GET  /api/v1/transfers/{id}
POST /api/v1/transfers/{id}/cancel
```

任务状态包括：

```text
queued
scanning
uploading
completed
partially_failed
failed
cancelled
```

### SSE

```text
GET /api/v1/events
```

每秒发送一个 `transfers` 事件，并每 15 秒发送 heartbeat。页面断线重连后可通过任务查询接口恢复完整状态。

事件示例：

```text
event:transfers
data:{"items":[{"id":"task-id","status":"uploading","totalFiles":3,"completedFiles":1,"failedFiles":0,"totalBytes":300,"uploadedBytes":120,"currentFiles":[{"name":"two.txt","size":100,"completed":20}]}]}
```

任务响应完整结构：

```json
{
  "id": "task-id",
  "status": "uploading",
  "createdAt": "2026-07-29T12:00:00Z",
  "updatedAt": "2026-07-29T12:00:01Z",
  "totalFiles": 3,
  "completedFiles": 1,
  "failedFiles": 0,
  "totalBytes": 300,
  "uploadedBytes": 120,
  "currentFiles": [
    {
      "name": "two.txt",
      "size": 100,
      "completed": 20
    }
  ],
  "errors": [
    {
      "path": "failed.txt",
      "message": "上传失败"
    }
  ]
}
```

## 关键响应模型

### 本地目录列表

```json
{
  "items": [
    {
      "name": "movies",
      "path": "backup/movies",
      "isDir": true,
      "size": 0,
      "modifiedAt": "2026-07-29T12:00:00Z",
      "writable": true
    }
  ],
  "total": 1
}
```

最后一页时 `nextOffset` 因 `omitempty` 可能不返回。`path` 始终是相对授权根的 `/` 分隔路径。

### 云端目录列表

```json
{
  "items": [
    {
      "id": "provider-id",
      "name": "Backup",
      "size": 0,
      "isDir": true,
      "createdAt": "2026-07-29T12:00:00Z",
      "updatedAt": "2026-07-29T12:00:00Z"
    }
  ],
  "nextCursor": "opaque-provider-cursor",
  "complete": false
}
```

前端必须把 `id` 视为不透明值。`complete=true` 时停止翻页；否则使用返回的 `nextCursor` 请求下一页。

### 容量

```json
{
  "totalBytes": 1099511627776,
  "usedBytes": 536870912000
}
```

## 前端联调

### 方案一：Rsbuild 开发代理（推荐）

在 `web/rsbuild.config.ts` 增加 `/api` 代理后，前端统一使用相对 URL：

```ts
import { defineConfig } from '@rsbuild/core';
import { pluginVue } from '@rsbuild/plugin-vue';

export default defineConfig({
  plugins: [pluginVue()],
  server: {
    proxy: {
      '/api': {
        target: 'http://127.0.0.1:13005',
        changeOrigin: true,
      },
    },
  },
});
```

启动顺序：

```powershell
# 仓库根目录
go run . --port 13005 --config .\config.dev.json

# web 目录
pnpm run dev
```

浏览器访问 `http://localhost:3000`。前端请求使用 `/api/v1/...`，不需要硬编码后端主机。

### 方案二：直接跨域请求

也可以直接请求：

```ts
const API_BASE = 'http://127.0.0.1:13005/api/v1';
```

后端目前只允许以下浏览器 Origin：

- `http://localhost:3000`
- `http://127.0.0.1:3000`

更换前端端口会收到 `403 FORBIDDEN`，需要同步修改后端允许列表。命令行工具不携带 Origin 时可以访问本机 API。

### 推荐 fetch 封装

```ts
type ApiErrorBody = {
  error: {
    code: string;
    message: string;
    details: unknown;
  };
};

export async function api<T>(path: string, init: RequestInit = {}): Promise<T> {
  const headers = new Headers(init.headers);
  if (init.body) headers.set('Content-Type', 'application/json');

  const response = await fetch(`/api/v1${path}`, { ...init, headers });
  if (!response.ok) {
    const body = (await response.json()) as ApiErrorBody;
    throw new Error(`${body.error.code}: ${body.error.message}`);
  }
  if (response.status === 204) return undefined as T;
  return (await response.json()) as T;
}
```

调用示例：

```ts
const state = await api<{ initialized: boolean }>('/bootstrap/status');

await api<void>('/local/folders', {
  method: 'POST',
  body: JSON.stringify({
    parent: { rootId: 'downloads', path: '' },
    name: 'Backup',
  }),
});
```

### revision 联调规则

设置修改必须使用最近一次 SettingsView 返回的 `revision`：

1. 页面打开时 `GET /settings`。
2. 修改设置时提交当前 `revision`。
3. 保存成功后，用响应中的新 `revision` 替换本地值。
4. 收到 `409 CONFLICT` 时重新 `GET /settings`，展示最新设置后再提交。

Token 自动刷新也可能在后台更新配置并递增 revision，因此不能假设 revision 只会被当前页面修改。

### SSE 联调

使用浏览器原生 `EventSource`：

```ts
const events = new EventSource('/api/v1/events');

events.addEventListener('transfers', (event) => {
  const snapshot = JSON.parse((event as MessageEvent).data);
  // 使用 snapshot.items 整体替换任务列表
});

events.onerror = () => {
  // EventSource 会自动重连；也可以 GET /transfers 主动恢复快照。
};
```

上传进度回调频繁，前端应更新已有行，不要每次事件都重建页面布局。

## 联调检查清单

### 1. 后端可用

```powershell
Invoke-RestMethod http://127.0.0.1:13005/health
```

预期：

```json
{ "status": "ok", "initialized": false }
```

### 2. 初始化路由判断

```powershell
Invoke-RestMethod http://127.0.0.1:13005/api/v1/bootstrap/status
```

- `initialized=false`：前端进入 `/setup`。
- `initialized=true`：前端进入主文件页面。

### 3. 初始化门禁

初始化前访问：

```powershell
curl.exe -i http://127.0.0.1:13005/api/v1/settings
```

预期状态码 `503`，错误码 `NOT_INITIALIZED`。

### 4. 目录选择器

```powershell
Invoke-RestMethod http://127.0.0.1:13005/api/v1/filesystem/volumes
Invoke-RestMethod 'http://127.0.0.1:13005/api/v1/filesystem/directories?path=D:\'
```

确认只返回目录，且选中的目录在 bootstrap 前仍真实存在。

### 5. 完成 bootstrap

使用真实有效的 139 凭据调用 `POST /bootstrap`。成功后再次查询 bootstrap status，预期 `initialized=true`，并确认指定位置生成 `config.json`。

### 6. 本地文件

- 浏览只读根目录成功。
- 在只读根目录创建文件夹返回 `403`。
- 在读写根目录创建、重命名、复制、移动和删除成功。
- `path=../outside` 返回 `400`，不能访问授权目录外部。

### 7. 个人网盘

- `/cloud/status` 的 `connected=true`。
- 根目录使用 `parentId=/` 能正常浏览。
- 创建目录、重命名、复制、移动和回收站操作成功。
- `/cloud/download` 返回可用的临时 URL。

### 8. 上传任务

- 创建包含文件和目录的上传任务返回 `202`。
- `/events` 能收到 `scanning`、`uploading` 和最终状态。
- 修改上传并发后，新任务调度数量发生变化。
- 取消任务后状态变为 `cancelled`。
- 上传任务使用本地根目录期间，移除该根目录返回 `409`。

## 当前前端缺口

后端联调所需接口已经存在，但以下前端内容尚未实现：

- `/setup` 初始化页面及自动路由守卫。
- 后端目录树选择器。
- 本地文件和个人网盘浏览器。
- 设置页面和 revision 冲突处理。
- 上传目标选择器、任务面板和 SSE 状态展示。

因此目前只能通过 PowerShell、curl、Postman 或自行编写的前端代码调用 API，不能通过现有 `web/` 页面完成初始化。
