<!--
  SettingsView：设置页面。
  三个 Tab：
    1. 本地目录：列表 + 添加（DirPicker）+ 编辑名称/权限 + 删除授权
    2. 上传设置：maxConcurrentFiles 步进器 + 当前运行/排队数
    3. 139 账号：账号、连接、Token、容量 + 更新鉴权 + 手动刷新
  含 revision 冲突自动重载重试（在 settings store 中处理）。
-->
<script setup lang="ts">
import { ref, computed, onMounted, watch } from 'vue';
import {
  Plus,
  Refresh,
  Lock,
  Key,
  Delete,
  Edit,
  Check,
  Close,
  Folder as IconFolder,
  Upload,
  Cloudy,
  Connection,
  DataLine,
} from '@element-plus/icons-vue';
import {
  useSettingsStore,
  useCloudStore,
  useTransfersStore,
  emptyCredentials,
} from '@/stores';
import type { LocalRoot, RootMode, Yun139CredentialsInput } from '@/types';
import { formatBytes } from '@/utils/format';
import {
  toastError,
  toastSuccess,
  promptText,
  confirmDangerous,
} from '@/utils/ui';
import DirPicker from '@/components/common/DirPicker.vue';

const settings = useSettingsStore();
const cloud = useCloudStore();
const transfers = useTransfersStore();

const activeTab = ref<'roots' | 'upload' | 'account'>('roots');

onMounted(async () => {
  if (!settings.settings) {
    try {
      await settings.load();
    } catch (e) {
      toastError(e, '加载设置失败');
    }
  }
  await cloud.loadStatus();
  await cloud.loadQuota();
});

// ===== 本地目录 =====
const dirPickerVisible = ref(false);

async function onPickPath(path: string) {
  const seg =
    path
      .replace(/[\\/]+$/, '')
      .split(/[\\/]/)
      .pop() || path;
  try {
    await settings.addRoot(seg, path, 'read-write');
    toastSuccess('已添加目录');
  } catch (e) {
    toastError(e, '添加失败');
  }
}

async function editName(root: LocalRoot) {
  const name = await promptText('修改目录名称', {
    defaultValue: root.name,
    placeholder: '显示名称',
    confirmText: '保存',
    validator: (v) => !!v.trim() || '名称不能为空',
  });
  if (!name) return;
  try {
    await settings.editRoot(root.id, name.trim(), root.path, root.mode);
    toastSuccess('已保存');
  } catch (e) {
    toastError(e, '保存失败');
  }
}

async function changeMode(root: LocalRoot, mode: RootMode) {
  try {
    await settings.editRoot(root.id, root.name, root.path, mode);
    toastSuccess(mode === 'read-write' ? '已切换为可读写' : '已切换为只读');
  } catch (e) {
    toastError(e, '切换失败');
  }
}

function handleModeChange(
  root: LocalRoot,
  mode: string | number | boolean | undefined,
) {
  if (mode === 'read-write' || mode === 'read-only') {
    void changeMode(root, mode);
  }
}

async function removeRoot(root: LocalRoot) {
  const msg = `确定移除目录 "${root.name}" 的授权？\n\n此操作不会删除磁盘上的真实文件，仅取消应用对该目录的访问。`;
  if (!(await confirmDangerous(msg, '移除授权'))) return;
  try {
    await settings.deleteRoot(root.id);
    toastSuccess('已移除');
  } catch (e) {
    toastError(e, '移除失败');
  }
}

// ===== 上传设置 =====
const localMaxConcurrent = ref(2);

watch(
  () => settings.maxConcurrentFiles,
  (v) => {
    localMaxConcurrent.value = v;
  },
  { immediate: true },
);

let saveTimer: ReturnType<typeof setTimeout> | null = null;

