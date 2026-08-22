<!--
  MainLayout：主应用框架。
  视觉记忆点：玻璃拟态侧边栏 + 渐变品牌标识 + 顶部容量环 + 底部传输抽屉。
  - 侧边导航可折叠；
  - 顶部状态栏：标题、云盘连接、容量、主题切换、刷新；
  - 内容区使用 fade-slide 过渡；
  - 底部传输抽屉在 hasActive 时高亮提示。
-->
<script setup lang="ts">
import { computed, onMounted, onBeforeUnmount, ref } from 'vue';
import { useRoute } from 'vue-router';
import {
  Folder as IconFolder,
  Cloudy as IconCloudy,
  Upload as IconUpload,
  Setting as IconSetting,
  Fold as IconFold,
  Expand as IconExpand,
  Sunny as IconSunny,
  Moon as IconMoon,
  Monitor as IconMonitor,
  Refresh as IconRefresh,
  UploadFilled as IconUploadFilled,
  Share as IconShare,
} from '@element-plus/icons-vue';

import { useBootstrapStore, useCloudStore, useTransfersStore } from '@/stores';
import { useTheme, type ThemeMode } from '@/composables/useTheme';
import { useTransfersSse } from '@/composables/useSSE';
import { toastError, toastSuccess } from '@/utils/ui';
import { formatBytes } from '@/utils/format';
import { ApiError } from '@/types';

import TransferDrawer from '@/components/transfers/TransferDrawer.vue';

const route = useRoute();
const bootstrap = useBootstrapStore();
const cloud = useCloudStore();
const transfers = useTransfersStore();
const { mode, isDark, setMode } = useTheme();

const collapsed = ref(false);

const navItems = [
  { name: 'local', label: '本地文件', icon: IconFolder },
  { name: 'cloud', label: '个人网盘', icon: IconCloudy },
  { name: 'transfers', label: '传输任务', icon: IconUpload },
  { name: 'settings', label: '设置', icon: IconSetting },
  { name: 'shares', label: '分享管理', icon: IconShare },
] as const;

const pageTitle = computed(
  () => (route.meta?.title as string) || '139Pan Manager',
);

const themeOptions: { value: ThemeMode; label: string; icon: unknown }[] = [
  { value: 'light', label: '浅色', icon: IconSunny },
  { value: 'dark', label: '深色', icon: IconMoon },
  { value: 'auto', label: '跟随系统', icon: IconMonitor },
];
const totalUploadSpeed = computed(() =>
  transfers.tasks.reduce((sum, task) => sum + (task.speed || 0), 0),
);

// SSE 生命周期：已初始化才连接
const sse = useTransfersSse({
  onTransfers: (items) => transfers.replaceAll(items),
  onError: () => {
    /* EventSource 自动重连；断线时静默，下次 onOpen 时由 transfers.load() 恢复 */
  },
  onOpen: () => {
    // 重连后主动恢复一次完整快照
    transfers.load().catch(() => {});
  },
});

let recoveryTimer: ReturnType<typeof setInterval> | null = null;

onMounted(async () => {
  if (bootstrap.initialized) {
    await initAppData();
  }
});

async function initAppData() {
  try {
    await Promise.all([
      cloud.loadStatus(),
      cloud.loadQuota(),
      transfers.load(),
    ]);
    sse.start();
    // 兜底：每 30 秒主动同步一次任务快照，防止 SSE 静默丢失
    recoveryTimer = setInterval(() => {
      transfers.load().catch(() => {});
    }, 30000);
  } catch (e) {
    toastError(e, '加载应用数据失败');
  }
}

onBeforeUnmount(() => {
  sse.stop();
  if (recoveryTimer) clearInterval(recoveryTimer);
});

async function handleRefresh() {
  try {
    await cloud.refresh();
    toastSuccess('已刷新云端状态');
  } catch (e) {
    toastError(e, '刷新失败');
  }
}

function handleThemeCommand(m: ThemeMode | string) {
  setMode(m as ThemeMode);
}

