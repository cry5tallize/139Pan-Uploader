# SQLite 持久化与应用分享改造计划

## 1. 目标

本次改造同时完成两件事：

1. 使用 SQLite 替换当前上传任务的 `transfers.json` 持久化。
2. 增加一套由本应用管理的 139 个人网盘分享功能。

SQLite 驱动必须使用 `modernc.org/sqlite`，通过标准库 `database/sql` 访问。不得引入 CGO 驱动、`github.com/mattn/go-sqlite3` 或 ORM。

### 1.1 保留范围

- `config.json` 继续保存应用配置、139 凭据、本地授权根目录和上传并发配置。
- `internal/139` 继续只负责 139 协议，不依赖本应用数据库、配置或 HTTP 层。
- 云端空间继续固定为 `yun139.PersonalNew`。
- 本地文件安全模型继续使用现有 `os.Root` 和 `rootId + 相对路径` 约束。
- 分享只针对 139 个人网盘对象，不分享本地授权目录。

### 1.2 本次不做

- 不调用 139 原生“创建分享链接”接口。
- 不把明文分享 Token 或分享密码写入数据库。
- 不做多用户账号体系、复杂 ACL、评论、收藏或在线编辑。
- 不在分享页面暴露 139 临时下载 URL、Authorization、账号或内部对象 ID。
- 不把配置文件迁移进 SQLite。

## 2. 当前代码基础与改造影响

当前后端启动顺序在 `main.go`：

1. 加载 `ConfigService`。
2. 创建本地服务和云端服务。
3. 使用配置文件旁的 `transfers.json` 创建持久化上传服务。
4. 创建 Gin 路由。

当前上传持久化在 `internal/service/transfer_store.go`：

- 启动时读取带 `version` 和 `items` 的 JSON。
- 运行中将完整任务快照写入临时文件，再原子替换目标文件。
- 复杂字段（来源、目标、当前文件、错误）全部随 `model.Transfer` JSON 保存。
- 重启时未完成任务会转为 `cancelled`，不恢复上传。

本次改造应保持上述外部行为，改变的只是持久化介质和初始化路径。分享服务应在同一个 SQLite 数据库上工作，但不应让上传业务直接依赖分享业务。

## 3. 最终文件布局

默认配置路径为 `config.json` 时，文件布局为：

```text
config.json       应用设置和 139 凭据，保持现状
app.db            SQLite 数据库，上传任务和分享记录
app.db-wal        SQLite WAL 文件，运行时可能存在
app.db-shm        SQLite 共享内存文件，运行时可能存在
transfers.json    迁移前旧文件，成功迁移后改名为 transfers.json.migrated
```

数据库路径应由 `filepath.Join(filepath.Dir(configService.Path()), "app.db")` 得出，不能依赖当前工作目录。

发布文档、备份说明和日志中不得把 `app.db-wal`、`app.db-shm` 当成可单独恢复的数据库文件；备份必须使用 SQLite 一致性备份流程或在服务停止后同时复制数据库相关文件。

## 4. 数据库基础设施

### 4.1 依赖与驱动

在 `go.mod` 增加明确的直接依赖：

```text
modernc.org/sqlite
```

数据库包中使用：

```go
import (
    "database/sql"
    _ "modernc.org/sqlite"
)
```

实际 driver 名称必须以 `modernc.org/sqlite` 当前版本文档和本地测试确认；默认按其标准 `sqlite` driver 名称实现，不写死未经验证的别名。

### 4.2 `Database` 封装

新增 `internal/service/database.go` 或等价的独立数据库包，职责包括：

- 根据数据库路径创建父目录并打开 `sql.DB`。
- 设置连接池策略。SQLite 单进程写入，建议 `SetMaxOpenConns(1)`；读写事务通过同一个连接池串行化，避免 Windows 文件锁和写入竞争。
- 设置 `PRAGMA foreign_keys = ON`。
- 设置 `PRAGMA busy_timeout`，例如 5000 毫秒。
- 使用 WAL 模式时检查实际返回值；若环境不接受 WAL，记录安全错误并使用兼容模式。
- 设置合适的同步级别，默认优先可靠性而非极限吞吐。
- 执行版本化 migration。
- 提供 `Close()`，关闭前由主程序显式调用。

