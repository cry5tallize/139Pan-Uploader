<!--
  CloudView：139 个人网盘浏览器。
  - 顶部容量卡片；
  - 面包屑 + 表格 + cursor 分页加载更多；
  - 新建目录 / 重命名 / 移入回收站 / 下载。
-->
<script setup lang="ts">
import { ref, computed, onMounted, watch } from 'vue';
import { Plus, Refresh, Cloudy, DataLine, Share } from '@element-plus/icons-vue';
import { useCloudStore } from '@/stores';
import {
  listCloudEntries,
  CLOUD_ROOT_ID,
  cloudRef,
  createCloudFolder,
  renameCloudEntry,
  deleteCloudEntries,
  fetchCloudDownloadUrl,
} from '@/api/cloud';
import { createShare } from '@/api/shares';
import type { CloudEntry, CloudEntryListResponse } from '@/types';
import { formatBytes } from '@/utils/format';
import {
  toastError,
  toastSuccess,
  promptText,
  confirmAction,
} from '@/utils/ui';
import FileTable from '@/components/files/FileTable.vue';
import FileBreadcrumb from '@/components/files/FileBreadcrumb.vue';
import VideoPlayerDialog from '@/components/media/VideoPlayerDialog.vue';
import type { FileRow, FileBreadcrumbItem } from '@/components/files/types';

const cloud = useCloudStore();

interface Crumb {
  name: string;
  id: string;
}

const currentId = ref<string>(CLOUD_ROOT_ID);
const breadcrumbs = ref<Crumb[]>([{ name: '个人网盘', id: CLOUD_ROOT_ID }]);
const entries = ref<CloudEntry[]>([]);
const loading = ref(false);
const loadError = ref('');
const locationReady = ref(false);
const nextCursor = ref<string>('');
const complete = ref(false);

const selectedKeys = ref<string[]>([]);
const videoVisible = ref(false);
const videoEntryId = ref('');
const videoTitle = ref('');
const videoUrl = ref('');
const videoLoading = ref(false);
const videoError = ref('');
let listRequestId = 0;
let videoRequestId = 0;

const writable = computed(
  () => cloud.connected === true && locationReady.value,
);

// 分享只需要云端列表已经成功加载，不要求连接状态接口先返回 true。
// 这样用户在设置页刚连接 139 后，不会因为旧的 connected 状态阻塞入口。
const shareReady = computed(() => locationReady.value);

const rows = computed<FileRow[]>(() =>
  entries.value.map((e) => ({
    key: e.id,
    name: e.name,
    isDir: e.isDir,
    size: e.size,
    modifiedAt: e.updatedAt,
    writable: true,
    raw: e,
  })),
);

const breadcrumbItems = computed<FileBreadcrumbItem[]>(() =>
  breadcrumbs.value.map((b) => ({ name: b.name, key: b.id })),
);

onMounted(() => {
  void loadEntries(true, true);
});

async function loadEntries(reset = false, clear = false) {
  const requestId = ++listRequestId;
  const parentId = currentId.value;
  const cursor = reset ? undefined : nextCursor.value;

  loading.value = true;
  loadError.value = '';
  if (reset) {
    nextCursor.value = '';
    complete.value = false;
    selectedKeys.value = [];
    locationReady.value = false;
  }
  if (clear) {
    entries.value = [];
  }
  try {
    const res: CloudEntryListResponse = await listCloudEntries({
      parentId,
      cursor,
      pageSize: 100,
    });
    if (requestId !== listRequestId || currentId.value !== parentId) return;
    entries.value = reset
      ? (res.items ?? [])
      : [...entries.value, ...(res.items ?? [])];
    nextCursor.value = res.nextCursor ?? '';
    complete.value = !!res.complete || !nextCursor.value;
    locationReady.value = true;
  } catch (e) {
    if (requestId === listRequestId && currentId.value === parentId) {
      loadError.value = e instanceof Error ? e.message : '加载网盘失败';
      toastError(e, '加载网盘失败');
    }
  } finally {
    if (requestId === listRequestId) loading.value = false;
  }
}

function openDir(row: FileRow) {
  if (!row.isDir) return;
  const e = row.raw as CloudEntry;
  currentId.value = e.id;
  breadcrumbs.value.push({ name: e.name, id: e.id });
  void loadEntries(true, true);
}