async function handleRetryBootstrap() {
  try {
    await bootstrap.load();
    if (bootstrap.initialized) {
      await initAppData();
      toastSuccess('已连接后端');
    }
  } catch (e) {
    if (e instanceof ApiError && e.status === 0) {
      ElMessage({
        type: 'error',
        message: '无法连接后端服务，请确认 Go 服务已启动',
        duration: 5000,
      });
    } else {
      toastError(e);
    }
  }
}

const backendUnreachable = computed(
  () => bootstrap.initialized === null && !bootstrap.loading,
);
</script>

<template>
  <div class="layout" :class="{ 'is-collapsed': collapsed }">
    <!-- 侧边栏 -->
    <aside class="sidebar">
      <div class="brand">
        <div class="brand-mark" aria-hidden="true">
          <span class="brand-mark-inner">139</span>
        </div>
        <div v-show="!collapsed" class="brand-text-wrap">
          <div class="brand-name brand-text">139Pan</div>
          <div class="brand-sub">Manager</div>
        </div>
      </div>

      <nav class="nav" aria-label="主导航">
        <RouterLink
          v-for="item in navItems"
          :key="item.name"
          :to="{ name: item.name }"
          class="nav-item"
          active-class="is-active"
          :title="item.label"
        >
          <el-icon class="nav-icon"><component :is="item.icon" /></el-icon>
          <span v-show="!collapsed" class="nav-label">{{ item.label }}</span>
          <span
            v-if="item.name === 'transfers' && transfers.hasActive"
            class="nav-badge"
            :title="`${transfers.activeTasks.length} 个任务进行中`"
          >
            {{ transfers.activeTasks.length }}
          </span>
        </RouterLink>
      </nav>

      <button
        type="button"
        class="collapse-btn"
        :aria-label="collapsed ? '展开侧边栏' : '折叠侧边栏'"
        :title="collapsed ? '展开' : '折叠'"
        @click="collapsed = !collapsed"
      >
        <el-icon><component :is="collapsed ? IconExpand : IconFold" /></el-icon>
      </button>
    </aside>

    <!-- 主区域 -->
    <div class="main">
      <!-- 顶部状态栏 -->
      <header class="topbar">
        <div class="topbar-left">
          <h1 class="page-title">{{ pageTitle }}</h1>
        </div>

        <div class="topbar-right">
          <!-- 云端连接状态 -->
          <div
            class="status-chip"
            :class="{
              'is-ok': cloud.connected === true,
              'is-down': cloud.connected === false,
              'is-loading': cloud.connected === null,
            }"
            :title="
              cloud.connected === null
                ? '正在检查 139 网盘状态'
                : cloud.connected
                  ? '139 网盘已连接'
                  : '139 网盘未连接'
            "
          >
            <span class="status-dot" />
            <span class="status-text">{{
              cloud.connected === null
                ? '检查中'
                : cloud.connected
                  ? '已连接'
                  : '未连接'
            }}</span>
          </div>

          <!-- 刷新 -->
          <button
            type="button"
            class="icon-btn"
            :disabled="cloud.refreshing"
            title="刷新云端状态"
            aria-label="刷新云端状态"
            @click="handleRefresh"
          >
            <el-icon :class="{ 'is-spin': cloud.refreshing }"
              ><IconRefresh
            /></el-icon>
          </button>

          <!-- 主题切换 -->
          <el-dropdown trigger="click" @command="handleThemeCommand">
            <button
              type="button"
              class="icon-btn"
              title="切换主题"
              aria-label="切换主题"
            >
              <el-icon
                ><component :is="isDark ? IconMoon : IconSunny"
              /></el-icon>
            </button>
            <template #dropdown>
              <el-dropdown-menu>
                <el-dropdown-item
                  v-for="opt in themeOptions"
                  :key="opt.value"
                  :command="opt.value"
                  :class="{ 'is-active-theme': mode === opt.value }"
                >
                  <el-icon class="dropdown-icon"
                    ><component :is="opt.icon"
                  /></el-icon>
                  <span>{{ opt.label }}</span>
                  <el-icon v-if="mode === opt.value" class="check-icon"
                    ><IconMonitor
                  /></el-icon>
                </el-dropdown-item>
              </el-dropdown-menu>
            </template>
          </el-dropdown>
        </div>
      </header>

      <!-- 内容区 -->
      <main class="content">
        <!-- 后端不可达兜底 -->
        <div v-if="backendUnreachable" class="unreachable-card glass-card">
          <div class="unreachable-icon">
            <el-icon :size="48"><IconCloudy /></el-icon>
          </div>
          <h2>无法连接后端服务</h2>
          <p>请确认 Go 服务已启动：</p>
          <code>go run . --port 13005 --config .\config.json</code>
          <div class="unreachable-actions">
            <el-button type="primary" round @click="handleRetryBootstrap"
              >重试连接</el-button
            >
          </div>
        </div>

        <RouterView v-else v-slot="{ Component }">
          <Transition name="fade-slide" mode="out-in">
            <component :is="Component" />
          </Transition>
        </RouterView>
      </main>

      <!-- 底部传输抽屉触发条 -->
      <button
        v-if="transfers.tasks.length > 0"
        type="button"
        class="transfer-trigger"
        :class="{ 'has-active': transfers.hasActive }"
        @click="transfers.drawerVisible = true"
      >
        <el-icon><IconUploadFilled /></el-icon>
        <span class="trigger-text">
          {{
            transfers.hasActive
              ? `${transfers.activeTasks.length} 个任务 · ${formatBytes(totalUploadSpeed)}/s`
              : `${transfers.tasks.length} 个任务`
          }}
        </span>
        <span v-if="transfers.hasActive" class="trigger-pulse" />
      </button>
    </div>

    <!-- 传输抽屉 -->
    <TransferDrawer v-model="transfers.drawerVisible" />
  </div>
