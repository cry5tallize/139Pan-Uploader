# yun139

`yun139` 是一个基于 Resty v2 的中国移动云盘（139 云盘）Client。

它不依赖 OpenList 的 Driver、数据模型、配置、日志或流处理代码。HTTP 层统一使用 `github.com/go-resty/resty/v2`，结构化日志使用 Go 标准库 `log/slog`，可以单独用于登录、文件管理、分享访问和上传。

> 139 云盘接口并非稳定的公开 API。接口地址、请求头和响应结构可能由服务端调整，使用方需要自行承担兼容性风险。

> **TLS 安全警告：**按当前使用要求，默认 Resty Client 设置了 `tls.Config.InsecureSkipVerify = true`，会接受自签名、过期、域名不匹配或不可信 CA 签发的 HTTPS 证书。这便于特殊网络环境接入，但会降低中间人攻击防护。安全要求较高的部署应注入自定义 `RestyClient` 并恢复严格证书校验。

## 功能

| 能力 | `PersonalNew` | `Personal` | `Family` | `Group` | `Share` |
| --- | --- | --- | --- | --- | --- |
| 文件列表 | 支持 | 支持 | 支持 | 支持 | 使用分享接口 |
| 下载链接 | 支持 | 支持 | 支持 | 支持 | 支持 |
| 创建目录 | 支持 | 支持 | 支持 | 支持 | 不支持 |
| 移动 | 支持 | 支持 | 支持 | 支持 | 不支持 |
| 重命名 | 支持 | 支持 | 支持 | 支持 | 不支持 |
| 复制 | 支持 | 支持 | 支持 | 支持 | 不支持 |
| 删除到回收站 | 支持 | 支持 | 支持 | 支持 | 不支持 |
| 上传 | 新版分片/快传 | 旧流上传 | 新版或旧版 | 新版或旧版 | 不支持 |
| 视频预览 | 支持 | 不支持 | 不支持 | 不支持 | 支持分享预览 |
| 多分享合并 | - | - | - | - | 支持 |

同时支持：

- Authorization 初始化和刷新
- 邮箱密码登录流程
- personal、family、group 动态 API Host 发现
- 用户容量查询
- `context.Context` 取消
- 高性能 Resty Client、代理和 Transport 注入
- 标准库 `slog` 中文结构化日志
- 上传进度、分片重试和 SHA-256 快传
- 并发使用同一个 Client

## 引入

目录名是 `139`，Go 包名是 `yun139`：

```go
import yun139 "github.com/OpenListTeam/OpenList/v4/139"
```

当前包跟随 OpenList 主模块的 Go 版本，并依赖主模块声明的 Resty v2。

## 快速开始

### 使用已有 Authorization

```go
package main

import (
	"context"
	"fmt"
	"log"
	"time"

	yun139 "github.com/OpenListTeam/OpenList/v4/139"
)

func main() {
	client, err := yun139.New(yun139.Options{
		Credentials: yun139.Credentials{
			Authorization: "已有的 Authorization",
			UserDomainID:  "可选，用于查询容量",
		},
	})
	if err != nil {
		log.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	credentials, err := client.Initialize(ctx)
	if err != nil {
		log.Fatal(err)
	}
	defer client.Close()

	// Initialize 会解析账号、按需刷新 Token，并发现动态 API Host。
	fmt.Println("account:", credentials.Account)
	fmt.Printf("hosts: %+v\n", client.Hosts())

	items, err := client.ListAll(ctx, yun139.ListRequest{
		Space:    yun139.PersonalNew,
		ParentID: "/",
	})
	if err != nil {
		log.Fatal(err)
	}

	for _, item := range items {
		fmt.Printf("%s id=%s dir=%v size=%d\n", item.Name, item.ID, item.IsDir, item.Size)
	}
}
```

`Authorization` 应当作为不透明字符串保存和传入，不要依赖它的内部格式。

### 使用用户名和密码登录

密码登录同时需要来自 `mail.139.com` 的 Cookie，Cookie 中必须包含登录流程所需的 `RMKEY`。

```go
client, err := yun139.New(yun139.Options{
	Credentials: yun139.Credentials{
		Username:    "手机号或账号",
		Password:    "密码",
		MailCookies: "RMKEY=...; 其他 Cookie=...",
	},
})
if err != nil {
	return err
}

credentials, err := client.Initialize(ctx)
if err != nil {
	return err
}

// 调用方负责安全持久化更新后的字段。
saveCredentials(credentials)
```

