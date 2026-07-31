<!--
  CloudDirPicker：浏览 139 网盘目录并选择目标。
  - 列出云端目录（仅目录，过滤文件）；
  - 双击进入子目录；
  - 面包屑导航；
  - 加载更多（cursor 分页）；
  - 选择"上传到此处"后 emit select(CloudRef)。
-->
<script setup lang="ts">
import { ref, watch, computed } from 'vue';
import {
  Cloudy,
  ArrowRight,
  Folder as IconFolder,
  Check,
  Refresh,
} from '@element-plus/icons-vue';
import { listCloudEntries, CLOUD_ROOT_ID, cloudRef } from '@/api/cloud';
import type { CloudEntry, CloudRef } from '@/types';
import { toastError } from '@/utils/ui';

const props = withDefaults(
  defineProps<{ modelValue: boolean; submitting?: boolean }>(),
  { submitting: false },
);
const emit = defineEmits<{
  'update:modelValue': [v: boolean];
  select: [target: CloudRef];
}>();

const visible = computed({
  get: () => props.modelValue,
  set: (v) => emit('update:modelValue', v),
});

interface Crumb {
  name: string;
  id: string;
}

const currentId = ref<string>(CLOUD_ROOT_ID);
const currentName = ref<string>('个人网盘');
const entries = ref<CloudEntry[]>([]);
const breadcrumbs = ref<Crumb[]>([{ name: '个人网盘', id: CLOUD_ROOT_ID }]);
const loading = ref(false);
const loadError = ref('');
const nextCursor = ref<string>('');
const complete = ref(false);
let listRequestId = 0;

watch(visible, async (v) => {
  if (v) {
    // 每次打开重置到根
    currentId.value = CLOUD_ROOT_ID;
    currentName.value = '个人网盘';
    breadcrumbs.value = [{ name: '个人网盘', id: CLOUD_ROOT_ID }];
    await loadEntries(true);
  } else {
    listRequestId += 1;
    loading.value = false;
  }
});

async function loadEntries(reset = false) {
  const requestId = ++listRequestId;
  const parentId = currentId.value;
  const cursor = reset ? undefined : nextCursor.value;
  loading.value = true;
  loadError.value = '';
  if (reset) {
    entries.value = [];
    nextCursor.value = '';
    complete.value = false;
  }
  try {
    const res = await listCloudEntries({
      parentId,
      cursor,
      pageSize: 100,
    });
    if (requestId !== listRequestId || currentId.value !== parentId) return;
    const dirs = (res.items ?? []).filter((e) => e.isDir);
    entries.value = reset ? dirs : [...entries.value, ...dirs];
    nextCursor.value = res.nextCursor ?? '';
    complete.value = !!res.complete || !nextCursor.value;
  } catch (e) {
    if (requestId === listRequestId && currentId.value === parentId) {
      loadError.value = e instanceof Error ? e.message : '加载云端目录失败';
      toastError(e, '加载云端目录失败');
    }
  } finally {
    if (requestId === listRequestId) loading.value = false;
  }
}

async function openDir(e: CloudEntry) {
  currentId.value = e.id;
  currentName.value = e.name;
  breadcrumbs.value.push({ name: e.name, id: e.id });
  await loadEntries(true);
}

async function jumpTo(idx: number) {
  breadcrumbs.value = breadcrumbs.value.slice(0, idx + 1);
  currentId.value = breadcrumbs.value[idx].id;
  currentName.value = breadcrumbs.value[idx].name;
  await loadEntries(true);
}

function confirmSelect() {
  emit('select', cloudRef(currentId.value, true));
}

const dirsOnly = computed(() => entries.value);
</script>

<template>
  <el-dialog
    v-model="visible"
    title="选择上传目标"
    width="min(640px, calc(100vw - 24px))"
    align-center
    :close-on-click-modal="false"
  >
    <div class="picker">
      <div class="breadcrumbs">
        <el-icon class="bc-home"><Cloudy /></el-icon>
        <template v-for="(bc, i) in breadcrumbs" :key="bc.id">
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

      <div class="target-hint">
        将上传到：<code>{{ currentName }}</code>
      </div>

      <div v-loading="loading" class="content-area">
        <div v-if="loadError && !loading" class="picker-error" role="alert">
          <span>{{ loadError }}</span>
          <el-button size="small" :icon="Refresh" @click="loadEntries(true)">
            重试
          </el-button>
        </div>
        <div v-else-if="!dirsOnly.length && !loading" class="empty-dir">
          此目录没有子目录
        </div>
        <button
          v-for="e in dirsOnly"
          :key="e.id"
          type="button"
          class="entry-row"
          @click="openDir(e)"
        >
          <el-icon class="entry-icon"><IconFolder /></el-icon>
          <span class="entry-name" :title="e.name">{{ e.name }}</span>
          <el-icon class="entry-go"><ArrowRight /></el-icon>
        </button>

        <button
          v-if="!complete && !loading && !loadError"
          type="button"
          class="load-more"
          @click="loadEntries(false)"
        >
          加载更多
        </button>
      </div>
    </div>

    <template #footer>
      <el-button @click="visible = false">取消</el-button>
      <el-button
        type="primary"
        :loading="submitting"
        :disabled="loading"
        @click="confirmSelect"
      >
        <el-icon><Check /></el-icon>
        <span>上传到此处</span>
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
  color: var(--brand-1);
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
  max-width: 180px;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
  transition: all #{$duration-fast} #{$ease-out};

  &:hover {
    background: var(--surface-3);
    color: var(--brand-1);
  }
  &.is-last {
    color: var(--text-1);
    font-weight: 700;
  }
}

.target-hint {
  font-size: 13px;
  color: var(--text-2);

  code {
    color: var(--brand-1);
    background: var(--brand-gradient-soft);
    padding: 2px 8px;
    border-radius: 6px;
    font-family: var(--font-mono);
    font-weight: 600;
  }
}

.content-area {
  min-height: 280px;
  max-height: 50vh;
  overflow-y: auto;
  border: 1px solid var(--border-1);
  border-radius: #{$radius-md};
  background: var(--surface-1);
  padding: 6px;
}

.entry-row {
  display: flex;
  align-items: center;
  gap: 10px;
  width: 100%;
  padding: 9px 12px;
  border: none;
  background: none;
  cursor: pointer;
  border-radius: 8px;
  text-align: left;
  transition: background #{$duration-fast} #{$ease-out};

  &:hover {
    background: var(--surface-3);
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

.picker-error {
  min-height: 268px;
  padding: 32px;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 12px;
  color: var(--danger-1);
  font-size: 13px;
  text-align: center;

  span {
    overflow-wrap: anywhere;
  }
}

.load-more {
  display: block;
  width: 100%;
  margin-top: 6px;
  padding: 10px;
  border: none;
  background: var(--surface-2);
  color: var(--brand-1);
  font-size: 12px;
  font-weight: 600;
  cursor: pointer;
  border-radius: 8px;

  &:hover {
    background: var(--surface-3);
  }
}

@media (max-width: 640px) {
  .content-area {
    min-height: 240px;
    max-height: 55vh;
  }

  .entry-row {
    min-height: 48px;
  }
}
</style>