</template>

<style lang="scss" scoped>
@use '@/styles/variables.scss' as *;

.layout {
  display: grid;
  grid-template-columns: #{$sidebar-width} 1fr;
  min-height: 100vh;
  transition: grid-template-columns #{$duration-base} #{$ease-out};

  &.is-collapsed {
    grid-template-columns: #{$sidebar-collapsed-width} 1fr;
  }
}

/* ===== 侧边栏 ===== */
.sidebar {
  position: sticky;
  top: 0;
  height: 100vh;
  display: flex;
  flex-direction: column;
  padding: 18px 14px;
  background: var(--surface-glass);
  backdrop-filter: saturate(160%) blur(20px);
  -webkit-backdrop-filter: saturate(160%) blur(20px);
  border-right: 1px solid var(--surface-glass-border);
  z-index: 20;
}

.brand {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 6px 6px 18px;
  border-bottom: 1px solid var(--border-1);
  margin-bottom: 14px;
}

.brand-mark {
  width: 40px;
  height: 40px;
  border-radius: 12px;
  background: var(--brand-gradient);
  display: grid;
  place-items: center;
  box-shadow: var(--brand-shadow);
  flex-shrink: 0;
  position: relative;
  overflow: hidden;

  &::before {
    content: '';
    position: absolute;
    inset: 0;
    background: radial-gradient(
      circle at 30% 20%,
      rgba(255, 255, 255, 0.5),
      transparent 50%
    );
    transition: background 600ms var(--ease-out);
  }

  &:hover::before {
    background: radial-gradient(
      circle at 70% 40%,
      rgba(255, 255, 255, 0.6),
      transparent 50%
    );
  }
}

.brand-mark-inner {
  position: relative;
  color: #fff;
  font-weight: 800;
  font-size: 14px;
  letter-spacing: -0.02em;
}

.brand-text-wrap {
  display: flex;
  flex-direction: column;
  line-height: 1.1;
}

.brand-name {
  font-size: 18px;
  font-weight: 800;
  letter-spacing: -0.02em;
}

.brand-sub {
  font-size: 11px;
  color: var(--text-3);
  letter-spacing: 0.18em;
  text-transform: uppercase;
}

.nav {
  display: flex;
  flex-direction: column;
  gap: 4px;
  flex: 1;
}

