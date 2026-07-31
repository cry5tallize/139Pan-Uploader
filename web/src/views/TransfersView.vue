<!--
  TransfersView：传输任务页面。
  - 顶部统计卡片（运行/排队/已完成/失败）；
  - 任务列表（复用 TransferTaskCard）；
  - 仅显示进行中过滤；
  - 清除已结束。
-->
<script setup lang="ts">
import { computed, onMounted, ref } from 'vue';
import {
  UploadFilled,
  Refresh,
  Delete,
  VideoPause,
  WarningFilled,
  VideoPlay,
  CircleCloseFilled,
} from '@element-plus/icons-vue';
import { useTransfersStore } from '@/stores';
import TransferTaskCard from '@/components/transfers/TransferTaskCard.vue';
import { confirmAction, toastError, toastSuccess } from '@/utils/ui';
import { formatBytes, formatDuration } from '@/utils/format';

const transfers = useTransfersStore();

onMounted(() => {
  // 路由进入时主动同步一次，防止 SSE 未连接
  transfers.load().catch(() => {});
});

const stats = computed(() => {
  const s = {
    running: 0,
    queued: 0,
    paused: 0,
    done: 0,
    failed: 0,
    cancelled: 0,
  };
  for (const t of transfers.tasks) {
    if (['uploading', 'scanning', 'hashing', 'pausing'].includes(t.status))
      s.running++;
    else if (t.status === 'queued') s.queued++;
    else if (t.status === 'paused') s.paused++;
    else if (t.status === 'completed') s.done++;
    else if (t.status === 'failed' || t.status === 'partially_failed')
      s.failed++;
    else if (t.status === 'cancelled') s.cancelled++;
  }
  return s;
});

type FilterMode = 'all' | 'active' | 'queued' | 'paused' | 'failed' | 'done';
const filterMode = ref<FilterMode>('all');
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
  transfers.tasks.filter((task) => {
    if (filterMode.value === 'all') return true;
    if (filterMode.value === 'active')
      return ['scanning', 'hashing', 'uploading', 'pausing'].includes(
        task.status,
      );
    if (filterMode.value === 'queued') return task.status === 'queued';
    if (filterMode.value === 'paused') return task.status === 'paused';
    if (filterMode.value === 'failed')
      return ['failed', 'partially_failed'].includes(task.status);
    return ['completed', 'cancelled'].includes(task.status);
  }),
);

const filterOptions = computed(() => [
  { value: 'all', label: `全部 ${transfers.tasks.length}` },
  { value: 'active', label: `进行中 ${stats.value.running}` },
  { value: 'queued', label: `等待 ${stats.value.queued}` },
  { value: 'paused', label: `暂停 ${stats.value.paused}` },
  { value: 'failed', label: `失败 ${stats.value.failed}` },
  { value: 'done', label: `结束 ${stats.value.done + stats.value.cancelled}` },
]);

async function handleClear() {
  if (!(await confirmAction('确定永久删除全部已结束任务记录？', '清除已结束')))
    return;
  try {
    const result = await transfers.clearTerminal();
    toastSuccess(`已清除 ${result.deleted} 个任务`);
  } catch (e) {
    toastError(e, '清除失败');
  }
}

const statCards = computed(() => [
  {
    label: '活动文件',
    value: transfers.tasks.reduce((sum, task) => sum + task.activeFiles, 0),
    icon: UploadFilled,
    color: 'var(--brand-1)',
    bg: 'var(--brand-gradient-soft)',
  },
  {
    label: '等待文件',
    value: transfers.tasks.reduce((sum, task) => sum + task.queuedFiles, 0),
    icon: VideoPause,
    color: 'var(--text-2)',
    bg: 'var(--surface-3)',
  },
  {
    label: '已暂停',
    value: transfers.pausedTasks.length,
    icon: VideoPause,
    color: 'var(--warning-1)',
    bg: 'rgba(245,158,11,0.1)',
  },
  {
    label: '失败',
    value: stats.value.failed,
    icon: WarningFilled,
    color: 'var(--danger-1)',
    bg: 'rgba(239,68,68,0.1)',
  },
]);
const totalSpeed = computed(() =>
  transfers.tasks.reduce((sum, task) => sum + (task.speed || 0), 0),
);
const totalETA = computed(() => {
  const remaining = transfers.tasks.reduce(
    (sum, task) => sum + Math.max(0, task.totalBytes - task.confirmedBytes),
    0,
  );
  return totalSpeed.value > 0 ? Math.ceil(remaining / totalSpeed.value) : null;
});

async function runGlobal(action: () => Promise<unknown>, message: string) {
  try {
    await action();
  } catch (error) {
    toastError(error, message);
  }
}

async function handleCancelAll() {
  if (!(await confirmAction('确定取消全部未结束任务？', '全部取消'))) return;
  await runGlobal(() => transfers.cancelAll(), '全部取消失败');
}
</script>