function scheduleSaveUpload() {
  if (saveTimer) clearTimeout(saveTimer);
  saveTimer = setTimeout(async () => {
    if (localMaxConcurrent.value === settings.maxConcurrentFiles) return;
    try {
      await settings.saveUploadConcurrency(localMaxConcurrent.value);
      toastSuccess(`已设置为 ${localMaxConcurrent.value} 并发`);
    } catch (e) {
      toastError(e, '保存失败');
      localMaxConcurrent.value = settings.maxConcurrentFiles;
    }
  }, 600);
}

const runningCount = computed(() =>
  transfers.tasks
    .filter((t) => t.status === 'uploading')
    .reduce((sum, t) => sum + t.currentFiles.length, 0),
);
const queuedCount = computed(() =>
  transfers.tasks
    .filter((t) => t.status === 'queued' || t.status === 'scanning')
    .reduce(
      (sum, t) =>
        sum + Math.max(0, t.totalFiles - t.completedFiles - t.failedFiles),
      0,
    ),
);

// ===== 139 账号 =====
const credDialogVisible = ref(false);
const credForm = ref<Yun139CredentialsInput>(emptyCredentials());
const credAuthMode = ref<'token' | 'password'>('token');
const savingCreds = ref(false);

function openCredDialog() {
  credForm.value = emptyCredentials();
  credAuthMode.value = 'token';
  credDialogVisible.value = true;
}

async function saveCredentials() {
  savingCreds.value = true;
  try {
    await settings.saveYun139Credentials(credForm.value);
    toastSuccess('凭据已更新');
    credDialogVisible.value = false;
    await cloud.loadStatus();
    await cloud.loadQuota();
  } catch (e) {
    toastError(e, '更新失败，原凭据保留');
  } finally {
    savingCreds.value = false;
  }
}

async function handleRefreshCloud() {
  try {
    await cloud.refresh();
    toastSuccess('已刷新');
  } catch (e) {
    toastError(e, '刷新失败');
  }
}

const yun = computed(() => settings.yun139);
</script>