.nav-item {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 11px 14px;
  border-radius: 12px;
  color: var(--text-2);
  font-weight: 600;
  font-size: 14px;
  position: relative;
  transition: all #{$duration-fast} #{$ease-out};
  border: 1px solid transparent;

  &:hover {
    background: var(--surface-3);
    color: var(--text-1);
  }

  &.is-active {
    color: var(--brand-1);
    background: var(--brand-gradient-soft);
    border-color: var(--surface-glass-border);
  }

  &.is-active::before {
    content: '';
    position: absolute;
    left: -14px;
    top: 50%;
    transform: translateY(-50%);
    width: 4px;
    height: 24px;
    border-radius: 0 4px 4px 0;
    background: var(--brand-gradient);
    animation: nav-indicator-in 300ms var(--ease-out);
  }
}

@keyframes nav-indicator-in {
  from {
    transform: translateY(-50%) scaleY(0);
    opacity: 0;
  }
  to {
    transform: translateY(-50%) scaleY(1);
    opacity: 1;
  }
}

.nav-icon {
  font-size: 20px;
  flex-shrink: 0;
}

.nav-label {
  flex: 1;
}

.nav-badge {
  min-width: 20px;
  height: 20px;
  padding: 0 6px;
  border-radius: 10px;
  background: var(--brand-gradient);
  color: #fff;
  font-size: 11px;
  font-weight: 700;
  display: grid;
  place-items: center;
  box-shadow: var(--brand-shadow);
}

.collapse-btn {
  margin-top: auto;
  height: 40px;
  border: 1px solid var(--border-1);
  background: var(--surface-2);
  color: var(--text-2);
  border-radius: 10px;
  cursor: pointer;
  display: grid;
  place-items: center;
  transition: all #{$duration-fast} #{$ease-out};

  &:hover {
    color: var(--brand-1);
    border-color: var(--brand-1);
  }
}

/* ===== 主区域 ===== */
.main {
  display: flex;
  flex-direction: column;
  min-width: 0;
  min-height: 100vh;
}

.topbar {
  position: sticky;
  top: 0;
  z-index: 10;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  height: #{$topbar-height};
  padding: 0 24px;
  background: var(--surface-glass);
  backdrop-filter: saturate(160%) blur(16px);
  -webkit-backdrop-filter: saturate(160%) blur(16px);
  border-bottom: 1px solid var(--surface-glass-border);
}

.page-title {
  font-size: 18px;
  font-weight: 700;
  letter-spacing: -0.01em;
}

.topbar-right {
  display: flex;
  align-items: center;
  gap: 12px;
}

.status-chip {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 6px 12px;
  border-radius: 999px;
  font-size: 12px;
  font-weight: 600;
  border: 1px solid var(--border-1);
  background: var(--surface-2);

  &.is-ok {
    color: var(--success-1);
    border-color: rgba(16, 185, 129, 0.3);
    background: rgba(16, 185, 129, 0.08);
  }
  &.is-down {
    color: var(--danger-1);
    border-color: rgba(239, 68, 68, 0.3);
    background: rgba(239, 68, 68, 0.08);
  }
  &.is-loading {
    color: var(--warning-1);
    border-color: rgba(245, 158, 11, 0.3);
    background: rgba(245, 158, 11, 0.08);
  }
}

.status-dot {
  width: 8px;
  height: 8px;
  border-radius: 50%;
  background: currentColor;
}

.is-ok .status-dot {
  animation: pulse 2s var(--ease-out) infinite;
}

@keyframes pulse {
  0%,
  100% {
    box-shadow: 0 0 0 0 currentColor;
    opacity: 1;
  }
  50% {
    box-shadow: 0 0 0 5px transparent;
    opacity: 0.7;
  }
}

.icon-btn {
  width: 36px;
  height: 36px;
  border-radius: 10px;
  border: 1px solid var(--border-1);
  background: var(--surface-2);
  color: var(--text-2);
  cursor: pointer;
  display: grid;
  place-items: center;
  font-size: 18px;
  transition: all #{$duration-fast} #{$ease-out};

  &:hover:not(:disabled) {
    color: var(--brand-1);
    border-color: var(--brand-1);
    transform: translateY(-1px);
  }
  &:disabled {
    opacity: 0.5;
    cursor: not-allowed;
  }
}