<template>
  <div class="transfers-view">
    <!-- 统计卡片 -->
    <div class="stat-grid">
      <div
        v-for="card in statCards"
        :key="card.label"
        class="stat-card glass-card"
        :style="{ background: card.bg }"
      >
        <div class="stat-card-icon" :style="{ color: card.color }">
          <el-icon :size="24"><component :is="card.icon" /></el-icon>
        </div>
        <div class="stat-card-body">
          <div class="stat-card-num brand-text">{{ card.value }}</div>
          <div class="stat-card-label">{{ card.label }}</div>
        </div>
      </div>
    </div>

    <!-- 工具栏 -->
    <div class="toolbar">
      <div class="toolbar-left">
        <el-segmented
          v-model="filterMode"
          :options="filterOptions"
          size="small"
        />
      </div>
      <div class="toolbar-right">
        <span class="total-speed"
          >{{ formatBytes(totalSpeed) }}/s · 剩余
          {{ formatDuration(totalETA) }}</span
        >
        <el-tooltip content="全部暂停">
          <el-button
            size="small"
            circle
            :loading="transfers.actionLoading.__all"
            @click="runGlobal(() => transfers.pauseAll(), '全部暂停失败')"
            ><el-icon><VideoPause /></el-icon
          ></el-button>
        </el-tooltip>
        <el-tooltip content="全部继续">
          <el-button
            size="small"
            circle
            :loading="transfers.actionLoading.__all"
            @click="runGlobal(() => transfers.resumeAll(), '全部继续失败')"
            ><el-icon><VideoPlay /></el-icon
          ></el-button>
        </el-tooltip>
        <el-tooltip content="全部取消">
          <el-button
            size="small"
            circle
            type="danger"
            plain
            :disabled="!transfers.activeTasks.length"
            @click="handleCancelAll"
            ><el-icon><CircleCloseFilled /></el-icon
          ></el-button>
        </el-tooltip>
        <el-button size="small" plain round @click="transfers.load()">
          <el-icon><Refresh /></el-icon>
          <span>刷新</span>
        </el-button>
        <el-button
          size="small"
          type="danger"
          plain
          round
          :disabled="!terminalCount"
          @click="handleClear"
        >
          <el-icon><Delete /></el-icon>
          <span>清除已结束</span>
        </el-button>
      </div>
    </div>

    <!-- 列表 -->
    <div class="task-list">
      <div v-if="!filtered.length" class="empty">
        <EmptyState
          icon="upload"
          icon-size="64"
          title="暂无传输任务"
          description="在本地文件页选择文件后点击「上传到网盘」"
          action-text="去上传文件"
          action-route="/local"
        />
      </div>
      <div v-else class="task-list-inner">
        <TransferTaskCard v-for="t in filtered" :key="t.id" :task="t" />
      </div>
    </div>
  </div>
</template>

<style lang="scss" scoped>
@use '@/styles/variables.scss' as *;

.transfers-view {
  display: flex;
  flex-direction: column;
  gap: 16px;
  max-width: 900px;
  margin: 0 auto;
}

.stat-grid {
  display: grid;
  grid-template-columns: repeat(4, 1fr);
  gap: 12px;
}

.stat-card {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 16px 18px;
  border-radius: #{$radius-md};
  border: 1px solid transparent;
  transition:
    transform 180ms var(--ease-out),
    box-shadow 180ms var(--ease-out),
    border-color 180ms var(--ease-out);

  &:hover {
    transform: translateY(-2px);
    box-shadow: var(--shadow-card);
    border-color: var(--border-1);
  }
}

.stat-card-icon {
  width: 44px;
  height: 44px;
  border-radius: 12px;
  background: var(--surface-1);
  display: grid;
  place-items: center;
  border: 1px solid var(--border-1);
}

.stat-card-num {
  font-size: 28px;
  font-weight: 800;
  line-height: 1;
}

.stat-card-label {
  font-size: 12px;
  color: var(--text-3);
  margin-top: 4px;
}

.toolbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
}

.toolbar-right {
  display: flex;
  align-items: center;
  gap: 8px;
}

.toolbar-left {
  display: flex;
  align-items: center;
  gap: 12px;
  max-width: 100%;
  overflow-x: auto;
}

.total-speed {
  font-size: 12px;
  color: var(--text-2);
  font-weight: 600;
}

.task-list {
  min-height: 200px;
}

.task-list-inner {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.empty {
  padding: 20px 0;
}

@media (max-width: 640px) {
  .stat-grid {
    grid-template-columns: repeat(2, 1fr);
  }

  .toolbar,
  .toolbar-right {
    align-items: stretch;
    flex-direction: column;
  }

  .toolbar-right {
    flex-direction: row;
    flex-wrap: wrap;
  }

  .total-speed {
    flex-basis: 100%;
  }
}
</style>
