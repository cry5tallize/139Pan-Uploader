<!--
  TransferTaskCard：单个上传任务卡片。
  - 状态徽章 + 进度条 + 文件统计 + 当前上传文件列表 + 错误列表 + 取消按钮；
  - 终态任务可折叠为单行。
-->
<script setup lang="ts">
import { computed, ref } from 'vue';
import {
  ArrowDown,
  ArrowUp,
  CaretRight,
  CircleCloseFilled,
  Delete,
  RefreshRight,
  Top,
  VideoPause,
  VideoPlay,
} from '@element-plus/icons-vue';
import type { UploadTask } from '@/types';
import { useTransfersStore } from '@/stores';
import {
  formatBytes,
  formatDuration,
  formatPercent,
  formatRelative,
} from '@/utils/format';
import { taskStatusMeta, fileStatusMeta } from '@/utils/task-status';
import { toastError, confirmAction } from '@/utils/ui';

const props = defineProps<{ task: UploadTask }>();

/** 展开详情时最多展示的文件行数，超出部分折叠提示。 */
const FILE_DISPLAY_LIMIT = 200;

const transfers = useTransfersStore();
const expanded = ref(false);

const meta = computed(() => taskStatusMeta(props.task.status));
const progress = computed(() =>
  formatPercent(props.task.confirmedBytes, props.task.totalBytes),
);
const sentProgress = computed(() =>
  formatPercent(props.task.uploadedBytes, props.task.totalBytes),
);
const createdAtRel = computed(() => formatRelative(props.task.createdAt));
const updatedAtRel = computed(() => formatRelative(props.task.updatedAt));
const currentFiles = computed(() => props.task.currentFiles ?? []);
const shownFiles = computed(() =>
  currentFiles.value.slice(0, FILE_DISPLAY_LIMIT).map((file) => ({
    file,
    meta: fileStatusMeta(file.status ?? ''),
  })),
);
const hashProgress = computed(() => {
  // 只按“校验中”的文件累计，避免被排队/已完成文件稀释
  const hashing = currentFiles.value.filter(
    (file) => file.status === 'hashing',
  );
  const total = hashing.reduce((sum, file) => sum + file.size, 0);
  const hashed = hashing.reduce((sum, file) => sum + file.hashed, 0);
  return formatPercent(hashed, total);
});
const visibleProgress = computed(() =>
  props.task.status === 'hashing' ? hashProgress.value : progress.value,
);
const errors = computed(() => props.task.errors ?? []);

const showDetails = computed(() => expanded.value || meta.value.running);
const busy = computed(() => !!transfers.actionLoading[props.task.id]);
const sourceSummary = computed(() => {
  const sources = props.task.sources ?? [];
  if (!sources.length) return `任务 ${props.task.id.slice(0, 8)}`;
  const first = sources[0].path?.split('/').filter(Boolean).pop() || '根目录';
  return sources.length > 1 ? `${first} 等 ${sources.length} 项` : first;
});
const canPause = computed(() =>
  ['queued', 'scanning', 'hashing', 'uploading'].includes(props.task.status),
);
const canResume = computed(() =>
  ['pausing', 'paused'].includes(props.task.status),
);
const canMove = computed(() => !meta.value.terminal);

async function runAction(action: () => Promise<unknown>, message: string) {
  try {
    await action();
  } catch (error) {
    toastError(error, message);
  }
}

async function handleCancel() {
  if (
    !(await confirmAction(
      '确定取消此上传任务？已上传完成的文件不会回滚。',
      '取消任务',
    ))
  )
    return;
  try {
    await transfers.cancel(props.task.id);
  } catch (e) {
    toastError(e, '取消失败');
  }
}

async function handleRetry() {
  await runAction(() => transfers.retry(props.task.id), '重试失败');
}

async function handleDelete() {
  if (!(await confirmAction('确定永久删除此任务记录？', '删除任务'))) return;
  try {
    await transfers.remove(props.task.id);
  } catch (e) {
    toastError(e, '删除失败');
  }
}
</script>