<template>
  <div class="settings-view">
    <el-tabs v-model="activeTab" class="settings-tabs">
      <!-- ===== 本地目录 ===== -->
      <el-tab-pane label="本地目录" name="roots">
        <div class="pane">
          <div class="pane-head">
            <div>
              <h2 class="pane-title">本地目录</h2>
              <p class="pane-desc">
                应用仅能访问此处授权的目录。移除授权不会删除真实文件。
              </p>
            </div>
            <el-button type="primary" round @click="dirPickerVisible = true">
              <el-icon><Plus /></el-icon>
              <span>添加目录</span>
            </el-button>
          </div>

          <div v-if="!settings.localRoots.length" class="empty-pane glass-card">
            <EmptyState
              icon="folder"
              icon-size="48"
              title="暂无本地目录"
              description="点击上方按钮添加需要管理的目录"
            />
          </div>

          <div v-else class="root-list">
            <div
              v-for="r in settings.localRoots"
              :key="r.id"
              class="root-item glass-card"
              :class="{ 'is-unavailable': !r.available }"
            >
              <div class="root-item-icon" :class="r.mode">
                <el-icon :size="22"><IconFolder /></el-icon>
              </div>
              <div class="root-item-main">
                <div class="root-item-name-row">
                  <span class="root-item-name">{{ r.name }}</span>
                  <span v-if="!r.available" class="root-item-badge is-down"
                    >不可用</span
                  >
                  <span class="root-item-badge" :class="r.mode">{{
                    r.mode === 'read-write' ? '可读写' : '只读'
                  }}</span>
                </div>
                <div class="root-item-path" :title="r.path">{{ r.path }}</div>
                <div class="root-item-id">ID: {{ r.id }}</div>
              </div>
              <div class="root-item-actions">
                <el-radio-group
                  :model-value="r.mode"
                  size="small"
                  :disabled="!r.available"
                  @change="handleModeChange(r, $event)"
                >
                  <el-radio-button value="read-write">读写</el-radio-button>
                  <el-radio-button value="read-only">只读</el-radio-button>
                </el-radio-group>
                <el-tooltip content="编辑名称" placement="top">
                  <el-button size="small" circle @click="editName(r)">
                    <el-icon><Edit /></el-icon>
                  </el-button>
                </el-tooltip>
                <el-tooltip content="移除授权" placement="top">
                  <el-button
                    size="small"
                    type="danger"
                    plain
                    circle
                    @click="removeRoot(r)"
                  >
                    <el-icon><Delete /></el-icon>
                  </el-button>
                </el-tooltip>
              </div>
            </div>
          </div>
        </div>
      </el-tab-pane>

      <!-- ===== 上传设置 ===== -->
      <el-tab-pane label="上传设置" name="upload">
        <div class="pane">
          <div class="pane-head">
            <div>
              <h2 class="pane-title">上传设置</h2>
              <p class="pane-desc">
                同时上传的文件数，范围 1-8。修改后立即生效。
              </p>
            </div>
          </div>

          <div class="upload-card glass-card">
            <div class="upload-display">
              <span class="upload-num brand-text">{{
                localMaxConcurrent
              }}</span>
              <span class="upload-unit">个文件同时上传</span>
            </div>
            <el-slider
              v-model="localMaxConcurrent"
              :min="1"
              :max="8"
              :step="1"
              :marks="{ 1: '1', 2: '2', 4: '4', 8: '8' }"
              show-stops
              @change="scheduleSaveUpload"
            />
            <div class="upload-presets">
              <el-button
                v-for="n in [1, 2, 4, 8]"
                :key="n"
                size="small"
                :type="localMaxConcurrent === n ? 'primary' : 'default'"
                round
                @click="
                  localMaxConcurrent = n;
                  scheduleSaveUpload();
                "
              >
                {{ n }}
              </el-button>
            </div>
          </div>

          <div class="runtime-stats">
            <div class="rt-stat glass-card">
              <el-icon class="rt-icon is-brand"><Upload /></el-icon>
              <div>
                <div class="rt-num">{{ runningCount }}</div>
                <div class="rt-label">当前上传中</div>
              </div>
            </div>
            <div class="rt-stat glass-card">
              <el-icon class="rt-icon is-muted"><Connection /></el-icon>
              <div>
                <div class="rt-num">{{ queuedCount }}</div>
                <div class="rt-label">排队等待</div>
              </div>
            </div>
          </div>
        </div>
      </el-tab-pane>

      <!-- ===== 139 账号 ===== -->
      <el-tab-pane label="139 账号" name="account">
        <div class="pane">
          <div class="pane-head">
            <div>
              <h2 class="pane-title">139 账号</h2>
              <p class="pane-desc">
                查看连接状态与凭据配置。敏感字段不会回显原文。
              </p>
            </div>
            <div class="account-head-actions">
              <el-button
                :loading="cloud.refreshing"
                :disabled="!yun?.configured"
                round
                @click="handleRefreshCloud"
              >
                <el-icon><Refresh /></el-icon>
                <span>刷新</span>
              </el-button>
              <el-button type="primary" round @click="openCredDialog">
                <el-icon><Key /></el-icon>
                <span>{{ yun?.configured ? '更新凭据' : '配置凭据' }}</span>
              </el-button>
            </div>
          </div>

          <div class="account-grid">
            <!-- 账号信息 -->
            <div class="info-card glass-card">
              <div class="info-card-head">
                <el-icon class="info-head-icon"><Cloudy /></el-icon>
                <span>账号信息</span>
              </div>
              <div class="info-row">
                <span class="info-label">账号</span>
                <span class="info-value">{{ yun?.account || '—' }}</span>
              </div>
              <div class="info-row">
                <span class="info-label">连接状态</span>
                <span class="info-value">
                  <span
                    class="status-dot"
                    :class="cloud.connected ? 'is-ok' : 'is-down'"
                  />
                  {{ cloud.connected ? '已连接' : '未连接' }}
                </span>
              </div>
              <div class="info-row">
                <span class="info-label">Token</span>
                <span class="info-value">
                  <el-icon
                    v-if="yun?.authorizationConfigured"
                    class="cfg-icon is-ok"
                    ><Check
                  /></el-icon>
                  <el-icon v-else class="cfg-icon is-down"><Close /></el-icon>
                  {{ yun?.authorizationConfigured ? '已配置' : '未配置' }}
                </span>
              </div>
              <div class="info-row">
                <span class="info-label">密码登录</span>
                <span class="info-value">
                  <el-icon
                    v-if="yun?.passwordLoginConfigured"
                    class="cfg-icon is-ok"
                    ><Check
                  /></el-icon>
                  <el-icon v-else class="cfg-icon is-muted"><Close /></el-icon>
                  {{ yun?.passwordLoginConfigured ? '已配置' : '未配置' }}
                </span>
              </div>
            </div>

            <!-- 容量 -->
            <div class="info-card glass-card">
              <div class="info-card-head">
                <el-icon class="info-head-icon"><DataLine /></el-icon>
                <span>网盘容量</span>
              </div>
              <div class="quota-block">
                <div class="quota-display">
                  <span class="quota-used">{{
                    formatBytes(cloud.quota?.usedBytes ?? 0)
                  }}</span>
                  <span class="quota-total"
                    >/ {{ formatBytes(cloud.quota?.totalBytes ?? 0) }}</span
                  >
                </div>
                <el-progress
                  :percentage="Math.round(cloud.usedPercent)"
                  :stroke-width="10"
                  :color="
                    cloud.usedPercent > 90
                      ? 'var(--danger-1)'
                      : 'var(--brand-1)'
                  "
                  striped
                  striped-flow
                />
              </div>
            </div>
          </div>

          <!-- 安全提示 -->
          <div class="security-notice glass-card">
            <el-icon class="sn-icon"><Lock /></el-icon>
            <div>
              <div class="sn-title">配置文件安全提示</div>
              <div class="sn-desc">
                凭据以明文形式保存在 config.json
                中。请勿共享该文件，并注意本机访问权限。
                后端响应不会返回密码、完整 Authorization 或 Cookie 原文。
              </div>
            </div>
          </div>
        </div>
      </el-tab-pane>
    </el-tabs>

    <!-- 目录选择器 -->
    <DirPicker v-model="dirPickerVisible" @select="onPickPath" />

    <!-- 凭据更新对话框 -->
    <el-dialog
      v-model="credDialogVisible"
      title="更新 139 凭据"
      width="520"
      align-center
      :close-on-click-modal="false"
    >
      <div class="cred-dialog">
        <p class="cred-warn">
          <el-icon><Lock /></el-icon>
          验证失败时保留原凭据；验证成功后新凭据将原子写入配置。
        </p>
        <el-radio-group v-model="credAuthMode" class="auth-mode-switch">
          <el-radio-button value="token">Authorization Token</el-radio-button>
          <el-radio-button value="password"
            >账号密码 + Mail Cookie</el-radio-button
          >
        </el-radio-group>

        <div v-if="credAuthMode === 'token'" class="cred-fields">
          <el-input
            v-model="credForm.authorization"
            type="textarea"
            :rows="4"
            placeholder="粘贴 Authorization 值"
          />
        </div>
        <div v-else class="cred-fields">
          <el-input v-model="credForm.username" placeholder="139 邮箱或手机号">
            <template #prefix
              ><el-icon><Key /></el-icon
            ></template>
          </el-input>
          <el-input
            v-model="credForm.password"
            type="password"
            show-password
            placeholder="密码"
          >
            <template #prefix
              ><el-icon><Lock /></el-icon
            ></template>
          </el-input>
          <el-input
            v-model="credForm.mailCookies"
            type="textarea"
            :rows="3"
            placeholder="Mail Cookie（包含 RMKEY）"
          />
        </div>
      </div>

      <template #footer>
        <el-button @click="credDialogVisible = false">取消</el-button>
        <el-button
          type="primary"
          :loading="savingCreds"
          @click="saveCredentials"
        >
          <el-icon><Check /></el-icon>
          <span>验证并保存</span>
        </el-button>
      </template>
    </el-dialog>
  </div>
