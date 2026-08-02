/**
 * 上传任务状态映射：颜色、文案、是否终态、是否运行中。
 */

import type { TaskStatus } from '@/types';

export interface TaskStatusMeta {
  label: string;
  /** Element Plus tag type 或 'brand' / 'muted' 自定义。 */
  type:
    'primary' | 'success' | 'warning' | 'danger' | 'info' | 'brand' | 'muted';
  color: string; // CSS 颜色，用于进度条与点
  running: boolean;
  terminal: boolean;
}

const MAP: Record<TaskStatus, TaskStatusMeta> = {
  queued: {
    label: '排队中',
    type: 'info',
    color: 'var(--text-3)',
    running: true,
    terminal: false,
  },
  scanning: {
    label: '扫描中',
    type: 'primary',
    color: 'var(--brand-1)',
    running: true,
    terminal: false,
  },
  hashing: {
    label: '校验中',
    type: 'primary',
    color: 'var(--brand-1)',
    running: true,
    terminal: false,
  },
  uploading: {
    label: '上传中',
    type: 'brand',
    color: 'var(--brand-1)',
    running: true,
    terminal: false,
  },
  pausing: {
    label: '暂停中',
    type: 'warning',
    color: 'var(--warning-1)',
    running: true,
    terminal: false,
  },
  paused: {
    label: '已暂停',
    type: 'info',
    color: 'var(--text-2)',
    running: false,
    terminal: false,
  },
  completed: {
    label: '已完成',
    type: 'success',
    color: 'var(--success-1)',
    running: false,
    terminal: true,
  },
  partially_failed: {
    label: '部分失败',
    type: 'warning',
    color: 'var(--warning-1)',
    running: false,
    terminal: true,
  },
  failed: {
    label: '失败',
    type: 'danger',
    color: 'var(--danger-1)',
    running: false,
    terminal: true,
  },
  cancelled: {
    label: '已取消',
    type: 'muted',
    color: 'var(--text-3)',
    running: false,
    terminal: true,
  },
};

export function taskStatusMeta(status: TaskStatus): TaskStatusMeta {
  return MAP[status] ?? MAP.queued;
}

/**
 * 文件级状态映射（UploadTask.currentFiles[].status）。
 * 文件只有 queued/hashing/uploading/completed/failed/cancelled 六种；
 * 未知或缺失（旧数据）时按 queued 兜底展示。
 */
const FILE_MAP: Record<string, TaskStatusMeta> = {
  queued: {
    label: '排队中',
    type: 'info',
    color: 'var(--text-3)',
    running: true,
    terminal: false,
  },
  hashing: {
    label: '校验中',
    type: 'primary',
    color: 'var(--brand-1)',
    running: true,
    terminal: false,
  },
  uploading: {
    label: '上传中',
    type: 'brand',
    color: 'var(--brand-1)',
    running: true,
    terminal: false,
  },
  completed: {
    label: '已完成',
    type: 'success',
    color: 'var(--success-1)',
    running: false,
    terminal: true,
  },
  failed: {
    label: '失败',
    type: 'danger',
    color: 'var(--danger-1)',
    running: false,
    terminal: true,
  },
  cancelled: {
    label: '已取消',
    type: 'muted',
    color: 'var(--text-3)',
    running: false,
    terminal: true,
  },
};

export function fileStatusMeta(status: string): TaskStatusMeta {
  return FILE_MAP[status] ?? FILE_MAP.queued;
}
