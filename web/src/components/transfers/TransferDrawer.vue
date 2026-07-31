<!--
  TransferDrawer：右侧抽屉，展示所有上传任务。
  - 顶部统计：运行中 / 排队 / 已完成 / 失败；
  - 任务列表使用 TransferTaskCard；
  - 空态友好提示。
-->
<script setup lang="ts">
import { computed, ref } from 'vue';
import {
  Close,
  UploadFilled,
  Delete,
  VideoPause,
  VideoPlay,
} from '@element-plus/icons-vue';
import { useTransfersStore } from '@/stores';
import TransferTaskCard from './TransferTaskCard.vue';
import { confirmAction, toastError, toastSuccess } from '@/utils/ui';
import { formatBytes } from '@/utils/format';

const props = defineProps<{ modelValue: boolean }>();
const emit = defineEmits<{ 'update:modelValue': [v: boolean] }>();

const transfers = useTransfersStore();

const visible = computed({
  get: () => props.modelValue,
  set: (v) => emit('update:modelValue', v),
});

const stats = computed(() => {
  const s = { running: 0, queued: 0, paused: 0, failed: 0 };
  for (const t of transfers.tasks) {
    if (t.status === 'queued') s.queued++;
    else if (['scanning', 'hashing', 'uploading', 'pausing'].includes(t.status))
      s.running++;
    else if (t.status === 'paused') s.paused++;
    else if (t.status === 'failed' || t.status === 'partially_failed')
      s.failed++;
  }
  return s;
});

const sorted = computed(() =>
  [...transfers.tasks].sort((a, b) => {
    // 运行中优先，其次按更新时间倒序
    const ar =
      a.status === 'queued' ||
      a.status === 'scanning' ||
      a.status === 'uploading';
    const br =
      b.status === 'queued' ||
      b.status === 'scanning' ||
      b.status === 'uploading';
    if (ar !== br) return ar ? -1 : 1;
    return b.updatedAt.localeCompare(a.updatedAt);
  }),
);

// 前端无法批量清除后端任务（API 未提供），仅做本地视图过滤
const hideTerminal = ref(false);
const terminalCount = computed(
  () =>
    transfers.tasks.filter(
      (t) =>
        t.status === 'completed' ||
        t.status === 'failed' ||
        t.status === 'partially_failed' ||
        t.status === 'cancelled',
    ).length,
);

const filtered = computed(() =>
  hideTerminal.value
    ? sorted.value.filter((t) =>
        [
          'queued',
          'scanning',
          'hashing',
          'uploading',
          'pausing',
          'paused',
        ].includes(t.status),
      )
    : sorted.value,
);
const totalSpeed = computed(() =>
  transfers.tasks.reduce((sum, task) => sum + (task.speed || 0), 0),
);

async function handleClearLocal() {
  if (
    !(await confirmAction('确定永久删除全部已结束任务记录？', '清除已结束任务'))
  )
    return;
  try {
    const result = await transfers.clearTerminal();
    toastSuccess(`已清除 ${result.deleted} 个任务`);
  } catch (e) {
    toastError(e, '清除失败');
  }
}
</script>

<template>
  <el-drawer
    v-model="visible"
    title="传输任务"
    direction="rtl"
    size="460px"
    :with-header="false"
    modal-class="transfer-drawer-modal"
  >
    <div class="drawer">
      <header class="drawer-head">
        <div class="head-left">
          <el-icon class="head-icon" :size="22"><UploadFilled /></el-icon>
          <h2>传输任务</h2>
        </div>
        <el-button text circle @click="visible = false">
          <el-icon><Close /></el-icon>
        </el-button>
      </header>

      <!-- 统计 -->
      <div class="stat-row">
        <div class="stat-pill is-running">
          <span class="pill-num">{{ stats.running }}</span>
          <span class="pill-label">上传中</span>
        </div>
        <div class="stat-pill is-queued">
          <span class="pill-num">{{ stats.queued }}</span>
          <span class="pill-label">排队</span>
        </div>
        <div class="stat-pill is-paused">
          <span class="pill-num">{{ stats.paused }}</span>
          <span class="pill-label">已暂停</span>
        </div>
        <div class="stat-pill is-failed">
          <span class="pill-num">{{ stats.failed }}</span>
          <span class="pill-label">失败</span>
        </div>
      </div>

      <!-- 工具 -->
      <div class="tool-row">
        <el-checkbox v-model="hideTerminal" size="small"
          >仅显示进行中</el-checkbox
        >
        <span class="total-speed">{{ formatBytes(totalSpeed) }}/s</span>
        <el-tooltip content="全部暂停"
          ><el-button size="small" circle @click="transfers.pauseAll()"
            ><el-icon><VideoPause /></el-icon></el-button
        ></el-tooltip>
        <el-tooltip content="全部继续"
          ><el-button size="small" circle @click="transfers.resumeAll()"
            ><el-icon><VideoPlay /></el-icon></el-button
        ></el-tooltip>
        <el-button
          size="small"
          text
          type="info"
          :disabled="!terminalCount"
          @click="handleClearLocal"
        >
          <el-icon><Delete /></el-icon>
          <span>清除已结束</span>
        </el-button>
      </div>

      <!-- 列表 -->
      <div class="task-list">
        <div v-if="!filtered.length" class="empty">
          <EmptyState
            icon="upload"
            icon-size="56"
            title="暂无传输任务"
            description="在本地文件页选择文件后点击「上传到网盘」"
          />
        </div>
        <div v-else class="task-list-inner">
          <TransferTaskCard v-for="t in filtered" :key="t.id" :task="t" />
        </div>
      </div>
    </div>
  </el-drawer>
</template>

<style lang="scss" scoped>
@use '@/styles/variables.scss' as *;

.drawer {
  display: flex;
  flex-direction: column;
  height: 100%;
}

.drawer-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 4px 0 16px;
  border-bottom: 1px solid var(--border-1);

  h2 {
    font-size: 18px;
  }
}

.head-left {
  display: flex;
  align-items: center;
  gap: 10px;
  color: var(--brand-1);
}

.stat-row {
  display: grid;
  grid-template-columns: repeat(4, 1fr);
  gap: 8px;
  margin: 16px 0;
}

.stat-pill {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 2px;
  padding: 10px 4px;
  border-radius: #{$radius-md};
  background: var(--surface-2);
  border: 1px solid var(--border-1);

  &.is-running {
    border-color: rgba(99, 102, 241, 0.3);
    background: var(--brand-gradient-soft);
  }
  &.is-queued {
    border-color: var(--border-1);
  }
  &.is-paused {
    border-color: rgba(245, 158, 11, 0.3);
  }
  &.is-failed {
    border-color: rgba(239, 68, 68, 0.3);
  }
}

.pill-num {
  font-size: 20px;
  font-weight: 800;
  color: var(--text-1);
}

.pill-label {
  font-size: 11px;
  color: var(--text-3);
}

.tool-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 12px;
  padding: 0 2px;
  gap: 6px;
}

.total-speed {
  margin-left: auto;
  font-size: 12px;
  color: var(--text-2);
  font-weight: 600;
}

.task-list {
  flex: 1;
  overflow-y: auto;
  padding-right: 4px;
  margin-right: -4px;
}

.task-list-inner {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.empty {
  padding: 20px 0;
}
</style>

<style lang="scss">
.transfer-drawer-modal .el-drawer__body {
  padding: 20px;
}

@media (max-width: 640px) {
  .transfer-drawer-modal .el-drawer {
    width: 100% !important;
  }
}
</style>
