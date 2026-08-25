<!--
  FileTable：紧凑文件表格。
  - 多选（checkbox）+ 行点击选中；
  - 双击目录进入；
  - 列：名称（图标 + 类别色）、大小、修改时间、操作；
  - 排序：name / size / modifiedAt；
  - 空态与加载态；
  - 右键菜单（更多操作）。
-->
<script setup lang="ts">
import {
  computed,
  ref,
  watch,
  nextTick,
  onMounted,
  onBeforeUnmount,
} from 'vue';
import {
  Folder as IconFolder,
  Document as IconDoc,
  Picture as IconPic,
  VideoPlay as IconVideo,
  Headset as IconAudio,
  Files as IconArchive,
  Promotion as IconCode,
  MoreFilled as IconMore,
  Upload as IconUpload,
  Download as IconDownload,
  Refresh as IconRefresh,
  Share as IconShare,
} from '@element-plus/icons-vue';
import type { FileRow } from './types';
import type { SortDirection } from '@/types';
import {
  formatBytes,
  formatDateTime,
  categorize,
  type FileCategory,
} from '@/utils/format';

const props = withDefaults(
  defineProps<{
    rows: FileRow[];
    loading?: boolean;
    error?: string;
    selectedKeys?: string[];
    /** 是否在本地模式（用于显示上传按钮等）。 */
    mode?: 'local' | 'cloud';
    /** 当前目录是否可写（控制新建/重命名/删除等）。 */
    writable?: boolean;
    /** 是否显示上传到网盘按钮（仅本地）。 */
    showUpload?: boolean;
    /** 是否显示下载按钮（仅云端文件）。 */
    showDownload?: boolean;
    /** 是否显示分享按钮和右键分享操作（仅云端）。 */
    showShare?: boolean;
    /** 是否允许用户修改排序。 */
    sortable?: boolean;
    emptyHint?: string;
  }>(),
  {
    loading: false,
    error: '',
    selectedKeys: () => [],
    mode: 'local',
    writable: true,
    showUpload: false,
    showDownload: false,
    showShare: false,
    sortable: true,
    emptyHint: '此目录为空',
  },
);

const emit = defineEmits<{
  'update:selectedKeys': [keys: string[]];
  open: [row: FileRow];
  sort: [field: 'name' | 'size' | 'modifiedAt', direction: SortDirection];
  refresh: [];
  'new-folder': [];
  rename: [row: FileRow];
  delete: [rows: FileRow[]];
  upload: [rows: FileRow[]];
  download: [row: FileRow];
  play: [row: FileRow];
  share: [rows: FileRow[]];
}>();

// ===== 选择 =====
function toggleRow(row: FileRow, checked: boolean) {
  tableWrapRef.value?.focus({ preventScroll: true });
  const s = new Set(props.selectedKeys);
  if (checked) s.add(row.key);
  else s.delete(row.key);
  emit('update:selectedKeys', [...s]);
}

function toggleAll(checked: boolean) {
  tableWrapRef.value?.focus({ preventScroll: true });
  emit('update:selectedKeys', checked ? props.rows.map((r) => r.key) : []);
}

const allChecked = computed(
  () =>
    props.rows.length > 0 &&
    props.rows.every((r) => props.selectedKeys.includes(r.key)),
);
const someChecked = computed(
  () =>
    props.rows.some((r) => props.selectedKeys.includes(r.key)) &&
    !allChecked.value,
);

// ===== 排序 =====
const sortField = ref<'name' | 'size' | 'modifiedAt'>('name');
const sortDirection = ref<SortDirection>('asc');

function toggleSort(field: 'name' | 'size' | 'modifiedAt') {
  if (!props.sortable) return;
  if (sortField.value === field) {
    sortDirection.value = sortDirection.value === 'asc' ? 'desc' : 'asc';
  } else {
    sortField.value = field;
    sortDirection.value = 'asc';
  }
  emit('sort', sortField.value, sortDirection.value);
}

function ariaSort(field: 'name' | 'size' | 'modifiedAt') {
  if (!props.sortable || sortField.value !== field) return 'none';
  return sortDirection.value === 'asc' ? 'ascending' : 'descending';
}

const mobileSortValue = computed(
  () => `${sortField.value}:${sortDirection.value}`,
);

function handleMobileSort(event: Event) {
  const [field, direction] = (event.target as HTMLSelectElement).value.split(
    ':',
  ) as ['name' | 'size' | 'modifiedAt', SortDirection];
  sortField.value = field;
  sortDirection.value = direction;
  emit('sort', field, direction);
}