登录过程会：

1. 登录 139 邮箱并获取 SID 和最新 Cookie。
2. 使用 `RMKEY` 交换 artifact。
3. 调用云盘第三方登录接口。
4. 更新 `Authorization`、`Account`、`UserDomainID` 和 `MailCookies`。
5. 查询 personal、family、group 动态 Host。

Client 不会把凭据写入磁盘，也不会输出包含密码、Cookie 或 Token 的日志。

## Client 初始化

### `New`

```go
client, err := yun139.New(yun139.Options{
	RestyClient: restyClient,
	Logger:      logger,
	Credentials: credentials,
	Hosts:       hosts,
	Endpoints:   endpoints,
})
```

`Options` 字段：

| 字段 | 用途 | 默认值 |
| --- | --- | --- |
| `RestyClient` | 自定义 Resty、代理、TLS 和 Transport | 内置高性能 Resty Client |
| `Logger` | 中文结构化日志输出 | `slog.Default()` |
| `Credentials` | Authorization 或密码登录信息 | 空，允许匿名分享访问 |
| `Hosts` | personal/family/group 动态 Host | 空，通常由 `Initialize` 获取 |
| `Endpoints` | 固定服务地址覆盖，主要用于测试或私有代理 | 官方服务地址 |
| `Now` | 注入当前时间 | `time.Now` |
| `Random` | 签名随机数和 AES IV 来源 | `crypto/rand.Reader` |
| `AutoRefreshInterval` | 后台检查 Token 的间隔 | 12 小时 |
| `DisableAutoRefresh` | 禁止 `Initialize` 启动后台刷新 | `false` |
| `OnCredentialsChanged` | 凭据变化后的异步通知，可用于持久化 | 空 |
| `OnRefreshError` | 后台刷新最终失败后的异步通知 | 空 |

`Now` 和 `Random` 主要用于确定性测试。生产环境一般不应覆盖。

### 默认 Resty 性能配置

未传入 `RestyClient` 时，Client 创建专用的 Resty 和 `http.Transport`：

| 参数 | 默认值 |
| --- | --- |
| HTTP/2 | 强制尝试启用 |
| 全局最大空闲连接 | 512 |
| 单 Host 最大空闲连接 | 128 |
| 单 Host 最大活动连接 | 不限制 |
| 空闲连接超时 | 120 秒 |
| TCP KeepAlive | 30 秒 |
| 建连超时 | 10 秒 |
| TLS 握手超时 | 10 秒 |
| 响应头超时 | 30 秒 |
| 读缓冲 | 64 KiB |
| 写缓冲 | 64 KiB |
| TLS 最低版本 | TLS 1.2 |
| TLS Session Cache | 128 项 |
| TLS 证书校验 | 默认跳过 |
| 代理 | `http.ProxyFromEnvironment` |

没有设置全局请求总超时，避免低带宽大文件上传被固定时间中止。调用方必须为操作传入带 Deadline 的 `context.Context`。

### 自定义 Resty Client 和代理

```go
proxyURL, _ := url.Parse("http://127.0.0.1:7890")

transport := &http.Transport{
	Proxy:               http.ProxyURL(proxyURL),
	ForceAttemptHTTP2:   true,
	MaxIdleConns:        512,
	MaxIdleConnsPerHost: 128,
	IdleConnTimeout:     120 * time.Second,
	ReadBufferSize:      64 << 10,
	WriteBufferSize:     64 << 10,
	TLSClientConfig: &tls.Config{
		MinVersion:         tls.VersionTLS12,
		InsecureSkipVerify: true,
	},
}

restyClient := resty.NewWithClient(&http.Client{Transport: transport}).
	SetContentLength(true)

client, err := yun139.New(yun139.Options{
	RestyClient: restyClient,
	Credentials: credentials,
})
```

Client 不会改写传入的 Resty 实例，而是复用其底层 `http.Client`，再包装成独立、干净的内部 Resty。调用方 Resty 上配置的全局 Header、Cookie、Query、Debug、Hook 和自动重试不会继承，避免 Authorization、Cookie 或预签名上传 URL 被调试器捕获，也避免非幂等操作发生隐式重复请求。

底层 `http.Client` 的 Transport、代理、TLS、Jar 和 Timeout 会被复用。自定义 Transport 必然能够观察实际请求，调用方必须确保它不会记录或外发敏感 Header 和 URL。