.is-spin {
  animation: spin 1s linear infinite;
}

@keyframes spin {
  to {
    transform: rotate(360deg);
  }
}

.dropdown-icon {
  margin-right: 6px;
}

.check-icon {
  margin-left: auto;
  color: var(--brand-1);
}

:deep(.is-active-theme) {
  color: var(--brand-1);
  background: var(--brand-gradient-soft);
}

/* ===== 内容区 ===== */
.content {
  flex: 1;
  padding: 24px;
  min-width: 0;
}

.unreachable-card {
  max-width: 520px;
  margin: 80px auto;
  padding: 40px;
  border-radius: #{$radius-lg};
  text-align: center;

  h2 {
    margin: 16px 0 8px;
    font-size: 22px;
  }
  p {
    color: var(--text-2);
    margin: 0 0 12px;
  }
  code {
    display: inline-block;
    padding: 10px 16px;
    background: var(--surface-3);
    border: 1px solid var(--border-1);
    border-radius: 8px;
    font-family: var(--font-mono);
    font-size: 13px;
    color: var(--brand-1);
  }
}

.unreachable-icon {
  color: var(--brand-1);
}

.unreachable-actions {
  margin-top: 20px;
}

/* ===== 底部传输触发条 ===== */
.transfer-trigger {
  position: fixed;
  right: 24px;
  bottom: 24px;
  z-index: 50;
  display: inline-flex;
  align-items: center;
  gap: 8px;
  padding: 10px 18px;
  border-radius: 999px;
  border: 1px solid var(--surface-glass-border);
  background: var(--surface-glass);
  backdrop-filter: saturate(160%) blur(16px);
  -webkit-backdrop-filter: saturate(160%) blur(16px);
  color: var(--text-1);
  font-size: 13px;
  font-weight: 600;
  cursor: pointer;
  box-shadow: var(--shadow-pop);
  transition: all #{$duration-base} #{$ease-out};

  &:hover {
    transform: translateY(-2px);
    box-shadow: var(--shadow-float);
  }

  &.has-active {
    background: var(--brand-gradient);
    color: #fff;
    border-color: transparent;
    box-shadow: var(--brand-shadow);
  }
}

.trigger-pulse {
  width: 8px;
  height: 8px;
  border-radius: 50%;
  background: #fff;
  animation: pulse-white 1.4s ease-in-out infinite;
}

@keyframes pulse-white {
  0%,
  100% {
    opacity: 1;
    transform: scale(1);
  }
  50% {
    opacity: 0.4;
    transform: scale(0.7);
  }
}

/* ===== 响应式：移动端折叠侧边栏为顶部 ===== */
@media (max-width: 768px) {
  .layout,
  .layout.is-collapsed {
    grid-template-columns: 1fr;
  }

  .sidebar {
    position: fixed;
    bottom: 0;
    left: 0;
    right: 0;
    top: auto;
    height: auto;
    flex-direction: row;
    padding: 8px;
    border-right: none;
    border-top: 1px solid var(--surface-glass-border);
    z-index: 30;
  }

  .brand,
  .collapse-btn {
    display: none;
  }

  .nav {
    flex-direction: row;
    flex: 1;
    gap: 4px;
  }

  .nav-item {
    flex: 1;
    justify-content: center;
    padding: 8px;
  }

  .nav-item.is-active::before {
    display: none;
  }

  .content {
    padding: 16px;
    padding-bottom: 80px;
  }

  .topbar {
    padding: 0 16px;
  }

  .status-text {
    display: none;
  }

  .transfer-trigger {
    right: 16px;
    bottom: 80px;
  }
}

@media (max-width: 360px) {
  .nav-item {
    gap: 4px;
    padding: 8px 4px;
  }

  .nav-label {
    font-size: 10px;
  }
}
</style>
