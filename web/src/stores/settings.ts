/**
 * 设置 store：维护 SettingsView 与 revision。
 *
 * revision 规则（BACKEND_API.md "revision 联调规则"）：
 * 1. 页面打开时 GET /settings；
 * 2. 修改时提交当前 revision；
 * 3. 成功后用响应中的新 revision 替换本地值；
 * 4. 收到 409 CONFLICT 时重新 GET /settings 再提交。
 */

import { defineStore } from 'pinia';
import { ref, computed } from 'vue';
import {
  fetchSettings,
  updateUploadSettings,
  updateYun139Credentials,
  addLocalRoot,
  updateLocalRoot,
  removeLocalRoot,
} from '@/api/bootstrap';
import type {
  SettingsView,
  UpdateUploadRequest,
  UpdateYun139Request,
  MutateLocalRootRequest,
  Yun139CredentialsInput,
  LocalRoot,
  RootMode,
} from '@/types';
import { ApiError } from '@/types';

/** 创建空凭据输入（敏感字段初始为空字符串）。 */
export function emptyCredentials(): Yun139CredentialsInput {
  return {
    authorization: '',
    account: '',
    username: '',
    password: '',
    mailCookies: '',
    userDomainId: '',
  };
}

export const useSettingsStore = defineStore('settings', () => {
  const settings = ref<SettingsView | null>(null);
  const loading = ref(false);
  const error = ref<string>('');

  const revision = computed(() => settings.value?.revision ?? 0);
  const localRoots = computed<LocalRoot[]>(
    () => settings.value?.localRoots ?? [],
  );
  const maxConcurrentFiles = computed(
    () => settings.value?.upload.maxConcurrentFiles ?? 2,
  );
  const yun139 = computed(() => settings.value?.yun139);

  /** 拉取最新设置；force 用于 409 冲突后重新加载。 */
  async function load(): Promise<SettingsView> {
    loading.value = true;
    error.value = '';
    try {
      const s = await fetchSettings();
      settings.value = s;
      return s;
    } catch (e) {
      error.value = (e as Error).message;
      throw e;
    } finally {
      loading.value = false;
    }
  }

  /** 通用：执行一次修改操作，处理 409 冲突自动重载后重试一次。 */
  async function mutate(
    op: (rev: number) => Promise<SettingsView>,
    opts: { retryOnConflict?: boolean } = { retryOnConflict: true },
  ): Promise<SettingsView> {
    if (!settings.value) throw new Error('设置尚未加载');
    let rev = settings.value.revision;
    try {
      const s = await op(rev);
      settings.value = s;
      return s;
    } catch (e) {
      if (
        e instanceof ApiError &&
        e.code === 'CONFLICT' &&
        opts.retryOnConflict
      ) {
        // 重新加载后再提交一次
        await load();
        rev = settings.value?.revision ?? rev;
        const s = await op(rev);
        settings.value = s;
        return s;
      }
      throw e;
    }
  }

  /** PATCH /settings/upload */
  async function saveUploadConcurrency(maxConcurrentFiles: number) {
    const body: UpdateUploadRequest = { revision: 0, maxConcurrentFiles };
    return mutate((rev) => {
      body.revision = rev;
      return updateUploadSettings(body);
    });
  }

  /** PATCH /settings/yun139 */
  async function saveYun139Credentials(creds: Yun139CredentialsInput) {
    const body: UpdateYun139Request = { revision: 0, yun139: creds };
    return mutate((rev) => {
      body.revision = rev;
      return updateYun139Credentials(body);
    });
  }

  /** POST /settings/local-roots */
  async function addRoot(name: string, path: string, mode: RootMode) {
    const body: MutateLocalRootRequest = {
      revision: 0,
      root: { name, path, mode },
    };
    return mutate((rev) => {
      body.revision = rev;
      return addLocalRoot(body);
    });
  }

  /** PATCH /settings/local-roots/{id} */
  async function editRoot(
    id: string,
    name: string,
    path: string,
    mode: RootMode,
  ) {
    const body: MutateLocalRootRequest = {
      revision: 0,
      root: { name, path, mode },
    };
    return mutate((rev) => {
      body.revision = rev;
      return updateLocalRoot(id, body);
    });
  }

  /** DELETE /settings/local-roots/{id} */
  async function deleteRoot(id: string) {
    return mutate((rev) => removeLocalRoot(id, rev));
  }

  return {
    settings,
    loading,
    error,
    revision,
    localRoots,
    maxConcurrentFiles,
    yun139,
    load,
    saveUploadConcurrency,
    saveYun139Credentials,
    addRoot,
    editRoot,
    deleteRoot,
  };
});
