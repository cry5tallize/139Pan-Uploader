import { defineStore } from 'pinia';
import { ref } from 'vue';
import {
  createShare,
  deleteShare,
  listShares,
  rotateShareToken,
  updateShare,
} from '@/api/shares';
import type { CloudRef, ShareCreateResponse, ShareRecord } from '@/types';

export const useSharesStore = defineStore('shares', () => {
  const items = ref<ShareRecord[]>([]);
  const loading = ref(false);

  async function load() {
    loading.value = true;
    try {
      items.value = (await listShares()).items;
    } finally {
      loading.value = false;
    }
  }

  async function create(body: { title: string; object?: CloudRef; objects?: Array<{ object: CloudRef; objectName: string; objectSize: number }>; password?: string; expiresAt?: string }) {
    const result = await createShare(body);
    await load();
    return result;
  }

  async function update(id: string, body: { title: string; password?: string; expiresAt?: string; enabled?: boolean }) {
    const result = await updateShare(id, body);
    const index = items.value.findIndex((item) => item.id === id);
    if (index >= 0) items.value[index] = result;
    return result;
  }

  async function remove(id: string) {
    await deleteShare(id);
    items.value = items.value.filter((item) => item.id !== id);
  }

  async function rotate(id: string): Promise<ShareCreateResponse> {
    const result = await rotateShareToken(id);
    const index = items.value.findIndex((item) => item.id === id);
    if (index >= 0) items.value[index] = result.share;
    return result;
  }

  return { items, loading, load, create, update, remove, rotate };
});