<template>
  <article class="task-card" :class="`is-${task.status}`">
    <header
      class="task-head"
      role="button"
      tabindex="0"
      :aria-expanded="expanded"
      @click="expanded = !expanded"
      @keydown.enter="expanded = !expanded"
      @keydown.space.prevent="expanded = !expanded"
    >
      <div class="task-head-left">
        <span class="status-dot" :style="{ background: meta.color }" />
        <div class="task-title">
          <span class="task-id" :title="task.id">{{ sourceSummary }}</span>
          <span
            class="task-status-tag"
            :style="{
              color: meta.color,
              background: `color-mix(in srgb, ${meta.color} 12%, transparent)`,
              borderColor: `color-mix(in srgb, ${meta.color} 30%, transparent)`,
            }"
          >
            {{ meta.label }}
          </span>
          <span v-if="task.queuePosition" class="queue-position"
            >队列 #{{ task.queuePosition }}</span
          >
        </div>
      </div>
      <div class="task-head-right">
        <span class="task-time" :title="`更新于 ${updatedAtRel}`">{{
          createdAtRel
        }}</span>
        <el-icon class="expand-icon" :class="{ 'is-open': expanded }">
          <CaretRight />
        </el-icon>
      </div>
    </header>

    <!-- 进度 -->
    <div class="progress-row">
      <div class="progress-bar">
        <div
          class="progress-fill is-sent"
          :style="{
            width: `${task.status === 'hashing' ? hashProgress : sentProgress}%`,
          }"
        />
        <div
          class="progress-fill is-confirmed"
          :style="{ width: `${progress}%`, background: meta.color }"
        />
      </div>
      <span class="progress-pct">{{ visibleProgress }}%</span>
    </div>

    <!-- 统计 -->
    <div class="stats">
      <div class="stat">
        <span class="stat-label">文件</span>
        <span class="stat-value"
          >{{ task.completedFiles }} / {{ task.totalFiles }}</span
        >
      </div>
      <div class="stat">
        <span class="stat-label">活动 / 等待</span>
        <span class="stat-value"
          >{{ task.activeFiles }} / {{ task.queuedFiles }}</span
        >
      </div>
      <div class="stat">
        <span class="stat-label">已发送</span>
        <span class="stat-value"
          >{{ formatBytes(task.uploadedBytes) }} /
          {{ formatBytes(task.totalBytes) }}</span
        >
      </div>
      <div class="stat">
        <span class="stat-label">已确认</span>
        <span class="stat-value">{{
          formatBytes(task.confirmedBytes || 0)
        }}</span>
      </div>
      <div class="stat">
        <span class="stat-label">速度</span>
        <span class="stat-value">{{ formatBytes(task.speed || 0) }}/s</span>
      </div>
      <div v-if="task.status === 'hashing' || task.hashSpeed" class="stat">
        <span class="stat-label">校验速度</span>
        <span class="stat-value">{{ formatBytes(task.hashSpeed || 0) }}/s</span>
      </div>
      <div class="stat">
        <span class="stat-label">预计剩余</span>
        <span class="stat-value">{{ formatDuration(task.etaSeconds) }}</span>
      </div>
      <div v-if="task.failedFiles > 0" class="stat is-fail">
        <span class="stat-label">失败</span>
        <span class="stat-value">{{ task.failedFiles }}</span>
      </div>
      <div class="stat-actions" @click.stop>
        <el-button
          v-if="canPause"
          size="small"
          type="primary"
          plain
          :loading="busy"
          @click="runAction(() => transfers.pause(task.id), '暂停失败')"
          ><el-icon><VideoPause /></el-icon><span>暂停</span></el-button
        >
        <el-button
          v-if="canResume"
          size="small"
          type="primary"
          :loading="busy"
          @click="runAction(() => transfers.resume(task.id), '继续失败')"
          ><el-icon><VideoPlay /></el-icon><span>继续</span></el-button
        >
        <template v-if="canMove">
          <el-tooltip content="置顶"
            ><el-button
              size="small"
              circle
              :disabled="busy"
              @click="
                runAction(() => transfers.move(task.id, 'top'), '调整顺序失败')
              "
              ><el-icon><Top /></el-icon></el-button
          ></el-tooltip>
          <el-tooltip content="上移"
            ><el-button
              size="small"
              circle
              :disabled="busy"
              @click="
                runAction(() => transfers.move(task.id, 'up'), '调整顺序失败')
              "
              ><el-icon><ArrowUp /></el-icon></el-button
          ></el-tooltip>
          <el-tooltip content="下移"
            ><el-button
              size="small"
              circle
              :disabled="busy"
              @click="
                runAction(() => transfers.move(task.id, 'down'), '调整顺序失败')
              "
              ><el-icon><ArrowDown /></el-icon></el-button
          ></el-tooltip>
          <el-tooltip content="取消"
            ><el-button
              size="small"
              type="danger"
              plain
              circle
              :disabled="busy"
              @click="handleCancel"
              ><el-icon><CircleCloseFilled /></el-icon></el-button
          ></el-tooltip>
        </template>
        <el-button
          v-if="task.retryable"
          size="small"
          type="warning"
          plain
          :loading="busy"
          @click="handleRetry"
          ><el-icon><RefreshRight /></el-icon><span>重试</span></el-button
        >
        <el-tooltip v-if="meta.terminal" content="删除任务"
          ><el-button
            size="small"
            type="danger"
            plain
            circle
            :disabled="busy"
            @click="handleDelete"
            ><el-icon><Delete /></el-icon></el-button
        ></el-tooltip>
      </div>
    </div>

    <!-- 当前文件 + 错误 -->
    <Transition name="list-stagger">
      <div
        v-if="showDetails && (currentFiles.length || errors.length)"
        class="details"
      >
        <div v-if="currentFiles.length" class="detail-section">
          <div class="detail-title">文件清单 ({{ currentFiles.length }})</div>
          <div v-for="(item, i) in shownFiles" :key="i" class="current-file">
            <span class="current-name" :title="item.file.name">{{ item.file.name }}</span>
            <span
              class="file-status-tag"
              :style="{
                color: item.meta.color,
                background: `color-mix(in srgb, ${item.meta.color} 12%, transparent)`,
                borderColor: `color-mix(in srgb, ${item.meta.color} 30%, transparent)`,
              }"
              >{{ item.meta.label }}</span
            >
            <div class="current-progress">
              <div class="current-progress-bar">
                <div
                  class="current-progress-fill"
                  :style="{ width: `${formatPercent(item.file.completed, item.file.size)}%` }"
                />
              </div>
              <span class="current-progress-text">
                <template v-if="item.file.status === 'queued'">等待中</template>
                <template v-else-if="item.file.status === 'completed'">已完成</template>
                <template v-else-if="item.file.status === 'failed'">上传失败</template>
                <template v-else-if="item.file.status === 'cancelled'">已取消</template>
                <template v-else-if="item.file.phase === 'hashing'">
                  校验中 {{ formatBytes(item.file.hashed) }} /
                  {{ formatBytes(item.file.size) }} ·
                  {{ formatBytes(item.file.hashSpeed || 0) }}/s
                </template>
                <template v-else>
                  已发送 {{ formatBytes(item.file.completed) }} /
                  {{ formatBytes(item.file.size) }} · 已确认
                  {{ formatBytes(item.file.confirmed || 0) }} ·
                  {{ formatBytes(item.file.speed || 0) }}/s
                </template>
              </span>
            </div>
          </div>
          <div
            v-if="currentFiles.length > FILE_DISPLAY_LIMIT"
            class="error-more"
          >
            …还有 {{ currentFiles.length - FILE_DISPLAY_LIMIT }} 项未展示
          </div>
        </div>
        <div v-if="errors.length" class="detail-section">
          <div class="detail-title is-error">
            失败列表 ({{ errors.length }})
          </div>
          <div
            v-for="(err, i) in errors.slice(0, 20)"
            :key="i"
            class="error-item"
          >
            <span class="error-path" :title="err.path">{{ err.path }}</span>
            <span class="error-msg">{{ err.message }}</span>
          </div>
          <div v-if="errors.length > 20" class="error-more">
            …还有 {{ errors.length - 20 }} 条
          </div>
        </div>
      </div>
    </Transition>
  </article>
