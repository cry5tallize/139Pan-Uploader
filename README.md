# 139Pan Manager

一个自托管的 139 个人网盘管理工具。在浏览器里管理服务器上的文件，将文件或文件夹上传到 139 网盘，并查看实时进度。

- 浏览和管理已授权的本地目录及 139 个人网盘文件。
- 并发上传文件或文件夹，支持暂停、继续和取消任务。
- 为网盘文件或文件夹创建分享链接，可设置访问密码。

## 快速开始

在可执行文件所在目录运行对应平台的版本（amd64）：

```text
Windows PowerShell： .\139Pan-Manager.exe
Linux：              ./139Pan-Manager-linux-amd64
```

打开 [http://localhost:13005](http://localhost:13005)。首次使用时，按页面向导添加至少一个本地目录；139 网盘账号可稍后在设置里配置。

默认端口为 `13005`，配置保存在可执行文件旁的 `config.json`。可用 `--port` 和 `--config` 修改。管理端没有登录验证，请通过防火墙或反向代理限制访问，不要直接暴露到公网。

## 本地开发与打包

需要 Go 1.26、Node.js 和 pnpm。先在项目根目录启动后端：

```powershell
go run . --port 13005 --config ./config.json
```

再开一个终端，从项目根目录启动前端，访问 [http://localhost:3000](http://localhost:3000)：

```powershell
cd web
pnpm install --frozen-lockfile
pnpm run dev
```

如需打包，在项目根目录用 PowerShell 执行以下命令。前两条命令安装依赖并生成首次构建所需的类型声明；脚本将嵌入前端的 Windows 和 Linux 可执行文件放到 `release/`。

```powershell
pnpm --dir web install --frozen-lockfile
pnpm --dir web exec rsbuild build
.\build-windows.ps1 -SkipInstall -SkipUPX
```

接口参考：[后端 API](BACKEND_API.md)。