密码登录需要禁止自动跳转时，会进一步复制底层 `http.Client` 并创建临时 Resty，不会改变调用方 Resty 的跳转策略。

自定义 Resty 时，默认的高性能参数和跳过证书校验不会自动应用，全部由调用方负责。

### slog 中文日志

默认使用 `slog.Default()`。默认 Handler 通常输出 Info 及以上级别；排查协议问题时建议启用 Debug：

```go
logger := slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{
	Level:     slog.LevelDebug,
	AddSource: true,
}))

client, err := yun139.New(yun139.Options{
	Logger:      logger,
	Credentials: credentials,
})
```

埋点覆盖：

- 初始化、登录三阶段、Token 检查/刷新、密码回退和自动刷新生命周期
- 路由发现及各空间操作调度
- HTTP/加密/分享请求开始、成功、失败、状态码和耗时
- 分页进度、分享解析和容量查询
- 文件哈希、上传任务、秒传、分片批次、单分片、重试、URL 续签和 complete

常用结构化字段包括 `组件`、`操作`、`空间`、`主机`、`路径`、`状态码`、`业务码`、`耗时`、`分片号` 和 `重试次数`。

日志不会记录密码、Mail Cookie、Authorization、请求签名、AES 明文/密文、完整请求/响应正文、分享密码或预签名上传 URL。需要完全关闭日志时可注入写入 `io.Discard` 的 Handler。

### `Initialize`

```go
credentials, err := client.Initialize(ctx)
```

行为：

- 没有 Authorization 时，尝试通过用户名、密码和邮箱 Cookie 登录。
- Authorization 已过期时，有密码登录信息则重新登录，否则返回 `ErrInvalidCredentials`。
- Authorization 距过期不足 15 天时尝试刷新。
- 刷新失败且存在密码登录信息时，回退到密码登录。
- 鉴权成功后调用 `DiscoverRoutes`。
- 初始化全部成功后启动后台 Token 刷新任务。

返回值是 Client 当前最新的 `Credentials`。调用方应在成功后安全持久化它。

### 手动登录、刷新和发现路由

```go
credentials, err := client.Login(ctx)
credentials, err = client.Refresh(ctx)
hosts, err := client.DiscoverRoutes(ctx)
```

- `Login` 强制执行密码登录。
- `Refresh` 只执行 Token 检查/刷新，不会自动回退到密码登录。
- `DiscoverRoutes` 更新 Client 内部动态 Host。
- `client.Credentials()` 返回当前凭据副本。
- `client.Hosts()` 返回当前动态 Host 副本。

### 自动刷新生命周期

`Initialize` 成功后默认启动一个后台任务，每 12 小时调用一次刷新检查：

```go
client, err := yun139.New(yun139.Options{
	Credentials: credentials,
	OnCredentialsChanged: func(updated yun139.Credentials) {
		// 回调是异步执行的，应尽快、安全地持久化最新凭据。
		saveCredentials(updated)
	},
	OnRefreshError: func(err error) {
		log.Printf("yun139 token refresh failed: %v", err)
	},
})
if err != nil {
	return err
}

if _, err := client.Initialize(ctx); err != nil {
	return err
}
defer client.Close()
```

定时任务复用 `Refresh` 的过期判断。Token 距过期超过 15 天时只检查本地过期时间，不产生刷新请求；进入 15 天窗口后才请求刷新接口。

后台刷新失败且 Client 中存在 `Username`、`Password` 和 `MailCookies` 时，会像原 139 Driver 一样回退到完整密码登录。只有刷新和密码登录都失败时才触发 `OnRefreshError`。

生命周期方法：

```go
err := client.StartAutoRefresh() // 幂等，不会重复启动 ticker
client.StopAutoRefresh()        // 停止后仍可再次启动
err = client.Close()            // 永久关闭后台任务，幂等
```

- `DisableAutoRefresh: true` 时，`Initialize` 和 `StartAutoRefresh` 都不会启动任务。
- `AutoRefreshInterval <= 0` 使用默认值 12 小时。
- `Close` 后再次调用 `StartAutoRefresh` 返回 `ErrClientClosed`。
- `Close` 只管理 Client 自己的刷新任务，不会关闭调用方传入的 Resty 或底层 Transport。
- 回调异步执行，可能在 `Close` 返回后完成；回调实现应支持并发并根据需要自行串行化持久化操作。
- 凭据通知带内部版本保护，较旧的待执行通知不会覆盖更新的凭据通知。