每个新连接都必须应用必要的连接级 PRAGMA；在 `SetMaxOpenConns(1)` 下仍要测试连接重建后的行为，不能假设连接永远不变。

### 4.3 Migration 表

```sql
CREATE TABLE IF NOT EXISTS schema_migrations (
    version INTEGER PRIMARY KEY,
    applied_at TEXT NOT NULL
);
```

migration 应在事务内执行，流程为：

1. 查询当前最大版本。
2. 按顺序执行缺失 migration。
3. 每个版本成功后写入 `schema_migrations`。
4. 任一步失败则回滚该版本并让启动失败。

禁止静默跳过未知的高版本数据库。未来版本启动旧程序时应明确返回“不支持的数据库版本”。

## 5. SQLite Schema

### 5.1 上传任务表

为降低迁移风险，`transfers` 保留上传任务的稳定查询字段，同时把现有复杂 JSON 结构放在受控 JSON 列中。不要把 `model.Transfer` 的每个临时进度字段都拆成大量表。

```sql
CREATE TABLE transfers (
    id TEXT PRIMARY KEY,
    status TEXT NOT NULL,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    queue_order INTEGER NOT NULL DEFAULT 0,
    retry_of TEXT NOT NULL DEFAULT '',
    total_files INTEGER NOT NULL DEFAULT 0,
    completed_files INTEGER NOT NULL DEFAULT 0,
    failed_files INTEGER NOT NULL DEFAULT 0,
    total_bytes INTEGER NOT NULL DEFAULT 0,
    uploaded_bytes INTEGER NOT NULL DEFAULT 0,
    confirmed_bytes INTEGER NOT NULL DEFAULT 0,
    sources_json TEXT NOT NULL,
    target_json TEXT NOT NULL,
    current_files_json TEXT NOT NULL,
    errors_json TEXT NOT NULL
);

CREATE INDEX transfers_status_created_idx
    ON transfers(status, created_at DESC);

CREATE INDEX transfers_queue_order_idx
    ON transfers(queue_order);
```

运行速度、排队位置、ETA、当前活跃文件等瞬时字段不作为重启后的权威数据保存。启动加载时按当前逻辑重置瞬时状态；未完成任务转为取消，并补充“应用退出，未完成任务已取消”的错误。

`sources_json`、`target_json`、`current_files_json`、`errors_json` 必须由 `encoding/json` 编解码，禁止拼接 JSON 字符串。写入任务快照时使用事务，保证一条任务的字段不会出现半套新值。

### 5.2 分享表

```sql
CREATE TABLE shares (
    id TEXT PRIMARY KEY,
    token_hash BLOB NOT NULL UNIQUE,
    title TEXT NOT NULL,
    object_id TEXT NOT NULL,
    object_name TEXT NOT NULL,
    object_is_dir INTEGER NOT NULL CHECK (object_is_dir IN (0, 1)),
    object_size INTEGER NOT NULL DEFAULT 0,
    password_hash BLOB,
    expires_at TEXT,
    enabled INTEGER NOT NULL DEFAULT 1 CHECK (enabled IN (0, 1)),
    access_count INTEGER NOT NULL DEFAULT 0,
    last_access_at TEXT,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);

CREATE INDEX shares_enabled_expires_idx
    ON shares(enabled, expires_at);

CREATE INDEX shares_created_idx
    ON shares(created_at DESC);
```

字段规则：

- `id` 是管理端内部 ID，不用于公开访问。
- `token_hash` 使用 SHA-256 或同等固定长度摘要；公开 Token 本身只在创建响应中返回一次。
- Token 使用 `crypto/rand` 生成至少 32 字节随机值，并采用 URL 安全编码。
- `password_hash` 使用适合密码的慢哈希，例如 `golang.org/x/crypto/argon2`；不能使用 SHA-256 直接保存分享密码。
- `expires_at = NULL` 表示不过期；过期分享视为不存在或不可访问。
- `object_id` 是创建分享时记录的 139 对象 ID。分享目录采用实时读取，目录内容变化会反映到分享页面。
- `object_name`、`object_size` 是创建分享时的展示快照；进入分享时应根据实际对象情况刷新名称/元数据，无法查询时返回安全的上游错误。
- `access_count` 只统计成功通过分享校验的公开访问，不统计管理端查询和失败密码尝试。