async function playVideo(row: FileRow) {
  const requestId = ++videoRequestId;
  const entry = row.raw as CloudEntry;
  videoEntryId.value = entry.id;
  videoTitle.value = row.name;
  videoUrl.value = '';
  videoError.value = '';
  videoLoading.value = true;
  videoVisible.value = true;
  try {
    const result = await fetchCloudDownloadUrl(entry.id);
    if (requestId !== videoRequestId) return;
    if (!result?.url) throw new Error('未获取到播放地址');
    videoUrl.value = result.url;
  } catch (error) {
    if (requestId !== videoRequestId) return;
    videoError.value =
      error instanceof Error ? error.message : '获取播放地址失败';
  } finally {
    if (requestId === videoRequestId) videoLoading.value = false;
  }
}

function retryVideo() {
  const row = rows.value.find((item) => item.key === videoEntryId.value);
  if (row) void playVideo(row);
}

watch(videoVisible, (visible) => {
  if (!visible) videoRequestId += 1;
});

function jumpTo(key: string) {
  const idx = breadcrumbs.value.findIndex((b) => b.id === key);
  if (idx < 0) return;
  breadcrumbs.value = breadcrumbs.value.slice(0, idx + 1);
  currentId.value = breadcrumbs.value[idx].id;
  void loadEntries(true, true);
}