## 空间类型

所有文件操作都通过 `Space` 指明目标空间：

```go
yun139.PersonalNew // 新版个人云，推荐
yun139.Personal    // 旧版个人云
yun139.Family      // 家庭云
yun139.Group       // 共享群
yun139.Share       // 分享标识，分享应使用专用方法
```

`Family` 和 `Group` 的大多数操作必须同时提供 `CloudID`。

## 文件和目录

### `Item`

列表返回的统一对象：

```go
type Item struct {
	ID           string
	Name         string
	Size         int64
	IsDir        bool
	CreatedAt    time.Time
	UpdatedAt    time.Time
	Path         string
	ThumbnailURL string
	Digest       string
}
```

字段说明：

| 字段 | 说明 |
| --- | --- |
| `ID` | 服务端文件或目录 ID |
| `Name` | 文件名或目录名 |
| `Size` | 字节数，目录通常为 0 |
| `IsDir` | 是否为目录 |
| `CreatedAt` | 创建时间；接口未返回时为零值 |
| `UpdatedAt` | 更新时间；接口未返回时为零值 |
| `Path` | 服务端路径信息，family/group 后续操作通常需要原样传回 |
| `ThumbnailURL` | 缩略图 URL，可能为空 |
| `Digest` | 服务端摘要，旧个人云通常是 MD5，可能为空 |

不要根据名称重新构造 family/group 的 `Path`。移动、重命名、复制、删除和下载时，应优先使用列表返回的 `ID` 与 `Path` 创建 `ObjectRef`。

```go
func ref(item yun139.Item) yun139.ObjectRef {
	return yun139.ObjectRef{
		ID:    item.ID,
		Path:  item.Path,
		IsDir: item.IsDir,
	}
}
```

## 列表

### 自动获取全部分页

```go
items, err := client.ListAll(ctx, yun139.ListRequest{
	Space:    yun139.PersonalNew,
	ParentID: "/",
	PageSize: 100,
})
```

`ListAll` 自动处理不同空间的游标、页码或起始序号。服务端返回空页，或者分页状态不再前进时，Client 会停止或返回错误，避免无限循环。

### 手动分页

```go
result, err := client.List(ctx, yun139.ListRequest{
	Space:      yun139.PersonalNew,
	ParentID:   "/",
	PageSize:   100,
	PageCursor: cursor,
})
if err != nil {
	return err
}

for _, item := range result.Items {
	// 使用 item
}

if !result.Complete {
	cursor = result.NextPageCursor
}
```

`ListResult`：

| 字段 | 说明 |
| --- | --- |
| `Items` | 当前页对象 |
| `Path` | 当前目录的服务端路径，主要用于 family/group |
| `NextPageCursor` | `PersonalNew` 的下一页游标 |
| `NextPageNumber` | `Family` 的下一页页码 |
| `NextStart` | `Personal`、`Group` 的下一页起始序号 |
| `Complete` | 是否已经完成分页 |

### 各空间列表参数

新版个人云：

```go
items, err := client.ListAll(ctx, yun139.ListRequest{
	Space:      yun139.PersonalNew,
	ParentID:   "/", // 子目录使用目录 Item.ID
	LargeThumb: true,
})
```

旧版个人云：

```go
items, err := client.ListAll(ctx, yun139.ListRequest{
	Space:    yun139.Personal,
	ParentID: "root",
})
```

家庭云需要先解析根路径：

```go
providerRoot, err := client.FamilyRoot(ctx, cloudID)
if err != nil {
	return err
}

items, err := client.ListAll(ctx, yun139.ListRequest{
	Space:        yun139.Family,
	CloudID:      cloudID,
	ParentID:     providerRoot,
	ProviderRoot: providerRoot,
})
```

`FamilyRoot` 返回去掉 `root:/` 前缀的服务端根路径。查询该根目录时同时设置 `ParentID` 和 `ProviderRoot`，Client 会按家庭云接口要求发送空 `catalogID`。

共享群：

```go
items, err := client.ListAll(ctx, yun139.ListRequest{
	Space:      yun139.Group,
	CloudID:    cloudID,
	ParentID:   rootID,
	ParentPath: rootID,
})
```