### 5.3 可选访问日志

第一版不保存逐次访问日志，以避免公开下载高频写入 SQLite。若产品需要审计，再增加：

```sql
CREATE TABLE share_access_logs (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    share_id TEXT NOT NULL REFERENCES shares(id) ON DELETE CASCADE,
    accessed_at TEXT NOT NULL,
    action TEXT NOT NULL,
    success INTEGER NOT NULL,
    remote_addr_hash BLOB
);
```

第一版只原子递增 `shares.access_count`，可采用内存批量刷新或低频事务刷新；不能为了一个下载字节流在每个 Range 请求中写数据库。

## 6. 迁移 `transfers.json`

### 6.1 迁移触发条件

启动打开 `app.db` 并完成基础 migration 后，检查同目录的 `transfers.json`：

- 数据库已有迁移标记：不重复导入。
- 没有迁移标记且旧文件不存在：创建空的迁移标记，正常启动。
- 没有迁移标记且旧文件存在：执行一次导入。
- 旧文件格式错误、版本不支持、ID 重复或写入失败：整次事务回滚，启动失败，不能部分导入后继续运行。

建议增加一个单独的 migration/import marker，例如 `storage_migrations` 表，记录 `transfers_json_import_v1` 的状态、时间和源文件摘要，避免仅依赖“表是否为空”判断。

### 6.2 导入规则

1. 使用现有 `transferStore.load()` 的严格 JSON 解码规则读取旧文件，保留未知字段拒绝和尾随 JSON 拒绝。
2. 对每条 `model.Transfer` 执行和当前启动恢复逻辑相同的规范化：
   - 校验非空 ID 和重复 ID。
   - 归一化空数组，避免 `null` 与 `[]` 行为不一致。
   - 重置速度等瞬时字段。
   - 未完成状态转为 `cancelled` 并追加退出错误。
3. 将稳定字段写入列，将复杂字段 JSON 编码后写入对应 JSON 列。
4. 使用 `INSERT`，不使用静默覆盖；任何重复都让事务失败。
5. 成功提交后将旧文件改名为 `transfers.json.migrated`，原文件不得直接删除。
6. 改名失败时要明确记录：数据库事务已经成功，但迁移标记和幂等机制必须确保下次启动不会重复导入；必要时保留旧文件并报告人工处理。

### 6.3 迁移备份与回滚

迁移前先复制旧文件为带时间戳的备份，例如 `transfers.json.pre-sqlite-20260822T...bak`，复制失败则不启动迁移。数据库初次创建失败或迁移失败时保留旧文件和备份。

迁移成功后不立即删除备份；至少保留一个可手工恢复的旧 JSON 文件。确认版本稳定后再由后续清理策略处理，不自动删除用户数据。

### 6.4 失败后的启动行为

错误信息只能包含路径、版本、记录数量和安全摘要，不包含 139 凭据或完整任务内容。启动应失败而不是用空数据库覆盖旧数据。

## 7. 上传任务服务改造

### 7.1 新接口

将当前 `transferStore` 替换为数据库仓储，例如：

```go
type TransferRepository interface {
    LoadAll(context.Context) ([]model.Transfer, error)
    Upsert(context.Context, model.Transfer) error
    Delete(context.Context, string) error
    DeleteTerminal(context.Context) (int, error)
}
```

由于上传服务存在高频进度变化，仓储实现不能为每个字节进度都同步写一条 SQL。保持现有 `persistMu` 和节流策略：

- 创建、状态变化、取消、暂停、恢复、删除等关键变化立即写入。
- 进度更新按当前节流逻辑批量保存。
- 一个持久化批次使用事务。
- 数据库错误要反馈到任务或 API，不得仅记录日志后假装保存成功。

### 7.2 加载恢复

`NewPersistentTransferService` 改为接收 `*sql.DB` 或 `TransferRepository`，不要在 service 内部自行打开多个数据库连接。加载后的状态规范化、任务排序、恢复取消行为与现有测试保持一致。

可保留 `NewTransferService` 作为纯内存测试构造函数，但生产构造必须经过 SQLite repository。不要为了兼容旧调用方保留生产 JSON 双写；测试辅助构造和真实持久化路径应明确区分。

### 7.3 删除旧 JSON store

