<!--
  LocalView：本地文件浏览器。
  - 根目录切换（chips）；
  - 面包屑 + 表格 + 加载更多；
  - 新建目录 / 重命名 / 删除（永久删除强提示）/ 上传到网盘。
-->
<script setup lang="ts">
import { ref, computed, watch, onMounted } from 'vue';
import { Folder as IconFolder, Plus, Refresh } from '@element-plus/icons-vue';
import { useSettingsStore } from '@/stores';
import { useTransfersStore } from '@/stores';
import { listLocalEntries, localContentUrl } from '@/api/local';
import type {
  LocalEntry,
  LocalSortField,
  SortDirection,
  LocalPathRef,
} from '@/types';
import { splitPath, joinPath } from '@/utils/format';
import {
  toastError,
  toastSuccess,
  promptText,
  confirmDangerous,
} from '@/utils/ui';
import {
  createLocalFolder,
  renameLocalEntry,
  deleteLocalEntries,
} from '@/api/local';
import FileTable from '@/components/files/FileTable.vue';
import FileBreadcrumb from '@/components/files/FileBreadcrumb.vue';
import CloudDirPicker from '@/components/files/CloudDirPicker.vue';
import VideoPlayerDialog from '@/components/media/VideoPlayerDialog.vue';
import type { FileRow, FileBreadcrumbItem } from '@/components/files/types';
import type { CloudRef } from '@/types';

const settings = useSettingsStore();
const transfers = useTransfersStore();

const roots = computed(() => settings.localRoots);
const currentRootId = ref<string>('');
const currentPath = ref<string>(''); // 相对根的 '/' 分隔路径，根目录为 ''
const entries = ref<LocalEntry[]>([]);
const loading = ref(false);
const loadError = ref('');
const locationReady = ref(false);
const total = ref(0);
const offset = ref(0);
const limit = 100;
const hasMore = ref(false);

const sortField = ref<LocalSortField>('name');
const sortDirection = ref<SortDirection>('asc');

const selectedKeys = ref<string[]>([]);
const videoVisible = ref(false);
const videoTitle = ref('');
const videoUrl = ref('');
let listRequestId = 0;

const currentRoot = computed(() =>
  roots.value.find((r) => r.id === currentRootId.value),
);

const writable = computed(
  () =>
    currentRoot.value?.available === true &&
    currentRoot.value.mode === 'read-write' &&
    locationReady.value,
);

const availableRoots = computed(() => roots.value.filter((r) => r.available));

const rows = computed<FileRow[]>(() =>
  entries.value.map((e) => ({
    key: `${currentRootId.value}|${e.path}`,
    name: e.name,
    isDir: e.isDir,
    size: e.size,
    modifiedAt: e.modifiedAt,
    writable: e.writable,
    raw: e,
  })),
);

const breadcrumbs = computed<FileBreadcrumbItem[]>(() => {
  const items: FileBreadcrumbItem[] = [
    { name: currentRoot.value?.name || currentRootId.value, key: '' },
  ];
  const segs = splitPath(currentPath.value);
  let acc = '';
  for (const s of segs) {
    acc = joinPath(acc, s);
    items.push({ name: s, key: acc });
  }
  return items;
});

onMounted(async () => {
  if (!settings.settings) {
    try {
      await settings.load();
    } catch (e) {
      toastError(e, '加载设置失败');
      return;
    }
  }
  if (availableRoots.value.length) {
    currentRootId.value = availableRoots.value[0].id;
  }
});

async function retrySettings() {
  try {
    await settings.load();
    if (!currentRootId.value && availableRoots.value.length) {
      currentRootId.value = availableRoots.value[0].id;
    }
  } catch (e) {
    toastError(e, '加载设置失败');
  }
}

watch(currentRootId, () => {
  currentPath.value = '';
  selectedKeys.value = [];
  void loadEntries(true, true);
});

function isCurrentLocation(rootId: string, path: string) {
  return currentRootId.value === rootId && currentPath.value === path;
}

async function loadEntries(reset = false, clear = false) {
  if (!currentRootId.value) return;
  const requestId = ++listRequestId;
  const rootId = currentRootId.value;
  const path = currentPath.value;
  const requestOffset = reset ? 0 : offset.value;

  loading.value = true;
  loadError.value = '';
  if (reset) {
    offset.value = 0;
    hasMore.value = false;
    selectedKeys.value = [];
    locationReady.value = false;
  }
  if (clear) {
    entries.value = [];
    total.value = 0;
  }
  try {
    const res = await listLocalEntries({
      rootId,
      path,
      offset: requestOffset,
      limit,
      sort: sortField.value,
      direction: sortDirection.value,
    });
    if (requestId !== listRequestId || !isCurrentLocation(rootId, path)) return;
    entries.value = reset ? res.items : [...entries.value, ...res.items];
    total.value = res.total;
    offset.value = requestOffset + res.items.length;
    hasMore.value = res.nextOffset !== undefined && res.items.length >= limit;
    locationReady.value = true;
  } catch (e) {
    if (requestId === listRequestId && isCurrentLocation(rootId, path)) {
      loadError.value = e instanceof Error ? e.message : '加载文件失败';
      toastError(e, '加载文件失败');
    }
  } finally {
    if (requestId === listRequestId) loading.value = false;
  }
}

