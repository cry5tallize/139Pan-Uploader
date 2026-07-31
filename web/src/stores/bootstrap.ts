/**
 * 初始化状态 store。
 *
 * - 启动时调用 fetchBootstrapStatus 判断是否已初始化；
 * - 路由守卫依赖 initialized 决定是否跳转 /setup；
 * - bootstrap 成功后调用 markInitialized 切换状态并加载完整 settings。
 */

import { defineStore } from 'pinia';
import { ref } from 'vue';
import { fetchBootstrapStatus, submitBootstrap } from '@/api/bootstrap';
import type { BootstrapStatus, BootstrapRequest, SettingsView } from '@/types';

export const useBootstrapStore = defineStore('bootstrap', () => {
  const initialized = ref<boolean | null>(null); // null = 加载中
  const configPath = ref<string>('');
  const loading = ref(false);
  const error = ref<string>('');

  /** 拉取初始化状态。 */
  async function load(): Promise<BootstrapStatus> {
    loading.value = true;
    error.value = '';
    try {
      const status = await fetchBootstrapStatus();
      initialized.value = status.initialized;
      configPath.value = status.configPath;
      return status;
    } catch (e) {
      error.value = (e as Error).message;
      initialized.value = null;
      throw e;
    } finally {
      loading.value = false;
    }
  }

  /** 提交 bootstrap 请求，成功后返回 SettingsView。 */
  async function submit(body: BootstrapRequest): Promise<SettingsView> {
    loading.value = true;
    error.value = '';
    try {
      const settings = await submitBootstrap(body);
      initialized.value = true;
      return settings;
    } catch (e) {
      error.value = (e as Error).message;
      throw e;
    } finally {
      loading.value = false;
    }
  }

  function markInitialized() {
    initialized.value = true;
  }

  return {
    initialized,
    configPath,
    loading,
    error,
    load,
    submit,
    markInitialized,
  };
});