迁移稳定后删除或废弃 `transfer_store.go` 的生产路径，并删除所有 `transfers.json` 运行时读写。保留迁移读取代码或独立迁移包，直到确认历史版本升级路径已覆盖；不要让新版本继续双写 JSON。

## 8. 分享服务设计

新增 `internal/service/share.go`，只依赖 `*sql.DB`、`CloudService` 所需的最小接口和时钟/随机数注入。

### 8.1 服务职责

- 创建分享：校验云端对象、生成 Token、哈希 Token 和密码、插入记录。
- 查询管理列表：分页、按启用状态和过期状态过滤，永远不返回哈希和明文 Token。
- 更新分享：标题、密码、过期时间、启用状态；不默认更换 Token。
- 删除分享：删除管理记录，使旧链接立即失效。
- 解析公开 Token：哈希查找、检查 enabled 和 expires_at、返回最小公开上下文。
- 统计访问：只在校验成功后以事务或低频批量方式递增。

### 8.2 分享快照与实时内容

创建分享时只保存一个云端根对象引用，不复制 139 文件。目录分享实时调用云端列表接口，因此：

- 139 中新增或删除内容会反映到分享页面。
- 原对象被移动、删除或权限变化时，公开页面返回安全的 `NOT_FOUND` 或 `UPSTREAM_ERROR`。
- 访问者只能从分享根对象向下浏览，不能提交任意云端 ID 读取分享外的对象。

不要相信客户端提交的任意 `objectId`。每次公开目录请求使用分享记录中的根对象和服务端维护的路径/节点上下文校验。更稳妥的第一版 API 是使用签名的 opaque node cursor 或服务端根据相对路径逐级解析，而不是公开可复用的 139 ID。

### 8.3 分享密码

如果分享配置了密码，公开 API 必须要求密码。密码校验失败统一返回 `SHARE_PASSWORD_REQUIRED` 或 `SHARE_PASSWORD_INVALID`，不要泄露分享是否存在给未通过校验的请求；对不存在、禁用和错误密码尽量使用一致响应。

密码校验成功后的浏览器状态建议使用短期、HttpOnly、SameSite cookie 或短期签名访问票据，而不是让前端持续把密码放在 URL。第一版若使用票据，票据应包含分享 ID、过期时间和随机签名，且不能替代数据库中的分享 Token。

## 9. CloudService / 139 适配改造

### 9.1 最小云端接口

扩展 `CloudService` 对外提供分享所需的安全方法，而不是让 handler 直接访问 `yun139.Client`：

- 获取并校验分享根对象元数据。
- 列出指定分享目录的直接子项。
- 获取指定分享文件的临时下载地址或打开上游响应。

内部仍固定传入 `yun139.PersonalNew`。分享 service 和 handler 不得传入任意 `space`。

### 9.2 下载代理

公开下载建议由后端代理：

1. 校验分享 Token、密码票据和分享内对象引用。
2. 调用 CloudService 获取短期 139 下载地址。
3. 后端使用严格 TLS HTTP client 请求上游。
4. 转发必要的 `Content-Type`、`Content-Length`、`Content-Range`、`Accept-Ranges`、`ETag` 等安全响应头。
5. 支持客户端 Range、HEAD 和取消请求上下文。
6. 不向客户端返回完整上游 URL。

必须限制可转发的上游目标，不能让客户端提交任意 URL 形成 SSRF。上游请求只能使用 CloudService 返回并经过 URL 校验的 139 域名/地址；如果采用重定向，必须限制重定向目标或由 HTTP client 禁止不受控跳转。

如果第一版使用“后端返回临时 URL”而不是代理，必须明确这是降级方案：会暴露 139 URL、无法统一 Range/访问统计，也不符合本需求的套层分享目标。默认实现应采用代理。

## 10. HTTP API 设计

### 10.1 管理 API

管理接口放在现有 `/api/v1` 下，并挂在 `requireInitialized()` 之后：

```text
GET    /api/v1/shares
POST   /api/v1/shares
GET    /api/v1/shares/:id
PATCH  /api/v1/shares/:id
DELETE /api/v1/shares/:id
POST   /api/v1/shares/:id/rotate-token
```

创建请求示例：

```json
{
  "title": "项目资料",
  "object": { "id": "provider-id", "isDir": true },
  "password": "optional-password",
  "expiresAt": "2026-12-31T00:00:00Z"
}
```