// ===== 图标与类别色 =====
const CATEGORY_ICON: Record<FileCategory, unknown> = {
  image: IconPic,
  video: IconVideo,
  audio: IconAudio,
  doc: IconDoc,
  archive: IconArchive,
  code: IconCode,
  other: IconDoc,
};

const CATEGORY_COLOR: Record<FileCategory, string> = {
  image: 'var(--file-image)',
  video: 'var(--file-video)',
  audio: 'var(--file-audio)',
  doc: 'var(--file-doc)',
  archive: 'var(--file-archive)',
  code: 'var(--file-code)',
  other: 'var(--text-3)',
};

function rowIcon(row: FileRow) {
  if (row.isDir) return { comp: IconFolder, color: 'var(--warning-1)' };
  const cat = categorize(row.name);
  return { comp: CATEGORY_ICON[cat], color: CATEGORY_COLOR[cat] };
}

function isVideo(row: FileRow) {
  return !row.isDir && categorize(row.name) === 'video';
}

function activateName(row: FileRow) {
  if (row.isDir) emit('open', row);
  else if (isVideo(row)) emit('play', row);
}

// ===== 右键菜单 / 行操作 =====
const menuVisible = ref(false);
const menuRow = ref<FileRow | null>(null);
const menuX = ref(0);
const menuY = ref(0);
const tableWrapRef = ref<HTMLElement | null>(null);
const menuRef = ref<HTMLElement | null>(null);

function openContextMenu(e: MouseEvent, row: FileRow) {
  e.preventDefault();
  menuRow.value = row;
  const menuW = 180;
  const menuH = 220;
  let x = e.clientX;
  let y = e.clientY;
  if (x + menuW > window.innerWidth - 8) x = window.innerWidth - menuW - 8;
  if (y + menuH > window.innerHeight - 8) y = window.innerHeight - menuH - 8;
  if (x < 8) x = 8;
  if (y < 8) y = 8;
  menuX.value = x;
  menuY.value = y;
  menuVisible.value = true;
  void nextTick(() => {
    menuRef.value?.querySelector<HTMLElement>('[role="menuitem"]')?.focus();
  });
}

function closeMenu() {
  menuVisible.value = false;
  menuRow.value = null;
}

function closeMenuAndFocusTable() {
  closeMenu();
  tableWrapRef.value?.focus({ preventScroll: true });
}

function menuAction(action: string) {
  const row = menuRow.value;
  closeMenu();
  if (!row) return;
  switch (action) {
    case 'open':
      emit('open', row);
      break;
    case 'rename':
      emit('rename', row);
      break;
    case 'delete':
      emit('delete', [row]);
      break;
    case 'upload':
      emit('upload', [row]);
      break;
    case 'download':
      emit('download', row);
      break;
    case 'play':
      emit('play', row);
      break;
    case 'share':
      emit('share', [row]);
      break;
  }
}

// ===== 批量操作 =====
function handleBatchDelete() {
  const rows = props.rows.filter((r) => props.selectedKeys.includes(r.key));
  if (!rows.length) return;
  emit('delete', rows);
}

function handleBatchUpload() {
  const rows = props.rows.filter((r) => props.selectedKeys.includes(r.key));
  if (!rows.length) return;
  emit('upload', rows);
}

function handleBatchShare() {
  const rows = props.rows.filter((row) => props.selectedKeys.includes(row.key));
  if (!rows.length) return;
  emit('share', rows);
}

const selectedRows = computed(() =>
  props.rows.filter((r) => props.selectedKeys.includes(r.key)),
);

const selectionWritable = computed(
  () =>
    selectedRows.value.length > 0 &&
    selectedRows.value.every((row) => props.writable && row.writable),
);

watch(
  () => props.rows.map((row) => row.key),
  (keys) => {
    const visible = new Set(keys);
    const reconciled = props.selectedKeys.filter((key) => visible.has(key));
    if (reconciled.length !== props.selectedKeys.length) {
      emit('update:selectedKeys', reconciled);
    }
  },
);

