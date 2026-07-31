/**
 * 云端状态 store：连接状态、容量、自动刷新。
 */

import { defineStore } from 'pinia';
import { ref, computed } from 'vue';
import { fetchCloudStatus, refreshCloud, fetchCloudQuota } from '@/api/cloud';
import type { CloudQuota } from '@/types';

export const useCloudStore = defineStore('cloud', () => {
  const connected = ref<boolean | null>(null);
  const quota = ref<CloudQuota | null>(null);
  const loading = ref(false);
  const statusError = ref('');
  const quotaLoading = ref(false);
  const quotaError = ref('');
  const refreshing = ref(false);

  const usedPercent = computed(() => {
    if (!quota.value || !quota.value.totalBytes) return 0;
    return Math.min(
      100,
      (quota.value.usedBytes / quota.value.totalBytes) * 100,
    );
  });

  async function loadStatus() {
    loading.value = true;
    statusError.value = '';
    try {
      const s = await fetchCloudStatus();
      connected.value = s.connected;
    } catch (e) {
      connected.value = null;
      statusError.value = e instanceof Error ? e.message : '云端状态加载失败';
      throw e;
    } finally {
      loading.value = false;
    }
  }

  async function loadQuota() {
    quotaLoading.value = true;
    quotaError.value = '';
    try {
      quota.value = await fetchCloudQuota();
    } catch (e) {
      quota.value = null;
      quotaError.value = e instanceof Error ? e.message : '容量加载失败';
    } finally {
      quotaLoading.value = false;
    }
  }

  async function refresh() {
    refreshing.value = true;
    try {
      const s = await refreshCloud();
      connected.value = s.connected;
      statusError.value = '';
      await loadQuota();
    } finally {
      refreshing.value = false;
    }
  }

  return {
    connected,
    quota,
    loading,
    statusError,
    quotaLoading,
    quotaError,
    refreshing,
    usedPercent,
    loadStatus,
    loadQuota,
    refresh,
  };
});