共享群列表请求中的路径按 `path.Join(ParentPath, ParentID)` 生成。兼容现有 139 共享群协议时，`ParentPath` 通常使用共享群根 ID，`ParentID` 使用待列出的目录 ID。服务端返回的 `Item.Path` 仍应原样保留，用于下载、重命名、移动、复制和删除。

## 下载和预览

### 下载链接

```go
downloadURL, err := client.DownloadURL(ctx, yun139.LinkRequest{
	Space: yun139.PersonalNew,
	Object: yun139.ObjectRef{
		ID: file.ID,
	},
})
```

`Link` 是 `DownloadURL` 的别名：

```go
downloadURL, err := client.Link(ctx, request)
```

Family 和 Group 必须提供 `CloudID`，并把列表返回的 `Path` 放入 `ObjectRef`：

```go
downloadURL, err := client.DownloadURL(ctx, yun139.LinkRequest{
	Space:   yun139.Family,
	CloudID: cloudID,
	Object:  ref(file),
})
```

返回字符串是临时下载 URL。有效期和访问限制由 139 服务端决定。

### 新个人云视频预览

```go
raw, err := client.VideoPreview(ctx, yun139.LinkRequest{
	Space:  yun139.PersonalNew,
	Object: yun139.ObjectRef{ID: video.ID},
})
if err != nil {
	return err
}

// 返回值是服务端 data 字段，调用方按实际响应结构解析。
var previewInfo map[string]any
err = json.Unmarshal(raw, &previewInfo)
```

返回类型是 `json.RawMessage`，因为预览响应可能随服务端版本变化。

## 创建、移动、重命名、复制和删除

这些方法成功时返回 `nil`，失败时返回错误。

### 创建目录

```go
err := client.CreateFolder(ctx, yun139.MutationRequest{
	Space:  yun139.PersonalNew,
	Target: yun139.ObjectRef{ID: parent.ID, Path: parent.Path, IsDir: true},
	Name:   "新目录",
})
```

`Target` 是父目录。Family/Group 还需要设置 `CloudID`。

### 移动

```go
err := client.Move(ctx, yun139.MutationRequest{
	Space:   yun139.Group,
	CloudID: cloudID,
	Source:  ref(source),
	Target:  ref(destinationDirectory),
})
```

### 重命名

```go
err := client.Rename(ctx, yun139.MutationRequest{
	Space:   yun139.Family,
	CloudID: cloudID,
	Source:  ref(source),
	Name:    "新名称.ext",
})
```

### 复制

```go
err := client.Copy(ctx, yun139.MutationRequest{
	Space:   yun139.Personal,
	Source:  ref(source),
	Target:  ref(destinationDirectory),
})
```

Family/Group 的复制需要 `Credentials.UserDomainID`。密码登录会自动获取；已有 Authorization 的使用方需要自行提供该字段。

### 删除到回收站

```go
err := client.Trash(ctx, yun139.MutationRequest{
	Space:   yun139.Group,
	CloudID: cloudID,
	Source:  ref(source),
})
```

`Remove` 是 `Trash` 的别名。它执行云盘接口对应的删除/回收站操作，不保证立即物理删除数据。

## 分享链接

分享列表和预览允许使用匿名 Client，无需调用 `Initialize`：

```go
client, err := yun139.New(yun139.Options{})
```

### 解析分享配置

```go
refs, err := yun139.ParseShareRefs(`
link-id-1
link-id-2#提取密码
link-id-3,link-id-4#password
`)
```

支持逗号、分号和换行分隔。格式为 `linkID#password`。返回：

```go
type ShareRef struct {
	LinkID   string
	Password string
	NodeID   string // 根目录默认为 "root"
}
```

密码只保存在 `ShareRef` 中，不会编码进 `Item.ID`。

### 列出一个分享

```go
items, err := client.ListShare(ctx, refs[0])
for _, item := range items {
	fmt.Println(item.Name, item.Ref.NodeID)
}
```

返回 `[]ShareItem`。`ShareItem` 内嵌普通 `Item`，并携带访问子目录或文件所需的 `Ref`。

列出子目录：

```go
children, err := client.ListShare(ctx, directory.Ref)
```

### 合并多个分享

```go
items, err := client.ListShares(ctx, refs)
```

返回 `[]MergedShareItem`：

```go
type MergedShareItem struct {
	Item
	Refs []ShareRef
}
```