</template>

<style lang="scss" scoped>
@use '@/styles/variables.scss' as *;

.task-card {
  background: var(--surface-1);
  border: 1px solid var(--border-1);
  border-radius: #{$radius-md};
  padding: 14px 16px;
  transition: all #{$duration-base} #{$ease-out};

  &:hover {
    border-color: var(--border-2);
    box-shadow: var(--shadow-card);
    transform: translateY(-1px);
  }

  &.is-completed {
    border-left: 3px solid var(--success-1);
  }
  &.is-failed {
    border-left: 3px solid var(--danger-1);
  }
  &.is-partially_failed {
    border-left: 3px solid var(--warning-1);
  }
  &.is-cancelled {
    border-left: 3px solid var(--text-3);
  }
  &.is-uploading,
  &.is-scanning,
  &.is-hashing,
  &.is-queued,
  &.is-pausing {
    border-left: 3px solid var(--brand-1);
  }
  &.is-paused {
    border-left: 3px solid var(--text-3);
  }
}

.task-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  cursor: pointer;
  user-select: none;

  &:focus-visible {
    outline: 2px solid var(--brand-1);
    outline-offset: 4px;
  }
}

.task-head-left {
  display: flex;
  align-items: center;
  gap: 10px;
}

.status-dot {
  width: 8px;
  height: 8px;
  border-radius: 50%;
  flex-shrink: 0;
}

.is-uploading .status-dot,
.is-scanning .status-dot,
.is-hashing .status-dot,
.is-queued .status-dot {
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
    opacity: 0.6;
  }
}