创建响应只在这一次返回明文分享 URL 或 Token：

```json
{
  "share": {
    "id": "internal-id",
    "title": "项目资料",
    "objectName": "项目资料",
    "isDir": true,
    "enabled": true,
    "hasPassword": true,
    "expiresAt": "2026-12-31T00:00:00Z",
    "createdAt": "2026-08-22T10:00:00Z"
  },
  "url": "/s/one-time-visible-token"
}
```

列表和详情响应永远不返回 `token_hash`、`password_hash`、139 Authorization、临时下载 URL 或完整数据库错误。

### 10.2 公开 API

公开 API 不放在需要管理初始化状态的前端页面路由中，但仍要求数据库和云端服务已正确启动：

```text
GET  /api/public/shares/:token
POST /api/public/shares/:token/unlock
GET  /api/public/shares/:token/entries
HEAD /api/public/shares/:token/content
GET  /api/public/shares/:token/content
```

公开目录响应只返回名称、类型、大小、时间、预览能力和一个分享内 opaque item reference。不要直接把 139 原始 ID 当作可无限制调用的公开参数。

错误状态建议：

- `404 SHARE_NOT_FOUND`：不存在、禁用或已过期。
- `401 SHARE_PASSWORD_REQUIRED`：需要密码或访问票据。
- `403 SHARE_PASSWORD_INVALID`：密码错误或票据无效。
- `404 SHARE_ITEM_NOT_FOUND`：分享内对象不存在。
- `502 UPSTREAM_ERROR`：139 请求失败。
- `416 RANGE_NOT_SATISFIABLE`：Range 无效。

不要让公开 API 被当前 `originGuard` 的管理端 Origin 白名单误挡。公开 GET 可以允许无 Origin；修改类管理 API 仍遵循现有 Origin/Content-Type 防护。若需要跨域嵌入，必须另行明确 CORS 范围，默认不允许。

## 11. 前端页面与路由

### 11.1 管理端

新增 `SharesView.vue`，在 `MainLayout.vue` 主导航中加入“分享”。

管理页面提供：

- 分享列表、启用状态、文件名、类型、创建时间、过期时间、访问次数。
- 从云端文件表格选择对象后创建分享。
- 设置标题、可选密码、可选过期时间。
- 复制链接、禁用/启用、删除、修改分享参数、重新生成 Token。
- 明确显示 Token 只在创建或重新生成后展示一次。

新增类型、API 和 store，沿用当前 Vue composables/store 风格，不提前引入 Pinia 之外的新全局状态体系。

### 11.2 公开分享页

新增顶层路由：

```text
/s/:token
```

该路由不能进入 `MainLayout`，避免加载管理导航、云盘连接状态和设置内容。新增 `ShareView.vue`，支持：

- 分享标题和根目录信息。
- 密码解锁状态。
- 面包屑和目录浏览。
- 文件下载。
- 图片预览。
- 浏览器支持的音视频播放，使用后端 content endpoint 和 Range。
- 加载中、过期、禁用、密码错误、云端不可用、空目录和对象已删除状态。
- 移动端窄屏布局，不出现横向溢出或按钮文字重叠。

路由守卫必须允许 `/s/:token` 在应用未初始化时加载分享页；但后端公开接口是否可用应由实际运行状态和云端配置决定。管理端 `/`、`/cloud`、`/shares` 仍按现有 bootstrap 状态守卫。

## 12. 启动与生命周期装配

修改 `main.go`：

1. 加载 `ConfigService`。
2. 计算 `app.db` 路径。
3. 打开数据库、应用 PRAGMA、执行 migration。
4. 执行一次 `transfers.json` 导入。
5. 创建 LocalService、CloudService、TransferRepository、TransferService、ShareService。
6. 将 ShareService 放入 `handler.Dependencies`。
7. 创建路由并启动 HTTP 服务。
8. 关闭顺序：停止接受 HTTP 请求，关闭上传服务，关闭云端 client，刷新分享统计/关闭 ShareService，最后关闭 SQLite。

数据库打开、migration 或历史数据导入失败时不得启动 HTTP 服务，避免用户看到一个不完整状态的应用。

测试构造函数应支持传入临时数据库路径或已打开的 `*sql.DB`，不要让测试写入发布目录。