function openDir(row: FileRow) {
  if (!row.isDir) return;
  currentPath.value = (row.raw as LocalEntry).path;
  void loadEntries(true, true);
}

function playVideo(row: FileRow) {
  const entry = row.raw as LocalEntry;
  videoTitle.value = row.name;
  videoUrl.value = localContentUrl({
    rootId: currentRootId.value,
    path: entry.path,
  });
  videoVisible.value = true;
}

function jumpTo(key: string) {
  currentPath.value = key;
  void loadEntries(true, true);
}

function onSort(field: 'name' | 'size' | 'modifiedAt', dir: SortDirection) {
  sortField.value = field as LocalSortField;
  sortDirection.value = dir;
  void loadEntries(true, true);
}

// ===== 操作 =====
async function handleNewFolder() {
  const parent: LocalPathRef = {
    rootId: currentRootId.value,
    path: currentPath.value,
  };
  const name = await promptText('新建文件夹', {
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
    await createLocalFolder({ parent, name: name.trim() });
    toastSuccess('已创建');
    if (isCurrentLocation(parent.rootId, parent.path)) void loadEntries(true);
  } catch (e) {
    toastError(e, '创建失败');
  }
}

async function handleRename(row: FileRow) {
  const original = row.name;
  const source = {
    rootId: currentRootId.value,
    path: (row.raw as LocalEntry).path,
  };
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
    await renameLocalEntry({
      source,
      name: name.trim(),
    });
    toastSuccess('已重命名');
    if (source.rootId === currentRootId.value) void loadEntries(true);
  } catch (e) {
    toastError(e, '重命名失败');
  }
}

async function handleDelete(rows: FileRow[]) {
  const rootId = currentRootId.value;
  const path = currentPath.value;
  const items = rows.map((r) => ({
    rootId,
    path: (r.raw as LocalEntry).path,
  }));
  const names = rows.map((r) => r.name);
  const msg =
    rows.length === 1
      ? `确定永久删除 "${rows[0].name}"？\n\n此操作不可恢复，不会进入回收站。`
      : `确定永久删除以下 ${rows.length} 项？\n\n${names.slice(0, 5).join('\n')}${names.length > 5 ? `\n…还有 ${names.length - 5} 项` : ''}\n\n此操作不可恢复，不会进入回收站。`;
  if (!(await confirmDangerous(msg, '永久删除'))) return;
  try {
    await deleteLocalEntries({
      items,
    });
    toastSuccess(`已删除 ${rows.length} 项`);
    selectedKeys.value = [];
    if (isCurrentLocation(rootId, path)) void loadEntries(true);
  } catch (e) {
    toastError(e, '删除失败');
  }
}

// ===== 上传到网盘 =====
const cloudPickerVisible = ref(false);
const pendingUploadSources = ref<LocalPathRef[]>([]);
const uploadSubmitting = ref(false);

function handleUpload(rows: FileRow[]) {
  const rootId = currentRootId.value;
  pendingUploadSources.value = rows.map((r) => {
    const src = r.raw as LocalEntry;
    return { rootId, path: src.path };
  });
  cloudPickerVisible.value = true;
}

async function handleUploadTarget(target: CloudRef) {
  if (!pendingUploadSources.value.length || uploadSubmitting.value) return;
  uploadSubmitting.value = true;
  try {
    await transfers.create({ sources: pendingUploadSources.value, target });
    toastSuccess(`已创建上传任务（${pendingUploadSources.value.length} 项）`);
    transfers.drawerVisible = true;
    selectedKeys.value = [];
    pendingUploadSources.value = [];
    cloudPickerVisible.value = false;
  } catch (e) {
    toastError(e, '创建上传任务失败');
  } finally {
    uploadSubmitting.value = false;
  }
}
</script>

