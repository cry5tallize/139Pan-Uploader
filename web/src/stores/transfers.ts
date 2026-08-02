import { computed, ref } from 'vue';
import { defineStore } from 'pinia';
import {
  cancelAllTransfers,
  cancelTransfer,
  clearTerminalTransfers,
  createUpload,
  deleteTransfer,
  fetchTransfer,
  listTransfers,
  moveTransfer,
  pauseAllTransfers,
  pauseTransfer,
  resumeAllTransfers,
  resumeTransfer,
  retryTransfer,
} from '@/api/transfers';
import type { CreateUploadRequest, UploadTask } from '@/types';

export const useTransfersStore = defineStore('transfers', () => {
  const tasks = ref<UploadTask[]>([]);
  const loading = ref(false);
  const submitting = ref(false);
  const drawerVisible = ref(false);
  const actionLoading = ref<Record<string, boolean>>({});
  let snapshotSerial = 0;

  const activeTasks = computed(() =>
    tasks.value.filter((task) =>
      ['queued', 'scanning', 'hashing', 'uploading', 'pausing'].includes(
        task.status,
      ),
    ),
  );
  const pausedTasks = computed(() =>
    tasks.value.filter((task) => task.status === 'paused'),
  );
  const hasActive = computed(() => activeTasks.value.length > 0);
  const byId = computed(() => {
    const result = new Map<string, UploadTask>();
    for (const task of tasks.value) result.set(task.id, task);
    return result;
  });

  function replaceAll(items: UploadTask[]) {
    snapshotSerial++;
    tasks.value = items.map(normalizeTask);
  }

  function upsert(task: UploadTask) {
    const normalized = normalizeTask(task);
    const index = tasks.value.findIndex((item) => item.id === task.id);
    if (index >= 0) tasks.value[index] = normalized;
    else tasks.value.unshift(normalized);
  }

  async function load() {
    const startedAt = snapshotSerial;
    loading.value = true;
    try {
      const response = await listTransfers();
      if (startedAt === snapshotSerial) replaceAll(response.items ?? []);
    } finally {
      loading.value = false;
    }
  }

  async function create(body: CreateUploadRequest): Promise<UploadTask> {
    submitting.value = true;
    try {
      const task = await createUpload(body);
      upsert(task);
      return task;
    } finally {
      submitting.value = false;
    }
  }

  async function cancel(id: string) {
    return withAction(id, async () => {
      await cancelTransfer(id);
      const task = await fetchTransfer(id);
      upsert(task);
      return task;
    });
  }

  async function pause(id: string) {
    return withAction(id, async () => {
      const task = await pauseTransfer(id);
      upsert(task);
      return task;
    });
  }

  async function resume(id: string) {
    return withAction(id, async () => {
      const task = await resumeTransfer(id);
      upsert(task);
      return task;
    });
  }

  async function move(id: string, direction: 'up' | 'down' | 'top') {
    return withAction(id, async () => {
      const task = await moveTransfer(id, { direction });
      upsert(task);
      await load();
      return task;
    });
  }

  async function retry(id: string) {
    return withAction(id, async () => {
      const task = await retryTransfer(id);
      upsert(task);
      return task;
    });
  }

  async function pauseAll() {
    return withAction('__all', async () => {
      const snapshot = await pauseAllTransfers();
      replaceAll(snapshot.items);
    });
  }

  async function resumeAll() {
    return withAction('__all', async () => {
      const snapshot = await resumeAllTransfers();
      replaceAll(snapshot.items);
    });
  }

  async function cancelAll() {
    return withAction('__all', async () => {
      const snapshot = await cancelAllTransfers();
      replaceAll(snapshot.items);
    });
  }

  async function remove(id: string) {
    return withAction(id, async () => {
      const result = await deleteTransfer(id);
      if (result.pending) {
        try {
          upsert(await fetchTransfer(id));
        } catch {
          tasks.value = tasks.value.filter((task) => task.id !== id);
        }
      } else {
        tasks.value = tasks.value.filter((task) => task.id !== id);
      }
      return result;
    });
  }

  async function clearTerminal() {
    const result = await clearTerminalTransfers();
    await load();
    return result;
  }

  async function withAction<T>(
    id: string,
    action: () => Promise<T>,
  ): Promise<T> {
    actionLoading.value = { ...actionLoading.value, [id]: true };
    try {
      return await action();
    } finally {
      const next = { ...actionLoading.value };
      delete next[id];
      actionLoading.value = next;
    }
  }

  return {
    tasks,
    loading,
    submitting,
    drawerVisible,
    actionLoading,
    activeTasks,
    pausedTasks,
    hasActive,
    byId,
    replaceAll,
    upsert,
    load,
    create,
    cancel,
    pause,
    resume,
    move,
    retry,
    pauseAll,
    resumeAll,
    cancelAll,
    remove,
    clearTerminal,
  };
});

function normalizeTask(task: UploadTask): UploadTask {
  return {
    ...task,
    speed: task.speed ?? 0,
    hashSpeed: task.hashSpeed ?? 0,
    confirmedBytes: task.confirmedBytes ?? 0,
    queuedFiles: task.queuedFiles ?? 0,
    activeFiles: task.activeFiles ?? task.currentFiles?.length ?? 0,
    queuePosition: task.queuePosition ?? 0,
    etaSeconds: task.etaSeconds ?? null,
    queueOrder: task.queueOrder ?? 0,
    sources: task.sources ?? [],
    target: task.target ?? { id: '', isDir: true },
    retryable: task.retryable ?? false,
    currentFiles: (task.currentFiles ?? []).map((file) => ({
      ...file,
      speed: file.speed ?? 0,
      phase: file.phase ?? '',
      hashed: file.hashed ?? 0,
      hashSpeed: file.hashSpeed ?? 0,
      confirmed: file.confirmed ?? 0,
      status: file.status ?? '',
    })),
    errors: task.errors ?? [],
  };
}