## 13. 安全要求

- 数据库文件权限设为当前平台可用的最严格权限，至少沿用配置和旧 transfer store 的 `0600` 意图。
- Token 使用密码学随机数；日志不得记录明文 Token、Token 哈希、分享密码、密码哈希、139 Authorization 或临时下载 URL。
- 分享标题、文件名和错误消息按 JSON/HTML 上下文正确编码，防止 XSS。
- 公开请求对 Token、密码错误、目录枚举和下载请求增加限流；至少先限制密码失败频率。
- 公开下载设置合理的请求头和上下文超时，不能无限占用后端 goroutine/连接。
- 不信任公开客户端提交的云端对象 ID、路径或上游 URL。
- 管理删除分享后，旧 Token 必须立即失效。
- Token 轮换后旧 Token 必须立即失效。
- 公开页面不加载管理端凭据接口，不调用 `/api/v1/settings`、`/cloud/status` 等管理 API。
- 不把访问者 IP 原文写入日志；如未来增加访问审计，默认只保存截断/哈希后的地址。
- 分享功能上线前应明确公网暴露风险。当前后端默认监听 `0.0.0.0` 且没有管理端登录，公网部署不能被视为安全的多用户服务。

## 14. 实施阶段

### 阶段 A：依赖和数据库核心

- 增加 `modernc.org/sqlite` 直接依赖并锁定版本。
- 实现数据库打开、连接策略、PRAGMA、migration 表和错误包装。
- 编写数据库生命周期、schema 版本和重启测试。
- 完成后运行 `go test ./internal/service ./internal/handler`。

### 阶段 B：上传任务迁移

- 实现 `transfers` repository。
- 将 TransferService 的生产持久化替换为 repository。
- 实现严格 `transfers.json` 导入、备份、迁移 marker 和幂等处理。
- 保持当前任务重启取消、排序、删除、暂停/恢复、重试和持久化节流行为。
- 删除生产路径中的 JSON 双写。
- 增加旧文件迁移、重复 ID、损坏 JSON、事务回滚、重启恢复和数据库锁测试。

### 阶段 C：分享领域和数据库操作

- 增加 share model、repository、ShareService。
- 实现 Token/密码哈希、过期判断、启用状态、创建/更新/删除/轮换。
- 实现公开 Token 解析和访问计数。
- 增加服务层单元测试，不接触真实 139 服务。

### 阶段 D：云端读取和下载代理

- 为 CloudService 增加分享所需的最小只读接口。
- 增加分享根对象和子节点校验。
- 实现严格 TLS 的上游读取、Range、HEAD 和取消。
- 用本地 `httptest.Server` 伪造云端响应，验证不会发生任意 URL 转发和敏感信息泄漏。

### 阶段 E：管理 API 与公开 API

- 扩展 handler Dependencies 和路由。
- 实现管理分享 CRUD、Token 轮换和错误映射。
- 实现公开分享元信息、解锁、目录和 content endpoint。
- 补齐 HTTP 状态码、缓存策略、Range 和安全响应头。
- 增加 handler 集成测试。

### 阶段 F：前端管理与公开页面

- 增加 API/type/store。
- 增加管理导航和 `SharesView.vue`。
- 从 CloudView 的文件选择动作创建分享。
- 增加不经过 MainLayout 的 `/s/:token` 和 `ShareView.vue`。
- 实现密码、目录、图片、音视频、下载和错误状态。
- 在桌面和移动视口检查布局。

### 阶段 G：联调、迁移演练和发布

- 使用复制的真实 `transfers.json` 在临时目录演练首次升级。
- 验证备份、`.migrated` 文件、幂等重启和异常回滚。
- 验证分享创建、访问、密码、过期、禁用、删除、轮换和云端对象删除。
- 运行全量 Go 与前端验证。
- 更新 `BACKEND_API.md`、`PROJECT_DESIGN.md` 和发布说明，记录 `app.db` 备份方式。

## 15. 测试清单

### 数据库与迁移