<template>
  <div class="local-view">
    <div v-if="settings.error && !roots.length" class="empty-roots glass-card">
      <EmptyState
        icon="folder"
        icon-size="64"
        title="本地目录加载失败"
        :description="settings.error"
        action-text="重试"
        @action="retrySettings"
      />
    </div>

    <div v-else-if="!roots.length" class="empty-roots glass-card">
      <EmptyState
        icon="folder"
        icon-size="64"
        title="暂无可用本地目录"
        description="请在设置页面添加本地根目录。"
        action-text="前往设置"
        action-route="/settings"
      />
    </div>

    <div v-else-if="!availableRoots.length" class="empty-roots glass-card">
      <EmptyState
        icon="folder"
        icon-size="64"
        title="本地目录均不可用"
        description="请检查目录是否存在，或前往设置修改授权目录。"
        action-text="前往设置"
        action-route="/settings"
      />
    </div>

    <template v-if="availableRoots.length && currentRootId">
      <!-- 面包屑 + 操作 -->
      <div class="nav-bar glass-card">
        <div v-if="roots.length > 1" class="root-chips">
          <button
            v-for="r in roots"
            :key="r.id"
            type="button"
            class="root-chip"
            :class="{
              'is-active': r.id === currentRootId,
              'is-unavailable': !r.available,
            }"
            :title="r.available ? r.path : '目录不可用'"
            :disabled="!r.available"
            @click="currentRootId = r.id"
          >
            <el-icon class="chip-icon"><IconFolder /></el-icon>
            <span class="chip-name">{{ r.name }}</span>
            <span class="chip-mode" :class="r.mode">{{
              r.mode === 'read-write' ? '读写' : '只读'
            }}</span>
          </button>
        </div>
        <div class="nav-bar-row">
          <FileBreadcrumb
            :items="breadcrumbs"
            :root-label="currentRoot?.name"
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
          </div>
        </div>
      </div>

      <!-- 表格 -->
      <div class="table-card glass-card">
        <FileTable
          :rows="rows"
          :loading="loading"
          :error="loadError"
          v-model:selected-keys="selectedKeys"
          mode="local"
          :writable="writable"
          :show-upload="true"
          empty-hint="此目录为空"
          @open="openDir"
          @sort="onSort"
          @refresh="loadEntries(true, !entries.length)"
          @new-folder="handleNewFolder"
          @rename="handleRename"
          @delete="handleDelete"
          @upload="handleUpload"
          @play="playVideo"
        />
      </div>

      <!-- 加载更多 -->
      <div v-if="hasMore" class="load-more-wrap">
        <el-button plain round :loading="loading" @click="loadEntries(false)"
          >加载更多</el-button
        >
      </div>
      <div v-else-if="entries.length" class="list-summary">
        共 {{ total }} 项
      </div>
    </template>

    <CloudDirPicker
      v-model="cloudPickerVisible"
      :submitting="uploadSubmitting"
      @select="handleUploadTarget"
    />
    <VideoPlayerDialog
      v-model="videoVisible"
      :title="videoTitle"
      :url="videoUrl"
    />
  </div>
</template>

<style lang="scss" scoped>
@use '@/styles/variables.scss' as *;

.local-view {
  display: flex;
  flex-direction: column;
  gap: 16px;
  max-width: 1200px;
  margin: 0 auto;
}

.root-chips {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  padding-bottom: 10px;
  margin-bottom: 10px;
  border-bottom: 1px solid var(--border-1);
}

.root-chip {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 5px 12px;
  border-radius: 999px;
  border: 1px solid var(--border-1);
  background: var(--surface-3);
  cursor: pointer;
  font-size: 12px;
  font-weight: 600;
  color: var(--text-2);
  transition: all #{$duration-fast} #{$ease-out};

  &:hover:not(:disabled) {
    border-color: var(--brand-1);
    color: var(--brand-1);
    transform: translateY(-1px);
    box-shadow: 0 2px 8px rgba(99, 102, 241, 0.12);
  }

  &.is-active {
    background: var(--brand-gradient);
    color: #fff;
    border-color: transparent;
    box-shadow: var(--brand-shadow);
    .chip-mode {
      color: rgba(255, 255, 255, 0.85);
      background: rgba(255, 255, 255, 0.2);
    }
    .chip-mode.read-only {
      color: #fff;
      background: rgba(255, 255, 255, 0.28);
    }
  }

  &.is-unavailable {
    opacity: 0.45;
    cursor: not-allowed;
  }
}

.chip-icon {
  font-size: 15px;
}
.chip-name {
  max-width: 140px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.chip-mode {
  font-size: 10px;
  padding: 1px 6px;
  border-radius: 999px;
  background: var(--surface-1);
  color: var(--text-3);
  font-weight: 500;

  &.read-only {
    color: var(--warning-1);
    background: rgba(245, 158, 11, 0.15);
  }
  &.read-write {
    color: var(--success-1);
    background: rgba(16, 185, 129, 0.15);
  }
}

.empty-roots {
  border-radius: #{$radius-lg};
}

.nav-bar {
  display: flex;
  flex-direction: column;
  gap: 0;
  padding: 12px 16px;
  border-radius: #{$radius-md};
}

.nav-bar-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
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
  .nav-bar-row {
    flex-direction: column;
    align-items: stretch;
  }
}
</style>
