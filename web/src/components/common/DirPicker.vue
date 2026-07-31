<!--
  DirPicker：后端目录浏览器对话框组件。
  - 通过 GET /filesystem/volumes 加载盘符；
  - 通过 GET /filesystem/directories?path= 逐级浏览；
  - 面包屑 + 双栏（左卷列表 + 右目录列表）；
  - 选择"使用此目录"后 emit select(path)。
-->
<script setup lang="ts">
import { ref, watch, computed } from 'vue';
import {
  Monitor,
  ArrowRight,
  Folder as IconFolder,
  Check,
} from '@element-plus/icons-vue';
import { fetchVolumes, fetchDirectories } from '@/api/filesystem';
import type { Volume, DirectoryEntry } from '@/types';
import { toastError } from '@/utils/ui';

const props = defineProps<{ modelValue: boolean }>();
const emit = defineEmits<{
  'update:modelValue': [v: boolean];
  select: [path: string];
}>();

const visible = computed({
  get: () => props.modelValue,
  set: (v) => emit('update:modelValue', v),
});

const volumes = ref<Volume[]>([]);
const currentPath = ref<string>('');
const entries = ref<DirectoryEntry[]>([]);
const loading = ref(false);
const breadcrumbs = ref<{ name: string; path: string }[]>([]);

watch(visible, async (v) => {
  if (v && !volumes.value.length) {
    await loadVolumes();
  }
});

async function loadVolumes() {
  loading.value = true;
  try {
    volumes.value = await fetchVolumes();
  } catch (e) {
    toastError(e, '加载盘符失败');
  } finally {
    loading.value = false;
  }
}

async function openVolume(v: Volume) {
  currentPath.value = v.path;
  breadcrumbs.value = [{ name: v.name || v.path, path: v.path }];
  await loadEntries(v.path);
}

async function loadEntries(path: string) {
  loading.value = true;
  entries.value = [];
  try {
    currentPath.value = path;
    const list = await fetchDirectories(path);
    entries.value = list ?? [];
  } catch (e) {
    toastError(e, '加载目录失败');
  } finally {
    loading.value = false;
  }
}

async function openEntry(e: DirectoryEntry) {
  if (!e.readable) {
    toastError(new Error('该目录不可读'), '无法进入');
    return;
  }
  breadcrumbs.value.push({ name: e.name, path: e.path });
  await loadEntries(e.path);
}

async function jumpTo(idx: number) {
  breadcrumbs.value = breadcrumbs.value.slice(0, idx + 1);
  await loadEntries(breadcrumbs.value[idx].path);
}

function confirmSelect() {
  if (!currentPath.value) return;
  emit('select', currentPath.value);
  visible.value = false;
}

function handleClose() {
  visible.value = false;
}
</script>

<template>
  <el-dialog
    v-model="visible"
    title="选择本地目录"
    width="720"
    align-center
    :close-on-click-modal="false"
    @close="handleClose"
  >
    <div class="picker">
      <!-- 面包屑 -->
      <div class="breadcrumbs">
        <el-icon class="bc-home"><Monitor /></el-icon>
        <template v-for="(bc, i) in breadcrumbs" :key="bc.path">
          <el-icon class="bc-sep"><ArrowRight /></el-icon>
          <button
            type="button"
            class="bc-item"
            :class="{ 'is-last': i === breadcrumbs.length - 1 }"
            @click="jumpTo(i)"
          >
            {{ bc.name }}
          </button>
        </template>
      </div>

      <!-- 当前路径 -->
      <div class="current-path">
        <span class="cp-label">当前路径：</span>
        <code class="cp-value">{{ currentPath || '（请选择盘符）' }}</code>
      </div>

      <!-- 内容区 -->
      <div v-loading="loading" class="content-area">
        <!-- 盘符列表 -->
        <div v-if="!currentPath && volumes.length" class="volume-grid">
          <button
            v-for="v in volumes"
            :key="v.path"
            type="button"
            class="volume-card"
            :disabled="!v.readable"
            @click="openVolume(v)"
          >
            <el-icon :size="28" class="volume-icon"><IconFolder /></el-icon>
            <div class="volume-meta">
              <div class="volume-name">{{ v.name || v.path }}</div>
              <div class="volume-path">{{ v.path }}</div>
            </div>
            <div class="volume-badges">
              <span v-if="!v.readable" class="vol-badge is-readonly"
                >不可读</span
              >
              <span v-else-if="!v.writable" class="vol-badge is-ro">只读</span>
              <span v-else class="vol-badge is-rw">可读写</span>
            </div>
          </button>
        </div>

        <!-- 目录列表 -->
        <div v-else-if="currentPath" class="entries">
          <div v-if="!entries.length && !loading" class="empty-dir">
            此目录没有子目录
          </div>
          <button
            v-for="e in entries"
            :key="e.path"
            type="button"
            class="entry-row"
            :disabled="!e.readable"
            @click="openEntry(e)"
            @dblclick="openEntry(e)"
          >
            <el-icon class="entry-icon"><IconFolder /></el-icon>
            <span class="entry-name">{{ e.name }}</span>
            <span v-if="!e.writable && e.readable" class="entry-badge"
              >只读</span
            >
            <el-icon class="entry-go"><ArrowRight /></el-icon>
          </button>
        </div>

        <!-- 空 -->
        <div v-else-if="!loading" class="empty-dir">未发现可用盘符</div>
      </div>
    </div>

    <template #footer>
      <el-button @click="handleClose">取消</el-button>
      <el-button type="primary" :disabled="!currentPath" @click="confirmSelect">
        <el-icon><Check /></el-icon>
        <span>使用此目录</span>
      </el-button>
    </template>
  </el-dialog>