同名目录会合并，并在 `Refs` 中保留所有来源。与现有行为一致，同名文件或文件/目录冲突保留先出现的对象，不进行内容合并。

也可以直接按路径解析：

```go
item, err := client.ResolveSharePath(ctx, refs, "/电影/示例.mp4")
if errors.Is(err, yun139.ErrNotFound) {
	// 路径不存在
}
```

### 获取分享预览

```go
previewURL, err := client.ShareLink(ctx, yun139.LinkRequest{
	LinkID:   file.Ref.LinkID,
	Password: file.Ref.Password,
	Object:   yun139.ObjectRef{ID: file.Ref.NodeID},
	Preview:  true,
})
```

匿名 Client 可以获取服务端允许的预览链接。

### 获取分享下载链接

```go
downloadURL, err := client.ShareLink(ctx, yun139.LinkRequest{
	LinkID:   file.Ref.LinkID,
	Password: file.Ref.Password,
	Object:   yun139.ObjectRef{ID: file.Ref.NodeID},
})
```

直接下载通常需要有效账号和 Authorization。匿名调用时，如果服务端只返回预览 URL，Client 会回退返回预览 URL；两者都不可用时返回 `ErrInvalidCredentials` 或 API 错误。

## 上传

### 上传源接口

上传源必须支持随机读取，以便计算 SHA-256、切分分片和重试：

```go
type UploadSource interface {
	io.ReaderAt
	Size() int64
}
```

`*os.File` 已实现 `io.ReaderAt`，可以简单包装：

```go
type FileSource struct {
	*os.File
	size int64
}

func OpenFileSource(name string) (*FileSource, error) {
	file, err := os.Open(name)
	if err != nil {
		return nil, err
	}
	info, err := file.Stat()
	if err != nil {
		file.Close()
		return nil, err
	}
	return &FileSource{File: file, size: info.Size()}, nil
}

func (source *FileSource) Size() int64 {
	return source.size
}
```

上传期间，源内容和大小必须保持不变。

分片 PUT/POST 仍由隔离的 Resty 执行，但发送前通过 PreRequestHook 注入原始流式请求，不调用 Resty 的 `SetBody(io.Reader)`，因此不会把 100/512 MiB 分片预读进内存。每次重试都会重新创建对应的 `io.SectionReader`。

### 新个人云上传

```go
source, err := OpenFileSource("video.mp4")
if err != nil {
	return err
}
defer source.Close()

result, err := client.Upload(ctx, yun139.UploadRequest{
	Space:  yun139.PersonalNew,
	Parent: yun139.ObjectRef{ID: parent.ID, Path: parent.Path, IsDir: true},
	Name:   "video.mp4",
	Source: source,
	Progress: func(completed, total int64) {
		fmt.Printf("uploaded %d/%d\n", completed, total)
	},
})
```

如果没有提供 `SHA256`，Client 会在上传前完整读取一次源文件并计算摘要。已经计算过时可以传入 64 位十六进制摘要：

```go
SHA256: "已计算的十六进制 SHA-256",
```

### Family/Group 上传

Family 和 Group 默认使用新版分片/快传接口：

```go
result, err := client.Upload(ctx, yun139.UploadRequest{
	Space:   yun139.Family,
	CloudID: cloudID,
	Parent:  ref(parent),
	Name:    sourceName,
	Source:  source,
})
```

切换到旧流上传：

```go
result, err := client.Upload(ctx, yun139.UploadRequest{
	Space:        yun139.Group,
	CloudID:      cloudID,
	RootID:       groupRootID,
	Parent:       ref(parent),
	Name:         sourceName,
	Source:       source,
	UseOldStream: true,
	ReportSize:   true,
})
```

旧共享群上传到根目录时需要 `RootID`。当 `Parent.ID == RootID`，Client 会按接口要求使用路径 `0`。

### 旧个人云上传

`Personal` 始终使用旧流上传：

```go
result, err := client.Upload(ctx, yun139.UploadRequest{
	Space:      yun139.Personal,
	Parent:     ref(parent),
	Name:       sourceName,
	Source:     source,
	ReportSize: true,
})
```

`ReportSize` 控制是否在创建旧上传任务时报告真实文件大小。为 `false` 时报告 0，但实际上传仍按 `Source.Size()` 分片。

### 分片大小

```go
PartSize: 32 << 20 // 32 MiB
```

`PartSize == 0` 时自动选择：