.task-title {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
}

.task-id {
  font-family: var(--font-mono);
  font-size: 12px;
  color: var(--text-2);
  font-weight: 600;
  max-width: 320px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.queue-position {
  font-size: 10px;
  color: var(--text-3);
  white-space: nowrap;
}

.task-status-tag {
  font-size: 11px;
  font-weight: 700;
  padding: 2px 8px;
  border-radius: 6px;
  border: 1px solid;
}

.task-head-right {
  display: flex;
  align-items: center;
  gap: 8px;
  color: var(--text-3);
  font-size: 12px;
}

.expand-icon {
  transition: transform #{$duration-base} #{$ease-out};
  &.is-open {
    transform: rotate(90deg);
  }
}

.progress-row {
  display: flex;
  align-items: center;
  gap: 10px;
  margin: 12px 0 10px;
}

.progress-bar {
  flex: 1;
  height: 6px;
  border-radius: 3px;
  background: var(--surface-3);
  overflow: hidden;
  position: relative;
}

.progress-fill {
  position: absolute;
  inset: 0 auto 0 0;
  height: 100%;
  border-radius: 3px;
  transition: width 320ms var(--ease-out);
  background-size: 200% 100%;
  animation: gradient-shift 2s linear infinite;
}

.progress-fill.is-sent {
  background: color-mix(in srgb, var(--brand-1) 28%, transparent);
  animation: none;
}

.progress-fill.is-confirmed {
  z-index: 1;
}

.progress-pct {
  font-size: 12px;
  font-weight: 700;
  color: var(--text-1);
  min-width: 42px;
  text-align: right;
}

.stats {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 16px;
}

.stat {
  display: flex;
  flex-direction: column;
  line-height: 1.2;

  &.is-fail .stat-value {
    color: var(--danger-1);
  }
}

.stat-label {
  font-size: 10px;
  color: var(--text-3);
  text-transform: uppercase;
  letter-spacing: 0.06em;
}

.stat-value {
  font-size: 13px;
  font-weight: 700;
  color: var(--text-1);
}

.stat-actions {
  margin-left: auto;
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;

  .el-button:hover {
    animation: shake 360ms var(--ease-out);
  }
}

@media (max-width: 640px) {
  .task-card {
    padding: 12px;
  }

  .task-head-right .task-time {
    display: none;
  }

  .task-id {
    max-width: 150px;
  }

  .stats {
    gap: 10px 14px;
  }

  .stat-actions {
    flex-basis: 100%;
    margin-left: 0;
  }

  .current-file,
  .current-progress {
    align-items: stretch;
    flex-direction: column;
  }

  .current-name {
    flex-basis: auto;
  }

  .current-progress-text {
    white-space: normal;
  }
}

.details {
  margin-top: 12px;
  padding-top: 12px;
  border-top: 1px dashed var(--border-1);
  display: flex;
  flex-direction: column;
  gap: 12px;
  overflow: hidden;
}

.detail-title {
  font-size: 11px;
  font-weight: 700;
  color: var(--text-3);
  text-transform: uppercase;
  letter-spacing: 0.06em;
  margin-bottom: 6px;

  &.is-error {
    color: var(--danger-1);
  }
}

.current-file {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 4px 0;
}

.file-status-tag {
  flex: 0 0 auto;
  font-size: 10px;
  font-weight: 700;
  padding: 1px 6px;
  border-radius: 999px;
  border: 1px solid;
  white-space: nowrap;
}

.current-name {
  flex: 0 0 30%;
  font-size: 12px;
  color: var(--text-1);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.current-progress {
  flex: 1;
  display: flex;
  align-items: center;
  gap: 8px;
}

.current-progress-bar {
  flex: 1;
  height: 4px;
  border-radius: 2px;
  background: var(--surface-3);
  overflow: hidden;
}

.current-progress-fill {
  height: 100%;
  background: var(--brand-gradient);
  background-size: 200% 100%;
  animation: gradient-shift 2s linear infinite;
  transition: width 240ms var(--ease-out);
}

.current-progress-text {
  font-size: 11px;
  color: var(--text-3);
  white-space: nowrap;
}

.error-item {
  display: flex;
  align-items: baseline;
  gap: 8px;
  padding: 2px 0;
  font-size: 12px;
}

.error-path {
  color: var(--text-1);
  font-family: var(--font-mono);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.error-msg {
  color: var(--danger-1);
  margin-left: auto;
  white-space: nowrap;
}

.error-more {
  font-size: 11px;
  color: var(--text-3);
  margin-top: 4px;
}
</style>