</template>

<style lang="scss" scoped>
@use '@/styles/variables.scss' as *;

.settings-view {
  max-width: 1100px;
  margin: 0 auto;
}

:deep(.settings-tabs) {
  .el-tabs__header {
    margin-bottom: 20px;
  }
  .el-tabs__nav-wrap::after {
    background: var(--border-1);
    height: 1px;
  }
  .el-tabs__item {
    font-size: 15px;
    font-weight: 600;
    color: var(--text-2);
    &.is-active {
      color: var(--brand-1);
    }
  }
  .el-tabs__active-bar {
    background: var(--brand-gradient);
    height: 3px;
    border-radius: 2px;
  }
}

.pane {
  display: flex;
  flex-direction: column;
  gap: 16px;
  animation: pane-reveal 320ms var(--ease-out);
}

@keyframes pane-reveal {
  from {
    opacity: 0;
    transform: translateY(8px);
  }
  to {
    opacity: 1;
    transform: translateY(0);
  }
}

.pane-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 16px;
  flex-wrap: wrap;
}

.pane-title {
  font-size: 18px;
  font-weight: 700;
  margin: 0 0 4px;
}

.pane-desc {
  font-size: 13px;
  color: var(--text-2);
  margin: 0;
  max-width: 520px;
}

.account-head-actions {
  display: flex;
  gap: 8px;
}