- 文件不超过 30 GiB：100 MiB
- 文件超过 30 GiB：512 MiB

### 分片 URL 获取策略

139 返回的是有有效期的预签名上传 URL。为了避免慢带宽机器在轮到后续分片前 URL 已经过期，Client 默认只即时获取当前 1 个分片的 URL：

```go
URLBatchSize: 0 // 默认值，等价于 1
```

流程为：

1. 创建上传任务时只提交第 1 个 `partInfo`，取得第 1 个 URL。
2. 上传第 1 个分片。
3. 使用 `fileId`、`uploadId` 和第 2 个分片的 `partInfo` 调用 `getUploadUrl`。
4. 上传第 2 个分片并继续按需获取，直到完成。

`getUploadUrl` 续签一个分片的依据是：

- 创建任务返回的 `fileId`
- 创建任务返回的 `uploadId`
- 原分片的 `partNumber`
- 原分片的 `partSize`
- 原分片的 `partOffset`

因此 URL 过期并不需要重新切片，也不需要重新计算 SHA-256；只要上传任务本身仍有效，就可以为同一个分片重新取得 URL。

吞吐较高且希望减少控制请求时，可以把预取批次调大，最大为 100：

```go
URLBatchSize: 10
```

批次越大，HTTP 控制请求越少，但后面 URL 的等待时间越长。低带宽或上传速度不稳定的机器建议保持默认值 1。

如果分片 PUT 返回 HTTP 401、403，或者 HTTP 400 响应明确包含过期/签名错误，Client 会使用 `fileId + uploadId + partInfo` 为该分片重新申请 URL，然后从该分片起点重新上传。每个分片最多续签 2 次。

如果上传单个分片本身就可能超过 URL 的约 2 小时有效期，应减小 `PartSize`，保证一个分片可以在有效期内完成。例如：

```go
PartSize: 32 << 20 // 将单分片调整为 32 MiB
```

如果失效的是整个 `uploadId` 而不是分片 URL，`getUploadUrl` 也会失败，此时当前上传返回错误，调用方需要重新调用 `Upload` 创建新任务。

上传分片遇到网络错误、HTTP 408、429 或 5xx 时最多尝试 3 次，退避时间为 1 秒、2 秒。其他 4xx 和明确的服务端业务错误不会重试。

### 上传返回值

```go
type UploadResult struct {
	FileID       string
	UploadID     string
	FileName     string
	Exist        bool
	RapidUpload  bool
	BytesWritten int64
}
```

| 字段 | 说明 |
| --- | --- |
| `FileID` | 服务端文件 ID，接口未返回时可能为空 |
| `UploadID` | 新版上传任务 ID；旧上传通常为空 |
| `FileName` | 服务端最终文件名，可能因同名冲突而变化 |
| `Exist` | 服务端确认同内容对象已经存在，无需上传 |
| `RapidUpload` | 服务端完成快传，无需发送文件分片 |
| `BytesWritten` | 本次实际成功传输的字节数 |

快传或 `Exist == true` 时，`BytesWritten` 通常为 0，这不表示上传失败。应以 `err == nil` 以及 `Exist`、`RapidUpload` 判断结果。

Client 会验证服务端返回的分片 URL 是否完整且无重复。所有分片成功之前不会发送 complete 请求。

旧上传中，如果空文件仍被服务端标记为需要传输，当前返回 `ErrUnsupported`，避免发送无效的 Range。

## 容量查询

```go
quota, err := client.Quota(ctx)
if err != nil {
	return err
}

fmt.Println("total:", quota.TotalBytes)
fmt.Println("used:", quota.UsedBytes)
```

不传空间时按个人云查询。家庭云必须显式传入 `Family`，以便发送 139 接口要求的 `x-SvcType: 2`：

```go
quota, err := client.Quota(ctx, yun139.Family)
```

其他个人云或共享群可以省略空间，或显式传入对应的 `Space`。`GetQuota` 支持相同的可选空间参数。

`GetQuota` 是 `Quota` 的别名。

容量查询要求 `Credentials.UserDomainID` 非空。返回值单位是字节：

```go
type Quota struct {
	TotalBytes int64
	UsedBytes  int64
}
```

## 错误处理

固定错误：

```go
yun139.ErrInvalidCredentials // 缺少、过期或无效凭据
yun139.ErrUnsupported        // 当前空间或操作不支持
yun139.ErrNotFound           // 分享路径不存在
yun139.ErrClientClosed       // Client 已关闭，不能重启后台刷新
```