</template>

<style lang="scss" scoped>
@use '@/styles/variables.scss' as *;

.picker {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.breadcrumbs {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 4px;
  padding: 8px 12px;
  background: var(--surface-2);
  border: 1px solid var(--border-1);
  border-radius: #{$radius-md};
}

.bc-home {
  color: var(--text-3);
}
.bc-sep {
  color: var(--text-3);
  font-size: 12px;
}

.bc-item {
  background: none;
  border: none;
  cursor: pointer;
  color: var(--text-2);
  font-size: 13px;
  font-weight: 500;
  padding: 4px 8px;
  border-radius: 6px;
  transition: all #{$duration-fast} #{$ease-out};

  &:hover {
    background: var(--surface-3);
    color: var(--brand-1);
  }
  &.is-last {
    color: var(--brand-1);
    font-weight: 700;
  }
}

.current-path {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 12px;
}

.cp-label {
  color: var(--text-3);
}

.cp-value {
  font-family: var(--font-mono);
  color: var(--brand-1);
  background: var(--brand-gradient-soft);
  padding: 2px 8px;
  border-radius: 6px;
  word-break: break-all;
}

.content-area {
  min-height: 280px;
  max-height: 50vh;
  overflow-y: auto;
  border: 1px solid var(--border-1);
  border-radius: #{$radius-md};
  background: var(--surface-1);
}

.volume-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(200px, 1fr));
  gap: 10px;
  padding: 12px;
}

.volume-card {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 14px;
  border: 1px solid var(--border-1);
  border-radius: #{$radius-md};
  background: var(--surface-1);
  cursor: pointer;
  text-align: left;
  transition: all #{$duration-base} #{$ease-out};

  &:hover:not(:disabled) {
    border-color: var(--brand-1);
    transform: translateY(-2px);
    box-shadow: var(--shadow-card);
    .volume-icon {
      color: var(--brand-1);
    }
  }
  &:disabled {
    opacity: 0.5;
    cursor: not-allowed;
  }
}

.volume-icon {
  color: var(--text-3);
  transition: color #{$duration-base} #{$ease-out};
}

.volume-meta {
  flex: 1;
  min-width: 0;
}

.volume-name {
  font-weight: 700;
  color: var(--text-1);
  font-size: 14px;
}

.volume-path {
  font-size: 11px;
  color: var(--text-3);
  font-family: var(--font-mono);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.volume-badges {
  display: flex;
  gap: 4px;
}

.vol-badge {
  font-size: 10px;
  padding: 2px 6px;
  border-radius: 4px;
  font-weight: 600;

  &.is-rw {
    color: var(--success-1);
    background: rgba(16, 185, 129, 0.12);
  }
  &.is-ro {
    color: var(--warning-1);
    background: rgba(245, 158, 11, 0.12);
  }
  &.is-readonly {
    color: var(--danger-1);
    background: rgba(239, 68, 68, 0.12);
  }
}

.entries {
  display: flex;
  flex-direction: column;
  padding: 6px;
}

.entry-row {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 9px 12px;
  border: none;
  background: none;
  cursor: pointer;
  border-radius: 8px;
  text-align: left;
  transition: background #{$duration-fast} #{$ease-out};

  &:hover:not(:disabled) {
    background: var(--surface-3);
  }
  &:disabled {
    opacity: 0.5;
    cursor: not-allowed;
  }
}

.entry-icon {
  color: var(--warning-1);
  font-size: 18px;
}

.entry-name {
  flex: 1;
  color: var(--text-1);
  font-size: 13px;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.entry-badge {
  font-size: 10px;
  color: var(--warning-1);
  background: rgba(245, 158, 11, 0.12);
  padding: 2px 6px;
  border-radius: 4px;
}

.entry-go {
  color: var(--text-3);
  font-size: 12px;
}

.empty-dir {
  padding: 40px;
  text-align: center;
  color: var(--text-3);
  font-size: 13px;
}
</style>