// ===== 操作 =====
async function handleNewFolder() {
  const parentId = currentId.value;
  const name = await promptText('新建云端文件夹', {
    placeholder: '文件夹名称',
    confirmText: '创建',
    validator: (v) => {
      const t = v.trim();
      if (!t) return '名称不能为空';
      if (/[\\/:*?"<>|]/.test(t)) return '名称包含非法字符';
      return true;
    },
  });
  if (!name) return;
  try {
    await createCloudFolder({
      parent: cloudRef(parentId, true),
      name: name.trim(),
    });
    toastSuccess('已创建');
    if (currentId.value === parentId) void loadEntries(true);
  } catch (e) {
    toastError(e, '创建失败');
  }
}

async function handleRename(row: FileRow) {
  const original = row.name;
  const parentId = currentId.value;
  const source = row.raw as CloudEntry;
  const name = await promptText('重命名', {
    defaultValue: original,
    placeholder: '新名称',
    confirmText: '重命名',
    validator: (v) => {
      const t = v.trim();
      if (!t) return '名称不能为空';
      if (/[\\/:*?"<>|]/.test(t)) return '名称包含非法字符';
      if (t === original) return '名称与原相同';
      return true;
    },
  });
  if (!name) return;
  try {
    await renameCloudEntry({
      source: cloudRef(source.id, source.isDir),
      name: name.trim(),
    });
    toastSuccess('已重命名');
    if (currentId.value === parentId) void loadEntries(true);
  } catch (err) {
    toastError(err, '重命名失败');
  }
}

async function handleDelete(rows: FileRow[]) {
  const parentId = currentId.value;
  const items = rows.map((r) => {
    const entry = r.raw as CloudEntry;
    return cloudRef(entry.id, entry.isDir);
  });
  const names = rows.map((r) => r.name);
  const msg =
    rows.length === 1
      ? `确定将 "${rows[0].name}" 移入 139 回收站？\n\n可在 139 网盘回收站恢复。`
      : `确定将以下 ${rows.length} 项移入 139 回收站？\n\n${names.slice(0, 5).join('\n')}${names.length > 5 ? `\n…还有 ${names.length - 5} 项` : ''}\n\n可在 139 网盘回收站恢复。`;
  // 回收站可恢复，用 confirmAction 而非 confirmDangerous
  if (!(await confirmAction(msg, '移入回收站', { confirmText: '移入回收站' })))
    return;
  try {
    await deleteCloudEntries({
      items,
    });
    toastSuccess(`已移入回收站 ${rows.length} 项`);
    selectedKeys.value = [];
    if (currentId.value === parentId) void loadEntries(true);
  } catch (e) {
    toastError(e, '删除失败');
  }
}

async function handleDownload(row: FileRow) {
  if (row.isDir) {
    toastError(new Error('暂不支持下载文件夹'), '无法下载');
    return;
  }
  const downloadWindow = window.open('', '_blank');
  if (!downloadWindow) {
    toastError(
      new Error('浏览器阻止了下载窗口，请允许本站打开新窗口'),
      '下载失败',
    );
    return;
  }
  downloadWindow.opener = null;

  try {
    const e = row.raw as CloudEntry;
    const res = await fetchCloudDownloadUrl(e.id);
    if (!res?.url) {
      downloadWindow.close();
      toastError(new Error('未获取到下载地址'), '下载失败');
      return;
    }
    downloadWindow.location.replace(res.url);
    toastSuccess('已打开下载链接');
  } catch (err) {
    downloadWindow.close();
    toastError(err, '获取下载链接失败');
  }
}

async function handleCreateShare() {
  if (selectedKeys.value.length !== 1) {
    toastError(new Error('请选择一个文件或文件夹'), '无法创建分享');
    return;
  }
  const entry = entries.value.find((item) => item.id === selectedKeys.value[0]);
  if (!entry) return;
  try {
    const result = await createShare({
      title: entry.name,
      object: cloudRef(entry.id, entry.isDir),
    });
    await navigator.clipboard.writeText(`${window.location.origin}${result.url}`);
    toastSuccess('分享已创建，链接已复制；可在分享管理中设置密码和有效期');
    selectedKeys.value = [];
  } catch (error) {
    toastError(error, '创建分享失败');
  }
}

async function handleReconnect() {
  try {
    await cloud.refresh();
    if (cloud.connected) {
      toastSuccess('已重新连接 139 网盘');
      await loadEntries(true, true);
    }
  } catch (e) {
    toastError(e, '刷新连接失败');
  }
}

const quotaPercent = computed(() => Math.round(cloud.usedPercent));
</script>

<template>
  <div class="cloud-view">
    <!-- 容量卡片 -->
    <div class="quota-card glass-card">
      <div class="quota-icon-wrap">
        <el-icon :size="24"><DataLine /></el-icon>
      </div>
      <div class="quota-body">
        <div class="quota-title">个人网盘</div>
        <div v-if="cloud.quota" class="quota-numbers">
          <span class="quota-used">{{
            formatBytes(cloud.quota?.usedBytes ?? 0)
          }}</span>
          <span class="quota-sep">/</span>
          <span class="quota-total">{{
            formatBytes(cloud.quota?.totalBytes ?? 0)
          }}</span>
          <span class="quota-pct-badge">{{ quotaPercent }}%</span>
        </div>
        <div v-else class="quota-unavailable" role="status">
          {{ cloud.quotaLoading ? '正在读取容量…' : '容量信息暂不可用' }}
        </div>
        <el-progress
          v-if="cloud.quota"
          :percentage="quotaPercent"
          :stroke-width="6"
          :color="quotaPercent > 90 ? 'var(--danger-1)' : 'var(--brand-1)'"
          :show-text="false"
        />
      </div>
    </div>

    <!-- 连接状态提示 -->
    <div v-if="cloud.connected === false" class="disconnected-card glass-card">
      <el-icon :size="32" class="dc-icon"><Cloudy /></el-icon>
      <div>
        <div class="dc-title">139 网盘未连接</div>
        <div class="dc-desc">凭据可能已过期。请到设置页面检查并刷新凭据。</div>
      </div>
      <el-button
        type="primary"
        round
        :loading="cloud.refreshing"
        @click="handleReconnect"
      >
        <el-icon><Refresh /></el-icon>
        <span>刷新</span>
      </el-button>
    </div>

    <div
      v-else-if="cloud.statusError"
      class="disconnected-card is-unknown glass-card"
    >
      <el-icon :size="32" class="dc-icon"><Cloudy /></el-icon>
      <div>
        <div class="dc-title">暂时无法获取网盘状态</div>
        <div class="dc-desc">{{ cloud.statusError }}</div>
      </div>
      <el-button :loading="cloud.refreshing" @click="handleReconnect">
        <el-icon><Refresh /></el-icon>
        <span>重试</span>
      </el-button>
    </div>

    <!-- 面包屑 + 操作 -->
    <div class="nav-bar glass-card">
      <FileBreadcrumb
        :items="breadcrumbItems"
        root-label="个人网盘"
        @jump="jumpTo"
      />
      <div class="nav-actions">
        <el-tooltip content="新建文件夹" placement="top">
          <el-button
            size="small"
            :icon="Plus"
            :disabled="!writable"
            @click="handleNewFolder"
          />
        </el-tooltip>
        <el-tooltip content="刷新" placement="top">
          <el-button
            size="small"
            :icon="Refresh"
            :loading="loading"
            @click="loadEntries(true)"
          />
        </el-tooltip>
        <el-tooltip content="创建分享（选择一个对象）" placement="top">
          <el-button
            size="small"
            :icon="Share"
            type="primary"
            :disabled="!shareReady || selectedKeys.length !== 1"
            @click="handleCreateShare"
            >分享</el-button
          >
        </el-tooltip>
      </div>
    </div>

    <!-- 表格 -->
    <div class="table-card glass-card">
      <FileTable
        :rows="rows"
        :loading="loading"
        :error="loadError"
        v-model:selected-keys="selectedKeys"
        mode="cloud"
        :writable="writable"
        :sortable="false"
        :show-download="true"
        empty-hint="此目录为空"
        @open="openDir"
        @refresh="loadEntries(true, !entries.length)"
        @new-folder="handleNewFolder"
        @rename="handleRename"
        @delete="handleDelete"
        @download="handleDownload"
        @play="playVideo"
      />
    </div>

    <!-- 加载更多 -->
    <div v-if="!complete && entries.length" class="load-more-wrap">
      <el-button plain round :loading="loading" @click="loadEntries(false)"
        >加载更多</el-button
      >
    </div>
    <div v-else-if="entries.length && complete" class="list-summary">
      已加载全部
    </div>
    <VideoPlayerDialog
      v-model="videoVisible"
      :title="videoTitle"
      :url="videoUrl"
      :loading="videoLoading"
      :error="videoError"
      @retry="retryVideo"
    />
  </div>
</template>

<style lang="scss" scoped>
@use '@/styles/variables.scss' as *;

.cloud-view {
  display: flex;
  flex-direction: column;
  gap: 16px;
  max-width: 1200px;
  margin: 0 auto;
}

.quota-card {
  display: flex;
  align-items: flex-start;
  gap: 16px;
  padding: 20px 22px;
  border-radius: #{$radius-md};
}

.quota-icon-wrap {
  width: 48px;
  height: 48px;
  border-radius: 14px;
  background: var(--brand-gradient);
  color: #fff;
  display: grid;
  place-items: center;
  box-shadow: var(--brand-shadow);
  flex-shrink: 0;
}

.quota-body {
  flex: 1;
  min-width: 0;
}

.quota-title {
  font-size: 13px;
  font-weight: 600;
  color: var(--text-3);
  margin-bottom: 4px;
}

.quota-numbers {
  display: flex;
  align-items: baseline;
  gap: 6px;
  margin-bottom: 10px;
  flex-wrap: wrap;
}

.quota-used {
  font-size: 24px;
  font-weight: 800;
  color: var(--text-1);
  line-height: 1;
}

.quota-sep {
  font-size: 18px;
  font-weight: 300;
  color: var(--text-3);
}

.quota-total {
  font-size: 14px;
  font-weight: 600;
  color: var(--text-2);
}

.quota-pct-badge {
  font-size: 12px;
  font-weight: 700;
  padding: 2px 10px;
  border-radius: 999px;
  background: var(--brand-gradient-soft);
  color: var(--brand-1);
  margin-left: 8px;
}

.quota-body :deep(.el-progress-bar__outer) {
  background: var(--surface-3);
}

.quota-unavailable {
  min-height: 32px;
  display: flex;
  align-items: center;
  color: var(--text-2);
  font-size: 14px;
}

.disconnected-card {
  display: flex;
  align-items: center;
  gap: 14px;
  padding: 16px 22px;
  border-radius: #{$radius-md};
  border-left: 3px solid var(--danger-1);

  > div:nth-child(2) {
    flex: 1;
    min-width: 0;
  }

  &.is-unknown {
    border-left-color: var(--warning-1);

    .dc-icon {
      color: var(--warning-1);
    }
  }
}

.dc-icon {
  color: var(--danger-1);
}
.dc-title {
  font-weight: 700;
  color: var(--text-1);
  margin-bottom: 2px;
}
.dc-desc {
  font-size: 12px;
  color: var(--text-2);
}

.nav-bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 10px 14px;
  border-radius: #{$radius-md};
}

.nav-actions {
  display: flex;
  gap: 4px;
  background: var(--surface-3);
  border: 1px solid var(--border-1);
  border-radius: 10px;
  padding: 3px;
  flex-shrink: 0;

  :deep(.el-button) {
    border: 1px solid transparent;
    background: transparent;
    width: 32px;
    height: 32px;
    padding: 0;

    &:hover:not(:disabled) {
      background: var(--surface-1);
      border-color: var(--border-1);
    }
    &:disabled {
      opacity: 0.4;
      cursor: not-allowed;
    }
  }
}

.table-card {
  padding: 4px;
  border-radius: #{$radius-md};
  overflow: hidden;
}

.load-more-wrap {
  display: flex;
  justify-content: center;
  padding: 8px 0;
}

.list-summary {
  text-align: center;
  font-size: 12px;
  color: var(--text-3);
  padding: 4px 0;
}

@media (max-width: 640px) {
  .quota-numbers {
    flex-direction: column;
    gap: 2px;
  }
  .nav-bar {
    flex-direction: column;
    align-items: stretch;
  }
}
</style>