function handleKeydown(e: KeyboardEvent) {
  const target = e.target as HTMLElement | null;
  if (
    target?.closest('input, textarea, select, button, [contenteditable="true"]')
  ) {
    return;
  }
  if (e.key === 'Escape' && menuVisible.value) {
    e.preventDefault();
    closeMenu();
    tableWrapRef.value?.focus({ preventScroll: true });
    return;
  }
  if (menuVisible.value) return;
  const sel = selectedRows.value;
  if (e.key === 'Delete' && selectionWritable.value) {
    e.preventDefault();
    emit('delete', sel);
  } else if (
    e.key === 'F2' &&
    sel.length === 1 &&
    props.writable &&
    sel[0].writable
  ) {
    e.preventDefault();
    emit('rename', sel[0]);
  } else if (e.key === 'Enter' && sel.length === 1 && sel[0].isDir) {
    e.preventDefault();
    emit('open', sel[0]);
  }
}

onMounted(() => {
  document.addEventListener('click', closeMenu);
  document.addEventListener('scroll', closeMenu, true);
  window.addEventListener('resize', closeMenu);
});

onBeforeUnmount(() => {
  document.removeEventListener('click', closeMenu);
  document.removeEventListener('scroll', closeMenu, true);
  window.removeEventListener('resize', closeMenu);
});
</script>