- 使用 `modernc.org/sqlite` driver 成功打开临时数据库。
- migration 只执行一次，版本正确记录。
- 未知高版本数据库拒绝启动。
- 外键、busy timeout、连接池和关闭行为正确。
- `transfers.json` 不存在时正常启动。
- 合法旧文件完整导入。
- 未完成任务导入后变为取消。
- 损坏 JSON、尾随 JSON、未知版本、空 ID、重复 ID 全部回滚。
- 迁移后重启不重复导入。
- 旧文件备份和 `.migrated` 行为正确。
- 数据库写入失败不会返回“已保存”。

### 上传任务回归

- 创建、查询、删除、清空、取消、暂停、恢复、优先级和重试。
- 多任务共享并发上限。
- 进度持久化节流后仍能恢复合理快照。
- 应用退出后未完成任务状态与现有行为一致。

### 分享服务

- Token 长度和随机性满足要求，数据库只保存哈希。
- 创建响应返回 URL，列表响应不返回 Token 或密码。
- 同一 Token 哈希不能重复。
- 密码使用慢哈希且错误密码不泄露存在性。
- 过期、禁用、删除和轮换立即生效。
- 访问计数只统计通过校验的访问，计数更新不阻塞下载主流程。
- 并发创建、删除、更新不会覆盖彼此修改。

### 公开 HTTP 行为

- 文件和目录分享都能访问。
- 分享目录不能越过分享根目录。
- 云端对象删除返回安全的 404/502。
- 密码解锁、错误密码、过期、禁用状态正确。
- 下载支持 GET、HEAD、Range、取消和视频跳转。
- 后端不泄露 139 临时 URL、Authorization、内部配置或数据库错误。
- 任意客户端 URL 不会形成 SSRF。
- 公开页在未初始化管理端路由时仍能正确处理自己的状态。

### 前端

- 管理端创建、复制、修改、禁用、删除和轮换分享。
- 公开分享页不加载 MainLayout 和管理数据。
- 文件夹面包屑、空状态、密码状态和错误状态。
- 图片、音频、视频预览及 Range 播放。
- 移动端无文本、按钮、表格和导航重叠。

## 16. 验收命令

仓库根目录：

```powershell
go test ./...
go test -race ./internal/139
go vet ./...
```

前端目录：

```powershell
pnpm install --frozen-lockfile
pnpm run lint
pnpm run build
pnpm exec prettier --check . --end-of-line crlf
```

额外执行：

```powershell
go list -m modernc.org/sqlite
```

确认最终依赖树中没有 `github.com/mattn/go-sqlite3`，并用临时配置路径完成一次实际启动、数据库创建、分享创建和公开下载联调。

## 17. 回滚方案

### 迁移失败

- 服务不启动。
- 保留 `transfers.json` 和迁移前备份。
- 删除失败创建的临时数据库或保留以便诊断，但不能覆盖旧 JSON。
- 修复问题后重新启动，依赖 migration marker 实现安全重试。

### SQLite 版本上线后发现问题

- 先停止服务并备份 `app.db`、`app.db-wal`、`app.db-shm`。
- 使用 SQLite 一致性备份导出或在服务停止后复制数据库。
- 回退程序版本前确认旧程序不读取已升级的数据库 schema；必要时提供显式导出工具或向下迁移。
- 不能简单把 `transfers.json.migrated` 改回 `transfers.json` 后启动旧版本，因为数据库中的新运行状态可能已变化。

### 分享功能回退

- 关闭分享路由和管理入口不影响本地、云端和上传任务。
- 保留 `shares` 表和数据，不删除用户创建的分享。
- 若仅回退公开 API，必须明确旧分享链接暂时不可访问，而不是误返回云端原始 URL。

## 18. 完成定义

只有满足以下条件才算改造完成：

1. 生产运行不再读写 `transfers.json`，历史任务已安全导入 SQLite。
2. 迁移可幂等、可回滚，损坏输入不会产生部分导入。
3. 所有 SQLite 访问均通过 `modernc.org/sqlite` 和 `database/sql`。
4. 上传任务现有行为和测试没有回归。
5. 分享记录由 SQLite 管理，Token/密码只保存哈希。
6. 分享页面能浏览、预览和代理下载 139 个人网盘内容。
7. 分享范围、过期、密码、禁用、删除和轮换都由后端强制执行。
8. 公开访问不会泄露 139 凭据、内部对象边界或临时下载地址。
9. 管理 API、公开 API、前端管理页和独立分享页均完成联调。
10. Go 测试、race、vet、前端 lint、build 和格式检查通过。
