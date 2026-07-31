# 139Pan Manager 前端开发概览

## 完成内容

基于 `BACKEND_API.md` 完整实现了 Vue 3 前端应用，覆盖后端所有 API 端点。

### 技术栈

- **框架**：Vue 3.5 + TypeScript + Vue Router 5
- **UI**：Element Plus 2.14（按需自动导入）+ @element-plus/icons-vue
- **状态**：Pinia 4
- **构建**：Rsbuild 2.1 + @rsbuild/plugin-sass
- **样式**：SCSS + CSS 变量主题系统
- **字体**：Plus Jakarta Sans + Noto Sans SC + JetBrains Mono（Google Fonts，加载失败回退系统字体）

### 目录结构

```
web/src/
├── api/            axios 客户端 + 各 API 模块（bootstrap/settings/filesystem/local/cloud/transfers）
├── types/          TypeScript 类型定义（与 BACKEND_API.md 对应）
├── stores/         Pinia stores（bootstrap/settings/cloud/transfers）
├── composables/    useTheme（暗黑模式跟随系统）、useSSE（传输事件流）
├── layouts/        MainLayout（侧边栏 + 顶部状态栏 + 底部传输抽屉）
├── views/          SetupView/LocalView/CloudView/TransfersView/SettingsView
├── components/
│   ├── common/     AppIcon、DirPicker（后端目录浏览器）
│   ├── files/      FileTable、FileBreadcrumb、CloudDirPicker、types
│   └── transfers/  TransferDrawer、TransferTaskCard
├── styles/         theme.scss（CSS 变量双主题）、global.scss、transitions.scss、variables.scss
├── utils/          format（字节/日期/路径）、ui（ElMessage/ElMessageBox 封装）、task-status
└── router/         路由 + 守卫（根据 bootstrap/status 自动跳转 /setup）
```

### 关键设计

1. **暗黑模式自动跟随系统**：`useTheme` composable 监听 `prefers-color-scheme`，通过在 `<html>` 添加 `dark` class 触发 Element Plus 暗黑模式与自定义 CSS 变量。用户也可手动选择 light/dark/auto，持久化到 localStorage。在应用挂载前同步应用，避免首屏闪烁。

2. **视觉记忆点**：
   - 玻璃拟态侧边栏 + 渐变品牌标识（139 logo）
   - 顶部容量环 + 连接状态脉冲点
   - 初始化向导的自定义步骤指示器（渐变填充）
   - 文件表格按类别着色的图标（图片粉、视频紫、音频橙、文档蓝、压缩包绿、代码青）
   - 底部浮动传输触发条（有任务时渐变高亮 + 脉冲动画）

3. **背景氛围**：浅色用奶白渐变 + 品牌色径向光晕；暗黑用午夜蓝渐变 + 多层径向光晕。绝不用纯白/纯灰平铺。

4. **revision 冲突处理**：settings store 的 `mutate` 辅助函数在收到 409 CONFLICT 时自动重新 GET /settings 后重试一次。

5. **SSE 实时传输**：`useTransfersSse` 连接 /api/v1/events，transfers 事件整体替换任务列表（避免重建布局）。断线重连后主动 GET /transfers 恢复快照，并有 30 秒兜底轮询。

6. **移动优先**：侧边栏在移动端转为底部 Tab Bar；文件表格转为卡片视图；栅格全部可塌缩为单列。

7. **无障碍**：文本对比度 ≥ 4.5:1；所有交互元素可见焦点态；语义化 HTML；尊重 `prefers-reduced-motion`。

### 已实现的页面

| 路由 | 页面 | 功能 |
|------|------|------|
| `/setup` | 初始化向导 | 5 步：欢迎说明 → 本地目录（DirPicker）→ 上传并发 → 139 凭据 → 提交 bootstrap |
| `/local` | 本地文件浏览器 | 根目录切换、面包屑、表格、新建/重命名/删除/上传到网盘 |
| `/cloud` | 139 网盘浏览器 | 容量卡片、面包屑、表格、新建/重命名/移入回收站/下载 |
| `/transfers` | 传输任务 | 统计卡片、任务列表、取消、清除已结束 |
| `/settings` | 设置 | 三 Tab：本地目录管理、上传并发、139 账号（含凭据更新） |

### 验证结果

- `pnpm run lint`：0 errors, 0 warnings（31 文件）
- `pnpm run build`：成功，总产物 755.9 kB（gzip 240.5 kB）
- `pnpm exec prettier --write`：全部格式化通过

### 联调说明

前端 dev server 运行在 `http://localhost:3000`，通过 rsbuild 代理将 `/api` 转发到 `http://127.0.0.1:13005`。完整体验需同时启动后端：

```powershell
go run . --port 13005 --config .\config.json
```

首次使用时配置文件不存在，前端会自动跳转 `/setup` 引导初始化。