<template>
  <div
    ref="tableWrapRef"
    class="file-table-wrap"
    tabindex="0"
    @keydown="handleKeydown"
  >
    <!-- 工具栏 -->
    <div class="toolbar">
      <div class="toolbar-left">
        <el-button
          v-if="selectedRows.length"
          size="small"
          type="warning"
          plain
          round
          :disabled="!selectionWritable"
          :title="selectionWritable ? '删除选中项目' : '选中项目包含只读内容'"
          @click="handleBatchDelete"
        >
          删除 ({{ selectedRows.length }})
        </el-button>
        <el-button
          v-if="showUpload && selectedRows.length"
          size="small"
          type="primary"
          round
          @click="handleBatchUpload"
        >
          <el-icon><IconUpload /></el-icon>
          <span>上传选中 ({{ selectedRows.length }})</span>
        </el-button>
        <el-button
          v-if="showShare && selectedRows.length"
          size="small"
          type="primary"
          title="分享选中的文件或文件夹"
          @click="handleBatchShare"
        >
          <el-icon><IconShare /></el-icon>
          <span>分享选中 ({{ selectedRows.length }})</span>
        </el-button>
      </div>
      <div class="toolbar-right">
        <label v-if="sortable" class="mobile-sort">
          <span>排序</span>
          <select :value="mobileSortValue" @change="handleMobileSort">
            <option value="name:asc">名称升序</option>
            <option value="name:desc">名称降序</option>
            <option value="size:asc">大小升序</option>
            <option value="size:desc">大小降序</option>
            <option value="modifiedAt:asc">时间升序</option>
            <option value="modifiedAt:desc">时间降序</option>
          </select>
        </label>
        <span v-if="selectedRows.length" class="selected-count">
          已选当前列表 {{ selectedRows.length }} 项
        </span>
      </div>
    </div>

    <!-- 表格 -->
    <div
      class="table-shell"
      :class="{ 'is-loading': loading }"
      :aria-busy="loading"
    >
      <div
        v-if="loading"
        class="loading-overlay"
        role="status"
        aria-live="polite"
      >
        <el-icon class="loading-spin"><IconMore /></el-icon>
        <span>加载中…</span>
      </div>

      <div v-if="error && !loading" class="error-state" role="alert">
        <p>{{ error }}</p>
        <el-button size="small" :icon="IconRefresh" @click="emit('refresh')">
          重试
        </el-button>
      </div>

      <div v-else-if="!rows.length && !loading" class="empty-state">
        <el-icon :size="48"><IconFolder /></el-icon>
        <p>{{ emptyHint }}</p>
      </div>

      <table v-else class="ft-table">
        <thead>
          <tr>
            <th class="col-check">
              <input
                type="checkbox"
                :checked="allChecked"
                :indeterminate.prop="someChecked"
                :aria-label="`选择当前已加载的 ${rows.length} 项`"
                @change="toggleAll(($event.target as HTMLInputElement).checked)"
              />
            </th>
            <th class="col-name" :aria-sort="ariaSort('name')">
              <button
                v-if="sortable"
                type="button"
                class="sort-button"
                @click="toggleSort('name')"
              >
                <span class="th-label">名称</span>
                <span
                  class="sort-arrow"
                  :class="{
                    'is-asc': sortField === 'name' && sortDirection === 'asc',
                    'is-desc': sortField === 'name' && sortDirection === 'desc',
                  }"
                  >↕</span
                >
              </button>
              <span v-else class="th-label">名称</span>
            </th>
            <th class="col-size" :aria-sort="ariaSort('size')">
              <button
                v-if="sortable"
                type="button"
                class="sort-button"
                @click="toggleSort('size')"
              >
                <span class="th-label">大小</span>
                <span
                  class="sort-arrow"
                  :class="{
                    'is-asc': sortField === 'size' && sortDirection === 'asc',
                    'is-desc': sortField === 'size' && sortDirection === 'desc',
                  }"
                  >↕</span
                >
              </button>
              <span v-else class="th-label">大小</span>
            </th>
            <th class="col-time" :aria-sort="ariaSort('modifiedAt')">
              <button
                v-if="sortable"
                type="button"
                class="sort-button"
                @click="toggleSort('modifiedAt')"
              >
                <span class="th-label">修改时间</span>
                <span
                  class="sort-arrow"
                  :class="{
                    'is-asc':
                      sortField === 'modifiedAt' && sortDirection === 'asc',
                    'is-desc':
                      sortField === 'modifiedAt' && sortDirection === 'desc',
                  }"
                  >↕</span
                >
              </button>
              <span v-else class="th-label">修改时间</span>
            </th>
            <th class="col-actions">操作</th>
          </tr>
        </thead>
        <tbody>
          <tr
            v-for="row in rows"
            :key="row.key"
            :class="{
              'is-selected': selectedKeys.includes(row.key),
              'is-dir': row.isDir,
            }"
            @click="toggleRow(row, !selectedKeys.includes(row.key))"
            @dblclick="row.isDir && emit('open', row)"
            @contextmenu="openContextMenu($event, row)"
          >
            <td class="col-check" @click.stop>
              <input
                type="checkbox"
                :checked="selectedKeys.includes(row.key)"
                :aria-label="`选择 ${row.name}`"
                @change="
                  toggleRow(row, ($event.target as HTMLInputElement).checked)
                "
              />
            </td>
            <td class="col-name">
              <span class="file-icon" :style="{ color: rowIcon(row).color }">
                <el-icon :size="18"
                  ><component :is="rowIcon(row).comp"
                /></el-icon>
              </span>
              <button
                v-if="row.isDir || isVideo(row)"
                type="button"
                class="file-name file-name-button"
                :title="row.isDir ? `打开 ${row.name}` : `播放 ${row.name}`"
                @click.stop="activateName(row)"
              >
                {{ row.name }}
              </button>
              <span v-else class="file-name" :title="row.name">{{
                row.name
              }}</span>
            </td>
            <td class="col-size">
              {{ row.isDir ? '—' : formatBytes(row.size) }}
            </td>
            <td class="col-time">{{ formatDateTime(row.modifiedAt) }}</td>
            <td class="col-actions" @click.stop>
              <button
                v-if="row.isDir && mode === 'local' && showUpload"
                type="button"
                class="row-btn"
                title="上传此目录"
                @click="emit('upload', [row])"
              >
                <el-icon><IconUpload /></el-icon>
              </button>
              <button
                v-if="!row.isDir && mode === 'cloud' && showDownload"
                type="button"
                class="row-btn"
                title="下载"
                @click="emit('download', row)"
              >
                <el-icon><IconDownload /></el-icon>
              </button>
              <button
                type="button"
                class="row-btn"
                title="更多"
                @click="openContextMenu($event, row)"
              >
                <el-icon><IconMore /></el-icon>
              </button>
            </td>
          </tr>
        </tbody>
      </table>
    </div>

    <!-- 右键菜单 -->
    <Teleport to="body">
      <div
        v-if="menuVisible"
        ref="menuRef"
        class="ctx-menu"
        role="menu"
        aria-label="文件操作"
        :style="{ left: `${menuX}px`, top: `${menuY}px` }"
        @click.stop
        @keydown.esc.stop.prevent="closeMenuAndFocusTable"
      >
        <button
          v-if="menuRow?.isDir"
          type="button"
          class="ctx-item"
          role="menuitem"
          @click="menuAction('open')"
        >
          打开
        </button>
        <button
          v-if="menuRow && isVideo(menuRow)"
          type="button"
          class="ctx-item"
          role="menuitem"
          @click="menuAction('play')"
        >
          播放
        </button>
        <button
          v-if="menuRow && mode === 'local' && showUpload"
          type="button"
          class="ctx-item"
          role="menuitem"
          @click="menuAction('upload')"
        >
          上传到网盘
        </button>
        <button
          v-if="menuRow && !menuRow.isDir && mode === 'cloud' && showDownload"
          type="button"
          class="ctx-item"
          role="menuitem"
          @click="menuAction('download')"
        >
          下载
        </button>
        <button
          v-if="menuRow && mode === 'cloud' && showShare"
          type="button"
          class="ctx-item is-primary"
          role="menuitem"
          @click="menuAction('share')"
        >
          分享
        </button>
        <button
          v-if="writable && menuRow?.writable"
          type="button"
          class="ctx-item"
          role="menuitem"
          @click="menuAction('rename')"
        >
          重命名
        </button>
        <button
          v-if="writable && menuRow?.writable"
          type="button"
          class="ctx-item is-danger"
          role="menuitem"
          @click="menuAction('delete')"
        >
          删除
        </button>
      </div>
    </Teleport>
  </div>