.empty-pane {
  border-radius: #{$radius-md};
  overflow: hidden;
}

.root-list {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.root-item {
  display: flex;
  align-items: center;
  gap: 14px;
  padding: 14px 18px;
  border-radius: #{$radius-md};

  &.is-unavailable {
    opacity: 0.6;
  }
}

.root-item-icon {
  width: 44px;
  height: 44px;
  border-radius: 12px;
  display: grid;
  place-items: center;
  flex-shrink: 0;

  &.read-write {
    background: rgba(16, 185, 129, 0.12);
    color: var(--success-1);
  }
  &.read-only {
    background: rgba(245, 158, 11, 0.12);
    color: var(--warning-1);
  }
}

.root-item-main {
  flex: 1;
  min-width: 0;
}

.root-item-name-row {
  display: flex;
  align-items: center;
  gap: 8px;
}

.root-item-name {
  font-weight: 700;
  color: var(--text-1);
  font-size: 14px;
}

.root-item-badge {
  font-size: 10px;
  padding: 2px 8px;
  border-radius: 4px;
  font-weight: 600;

  &.read-write {
    color: var(--success-1);
    background: rgba(16, 185, 129, 0.12);
  }
  &.read-only {
    color: var(--warning-1);
    background: rgba(245, 158, 11, 0.12);
  }
  &.is-down {
    color: var(--danger-1);
    background: rgba(239, 68, 68, 0.12);
  }
}

.root-item-path {
  font-size: 12px;
  color: var(--text-2);
  font-family: var(--font-mono);
  margin-top: 4px;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.root-item-id {
  font-size: 11px;
  color: var(--text-3);
  font-family: var(--font-mono);
  margin-top: 2px;
}

.root-item-actions {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-shrink: 0;
}

/* 上传设置 */
.upload-card {
  padding: 24px;
  border-radius: #{$radius-md};
}

.upload-display {
  text-align: center;
  margin-bottom: 20px;
}

.upload-num {
  font-size: 56px;
  font-weight: 800;
  line-height: 1;
}

.upload-unit {
  display: block;
  font-size: 13px;
  color: var(--text-3);
  margin-top: 6px;
}

.upload-presets {
  display: flex;
  justify-content: center;
  gap: 8px;
  margin-top: 16px;
}

.runtime-stats {
  display: grid;
  grid-template-columns: repeat(2, 1fr);
  gap: 12px;
}

.rt-stat {
  display: flex;
  align-items: center;
  gap: 14px;
  padding: 16px 18px;
  border-radius: #{$radius-md};
}

.rt-icon {
  font-size: 24px;
  &.is-brand {
    color: var(--brand-1);
  }
  &.is-muted {
    color: var(--text-3);
  }
}

.rt-num {
  font-size: 24px;
  font-weight: 800;
  color: var(--text-1);
  line-height: 1;
}

.rt-label {
  font-size: 12px;
  color: var(--text-3);
  margin-top: 4px;
}

/* 账号 */
.account-grid {
  display: grid;
  grid-template-columns: repeat(2, 1fr);
  gap: 12px;
}

.info-card {
  padding: 18px 20px;
  border-radius: #{$radius-md};
}

.info-card-head {
  display: flex;
  align-items: center;
  gap: 8px;
  font-weight: 700;
  color: var(--text-1);
  font-size: 14px;
  margin-bottom: 12px;
  padding-bottom: 10px;
  border-bottom: 1px solid var(--border-1);
}

.info-head-icon {
  color: var(--brand-1);
}

.info-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 8px 0;
  border-bottom: 1px dashed var(--border-1);

  &:last-child {
    border-bottom: none;
  }
}

.info-label {
  font-size: 13px;
  color: var(--text-3);
}

.info-value {
  font-size: 13px;
  font-weight: 600;
  color: var(--text-1);
  display: inline-flex;
  align-items: center;
  gap: 6px;
}

.status-dot {
  width: 8px;
  height: 8px;
  border-radius: 50%;

  &.is-ok {
    background: var(--success-1);
    box-shadow: 0 0 0 3px rgba(16, 185, 129, 0.2);
  }
  &.is-down {
    background: var(--danger-1);
    box-shadow: 0 0 0 3px rgba(239, 68, 68, 0.2);
  }
}

.cfg-icon {
  &.is-ok {
    color: var(--success-1);
  }
  &.is-down {
    color: var(--danger-1);
  }
  &.is-muted {
    color: var(--text-3);
  }
}

.quota-block {
  margin-top: 4px;
}

.quota-display {
  margin-bottom: 10px;
}

.quota-used {
  font-size: 22px;
  font-weight: 800;
  color: var(--text-1);
}

.quota-total {
  font-size: 13px;
  color: var(--text-3);
  margin-left: 6px;
}

.security-notice {
  display: flex;
  gap: 12px;
  padding: 16px 18px;
  border-radius: #{$radius-md};
  border-left: 3px solid var(--warning-1);
}

.sn-icon {
  color: var(--warning-1);
  font-size: 20px;
  flex-shrink: 0;
  margin-top: 2px;
}

.sn-title {
  font-weight: 700;
  color: var(--text-1);
  font-size: 14px;
  margin-bottom: 4px;
}

.sn-desc {
  font-size: 12px;
  color: var(--text-2);
  line-height: 1.6;
}

/* 凭据对话框 */
.cred-dialog {
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.cred-warn {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 12px;
  color: var(--text-3);
  background: var(--surface-3);
  padding: 10px 12px;
  border-radius: 8px;
  margin: 0;
}

.auth-mode-switch {
  align-self: flex-start;
}

.cred-fields {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

@media (max-width: 768px) {
  .account-grid {
    grid-template-columns: 1fr;
  }
  .runtime-stats {
    grid-template-columns: 1fr;
  }
  .root-item {
    flex-direction: column;
    align-items: stretch;
  }
  .root-item-actions {
    justify-content: flex-end;
  }
}
</style>