使用 `errors.Is`：

```go
if errors.Is(err, yun139.ErrInvalidCredentials) {
	// 重新登录或更新凭据
}
```

HTTP 或 139 业务错误使用 `*APIError`：

```go
var apiErr *yun139.APIError
if errors.As(err, &apiErr) {
	fmt.Println("operation:", apiErr.Operation)
	fmt.Println("http status:", apiErr.StatusCode)
	fmt.Println("provider code:", apiErr.Code)
	fmt.Println("message:", apiErr.Message)
}
```

字段含义：

| 字段 | 说明 |
| --- | --- |
| `Operation` | 失败的 Client 操作 |
| `StatusCode` | HTTP 状态码；非 HTTP 错误时为 0 |
| `Code` | 139 返回的业务错误码 |
| `Message` | 服务端消息或 Client 生成的安全描述 |

所有错误都可以直接向上返回。错误内容不会主动包含密码、完整 Authorization、Cookie 或解密后的认证响应。

## Context 和并发

所有网络方法都接收 `context.Context`：

```go
ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
defer cancel()

result, err := client.Upload(ctx, request)
```

取消 Context 会终止控制请求、分片上传、重试等待和本地 SHA-256 计算。

Client 内部凭据、Host 和随机源访问有并发保护，可以并发发起多个操作。调用方仍需保证：

- 自定义 Resty/Transport 支持并发。
- 同一个 `UploadSource` 不被其他代码同时修改。
- `Progress` 回调自身支持调用方需要的并发模型。

## Endpoints

默认固定地址：

```go
yun139.Endpoints{
	Legacy:  "https://yun.139.com",
	User:    "https://user-njs.yun.139.com",
	Adapter: "https://group.yun.139.com/hcy/mutual/adapter",
	Share:   "https://share-kd-njs.yun.139.com/yun-share",
}
```

一般不需要覆盖。`Endpoints` 主要用于测试、抓包代理或兼容服务。它和 `Hosts` 的区别是：

- `Hosts` 是账号相关的动态 personal/family/group 路由，通常由 `DiscoverRoutes` 获取。
- `Endpoints` 是旧编排、用户、适配器和分享服务的固定入口。

传入部分字段时，空字段会自动补充默认值。

## 凭据持久化建议

Client 只在内存中更新凭据。建议在以下调用成功后保存返回值：

```go
credentials, err := client.Initialize(ctx)
credentials, err := client.Login(ctx)
credentials, err := client.Refresh(ctx)
```

至少安全保存：

- `Authorization`
- `Account`
- `UserDomainID`
- `MailCookies`（使用密码登录时）

不要记录或明文输出 `Password`、`Authorization` 和 `MailCookies`。默认后台任务每 12 小时检查一次，Token 距过期超过 15 天时不会产生刷新请求。关闭自动刷新后，长期运行的调用方需要自行定时执行 `Refresh`。

## 测试

```bash
go test ./139
go test -race ./139
go vet ./139
```

检查包依赖：

```bash
go list -deps -f '{{if not .Standard}}{{.ImportPath}}{{end}}' ./139
```

输出会包含 `github.com/OpenListTeam/OpenList/v4/139`、Resty v2 及 Resty 的传递依赖，不应包含 OpenList 的 Driver、`internal/*` 或其他项目业务包。

现有测试使用本地 HTTP fixture 验证签名、加密、鉴权、分页、分享、新版上传、快传、旧流上传、取消和分片完整性，不会使用真实账号访问线上 139 服务。

## 当前限制

- 139 接口属于服务端内部协议，可能随时变化。
- Client 提供后台刷新，但不负责凭据落盘；调用方应使用 `OnCredentialsChanged` 持久化。
- 默认跳过 TLS 证书校验；安全敏感环境应注入启用严格校验的 Resty Client。
- Client 不负责本地缓存、限速、下载代理或文件系统抽象。
- 上传不实现调用方自己的“覆盖同名文件”策略；应检查 `UploadResult.FileName`。
- `VideoPreview` 返回原始 JSON，需要调用方按实际结构解析。
- 旧流上传要求服务端支持对应接口；需要传输的空文件当前不支持。
- 自动化测试不等于真实账号联调，生产接入前应使用测试账号验证目标空间。