</template>

<style lang="scss" scoped>
@use '@/styles/variables.scss' as *;

.file-table-wrap {
  position: relative;
  display: flex;
  flex-direction: column;
  gap: 12px;
  min-height: 0;
}

.toolbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
}

.toolbar-left {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

.toolbar-right {
  display: flex;
  align-items: center;
  gap: 8px;
}

.mobile-sort {
  display: none;
  align-items: center;
  gap: 6px;
  font-size: 12px;
  color: var(--text-2);

  select {
    min-height: 36px;
    border: 1px solid var(--border-1);
    border-radius: 6px;
    padding: 0 28px 0 10px;
    background: var(--surface-1);
    color: var(--text-1);
    font: inherit;
  }
}

.selected-count {
  font-size: 12px;
  color: var(--brand-1);
  font-weight: 600;
  background: var(--brand-gradient-soft);
  padding: 4px 10px;
  border-radius: 999px;
}

.table-shell {
  position: relative;
  border: 1px solid var(--border-1);
  border-radius: #{$radius-md};
  background: var(--surface-1);
  overflow-y: scroll;
  overflow-x: hidden;
  max-height: calc(100vh - 340px);
  min-height: 240px;
  scrollbar-gutter: stable;
}

.loading-overlay {
  position: absolute;
  inset: 0;
  background: rgba(255, 255, 255, 0.35);
  backdrop-filter: blur(4px);
  z-index: 5;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 8px;
  color: var(--text-2);
  font-size: 13px;
}

.loading-spin {
  animation: spin 1s linear infinite;
  font-size: 28px;
  color: var(--brand-1);
}

@keyframes spin {
  to {
    transform: rotate(360deg);
  }
}

.empty-state {
  padding: 60px 20px;
  text-align: center;
  color: var(--text-3);

  .el-icon {
    opacity: 0.4;
  }
  p {
    margin: 12px 0 0;
    font-size: 14px;
  }
}

.error-state {
  min-height: 238px;
  padding: 48px 20px;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 12px;
  text-align: center;
  color: var(--danger-1);

  p {
    max-width: 480px;
    margin: 0;
    font-size: 13px;
    overflow-wrap: anywhere;
  }
}

.ft-table {
  width: 100%;
  border-collapse: collapse;
  font-size: 13px;
}

.ft-table thead th {
  position: sticky;
  top: 0;
  background: var(--surface-2);
  color: var(--text-3);
  font-weight: 600;
  font-size: 11px;
  text-transform: uppercase;
  letter-spacing: 0.06em;
  padding: 10px 12px;
  text-align: left;
  border-bottom: 1px solid var(--border-1);
  user-select: none;
}

.sort-button {
  display: inline-flex;
  align-items: center;
  min-height: 28px;
  padding: 0;
  border: 0;
  background: transparent;
  color: inherit;
  font: inherit;
  text-transform: inherit;
  letter-spacing: inherit;
  cursor: pointer;

  &:hover {
    color: var(--brand-1);
  }
}

.th-label {
  margin-right: 4px;
}

.sort-arrow {
  opacity: 0.4;
  font-size: 12px;
  &.is-asc {
    opacity: 1;
    color: var(--brand-1);
    &::after {
      content: ' ↑';
    }
  }
  &.is-desc {
    opacity: 1;
    color: var(--brand-1);
    &::after {
      content: ' ↓';
    }
  }
}

.ft-table tbody tr {
  cursor: pointer;
  transition:
    background #{$duration-fast} #{$ease-out},
    transform #{$duration-fast} #{$ease-out};
  border-bottom: 1px solid var(--border-1);

  &:hover {
    background: var(--surface-2);
    transform: translateX(2px);
  }
  &.is-selected {
    background: var(--brand-gradient-soft);
    &:hover {
      transform: translateX(2px);
    }
  }
  &:last-child {
    border-bottom: none;
  }
}

.ft-table td {
  padding: 9px 12px;
  vertical-align: middle;
  color: var(--text-1);
}

.col-check {
  width: 36px;
  text-align: center;
}

.col-name {
  min-width: 200px;
}

.col-size {
  width: 100px;
  color: var(--text-2);
  font-variant-numeric: tabular-nums;
}

.col-time {
  width: 160px;
  color: var(--text-2);
  font-size: 12px;
}

.col-actions {
  width: 120px;
  text-align: right;
  white-space: nowrap;
}

input[type='checkbox'] {
  width: 16px;
  height: 16px;
  accent-color: var(--brand-1);
  cursor: pointer;
  border-radius: 4px;
}

.file-icon {
  display: inline-flex;
  vertical-align: middle;
  margin-right: 10px;
}

.file-name {
  vertical-align: middle;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
  max-width: 360px;
  display: inline-block;
}

.file-name-button {
  padding: 3px 4px;
  margin: -3px -4px;
  border: 0;
  border-radius: 4px;
  background: transparent;
  color: inherit;
  font: inherit;
  line-height: inherit;
  text-align: left;
  cursor: pointer;

  &:hover {
    color: var(--brand-1);
    text-decoration: underline;
  }
}

.row-btn {
  width: 28px;
  height: 28px;
  border-radius: 6px;
  border: none;
  background: transparent;
  color: var(--text-2);
  cursor: pointer;
  display: inline-grid;
  place-items: center;
  transition: all #{$duration-fast} #{$ease-out};

  &:hover {
    background: var(--surface-3);
    color: var(--brand-1);
  }
}

.ctx-menu {
  position: fixed;
  z-index: 9999;
  min-width: 160px;
  max-width: 220px;
  background: var(--el-bg-color-overlay);
  border: 1px solid var(--border-1);
  border-radius: #{$radius-md};
  box-shadow: var(--shadow-pop);
  padding: 4px;
  display: flex;
  flex-direction: column;
  gap: 2px;
  animation: ctx-enter 160ms var(--ease-out);
}

@keyframes ctx-enter {
  from {
    opacity: 0;
    transform: scale(0.92);
  }
  to {
    opacity: 1;
    transform: scale(1);
  }
}

.ctx-item {
  background: none;
  border: none;
  cursor: pointer;
  text-align: left;
  padding: 8px 12px;
  border-radius: 6px;
  color: var(--text-1);
  font-size: 13px;
  transition: background #{$duration-fast} #{$ease-out};

  &:hover {
    background: var(--surface-3);
  }
  &.is-danger {
    color: var(--danger-1);
  }
  &.is-danger:hover {
    background: rgba(239, 68, 68, 0.1);
  }
}

/* 移动端：表格转卡片 */
@media (max-width: 640px) {
  .toolbar-right {
    width: 100%;
    justify-content: space-between;
  }
  .mobile-sort {
    display: inline-flex;
  }
  .ft-table thead {
    display: none;
  }
  .ft-table,
  .ft-table tbody,
  .ft-table tr,
  .ft-table td {
    display: block;
    width: 100%;
  }
  .ft-table tr {
    padding: 12px;
    border-bottom: 1px solid var(--border-1);
    border-left: 3px solid transparent;

    &.is-selected {
      border-left-color: var(--brand-1);
    }
    &.is-dir {
      border-left-color: var(--warning-1);
    }
  }
  .ft-table td {
    padding: 3px 0;
    border: none;
  }
  .col-check {
    width: auto;
    float: right;
  }
  .col-size,
  .col-time {
    font-size: 12px;
    color: var(--text-3);
    padding-left: 18px;
  }
  .col-size::before {
    content: '大小：';
    color: var(--text-3);
    margin-right: 4px;
  }
  .col-time::before {
    content: '修改：';
    color: var(--text-3);
    margin-right: 4px;
  }
  .col-actions {
    text-align: left;
    width: auto;
    padding-top: 6px;
  }
  .row-btn {
    width: 44px;
    height: 44px;
  }
  input[type='checkbox'] {
    width: 20px;
    height: 20px;
  }
  .file-name {
    max-width: 65vw;
  }
}
</style>

<style lang="scss">
html.dark .loading-overlay {
  background: rgba(15, 23, 42, 0.35) !important;
}
</style>
