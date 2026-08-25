<script setup lang="ts">
import { computed, onMounted, ref } from 'vue';
import { ArrowLeft, Close, CopyDocument, Delete, Document, Edit, Folder, Link, Share } from '@element-plus/icons-vue';
import { useSharesStore } from '@/stores';
import { createShare } from '@/api/shares';
import { CLOUD_ROOT_ID, listCloudEntries } from '@/api/cloud';
import { copyOrShow, toastError, toastSuccess, confirmAction } from '@/utils/ui';
import type { ShareRecord } from '@/types';
import type { CloudEntry } from '@/types';
import { formatBytes, formatDateTime } from '@/utils/format';

const shares = useSharesStore();
const createVisible = ref(false);
const title = ref('');
const password = ref('');
const expiresAt = ref('');
const selectedObjects = ref<CloudEntry[]>([]);
const createdURL = ref('');
const visiblePasswords = ref<string[]>([]);
const editVisible = ref(false);
const editingShare = ref<ShareRecord>();
const editPassword = ref('');
const editPasswordTouched = ref(false);
const editRemovePassword = ref(false);
const editExpiresAt = ref<Date | null>(null);
const editSaving = ref(false);
const pickerVisible = ref(false);
const pickerLoading = ref(false);
const pickerEntries = ref<CloudEntry[]>([]);
const pickerParent = ref(CLOUD_ROOT_ID);
const pickerPath = ref<{ id: string; name: string }[]>([]);

const shareCountText = computed(() => `${shares.items.length} 个分享`);
const allPickerEntriesSelected = computed(() =>
  pickerEntries.value.length > 0 && pickerEntries.value.every((item) => isObjectSelected(item.id)),
);

onMounted(() => shares.load().catch((error) => toastError(error, '加载分享失败')));

function openCreate() {
  title.value = '';
  password.value = '';
  expiresAt.value = '';
  selectedObjects.value = [];
  createVisible.value = true;
}

async function openPicker() {
  pickerVisible.value = true;
  pickerParent.value = CLOUD_ROOT_ID;
  pickerPath.value = [];
  await loadPicker();
}

async function loadPicker() {
  pickerLoading.value = true;
  try {
    pickerEntries.value = (await listCloudEntries({ parentId: pickerParent.value, pageSize: 200 })).items;
  } catch (error) {
    toastError(error, '加载个人网盘失败');
  } finally {
    pickerLoading.value = false;
  }
}

async function enterPickerFolder(entry: CloudEntry) {
  pickerPath.value.push({ id: pickerParent.value, name: entry.name });
  pickerParent.value = entry.id;
  await loadPicker();
}

async function pickerBack() {
  const previous = pickerPath.value.pop();
  pickerParent.value = previous?.id || CLOUD_ROOT_ID;
  await loadPicker();
}

function isObjectSelected(id: string) {
  return selectedObjects.value.some((item) => item.id === id);
}

function toggleObject(entry: CloudEntry) {
  if (isObjectSelected(entry.id)) {
    selectedObjects.value = selectedObjects.value.filter((item) => item.id !== entry.id);
    return;
  }
  if (selectedObjects.value.some((item) => item.name === entry.name)) {
    ElMessage.warning(`已选择同名对象“${entry.name}”，请只保留其中一个`);
    return;
  }
  selectedObjects.value = [...selectedObjects.value, entry];
}

function removeObject(id: string) {
  selectedObjects.value = selectedObjects.value.filter((item) => item.id !== id);
}

function togglePickerPage() {
  if (allPickerEntriesSelected.value) {
    const currentIDs = new Set(pickerEntries.value.map((item) => item.id));
    selectedObjects.value = selectedObjects.value.filter((item) => !currentIDs.has(item.id));
    return;
  }
  const selectedIDs = new Set(selectedObjects.value.map((item) => item.id));
  const selectedNames = new Set(selectedObjects.value.map((item) => item.name));
  let skipped = 0;
  const additions = pickerEntries.value.filter((item) => {
    if (selectedIDs.has(item.id)) return false;
    if (selectedNames.has(item.name)) {
      skipped++;
      return false;
    }
    selectedIDs.add(item.id);
    selectedNames.add(item.name);
    return true;
  });
  selectedObjects.value = [...selectedObjects.value, ...additions];
  if (skipped) ElMessage.warning(`已跳过 ${skipped} 个同名对象`);
}

async function submitCreate() {
  if (!selectedObjects.value.length || !title.value.trim()) {
    ElMessage.warning('请填写分享标题并至少选择一个分享对象');
    return;
  }
  try {
    const result = await createShare({
      title: title.value.trim(),
      objects: selectedObjects.value.map((item) => ({
        object: { id: item.id, isDir: item.isDir },
        objectName: item.name,
        objectSize: item.size,
      })),
      password: password.value || undefined,
      expiresAt: expiresAt.value ? new Date(expiresAt.value).toISOString() : undefined,
    });
    await shares.load();
    createdURL.value = `${window.location.origin}${result.url}`;
    createVisible.value = false;
    await copyURL(createdURL.value);
  } catch (error) {
    toastError(error, '创建分享失败');
  }
}

async function copyURL(url: string) {
  await copyOrShow(url);
}

async function toggle(item: ShareRecord) {
  try {
    await shares.update(item.id, { title: item.title, enabled: !item.enabled });
    toastSuccess(item.enabled ? '分享已启用' : '分享已禁用');
  } catch (error) { toastError(error, '更新分享失败'); }
}

function rowShare(row: unknown) {
  return row as ShareRecord;
}

function togglePassword(id: string) {
  visiblePasswords.value = visiblePasswords.value.includes(id)
    ? visiblePasswords.value.filter((item) => item !== id)
    : [...visiblePasswords.value, id];
}

function openEdit(item: ShareRecord) {
  editingShare.value = item;
  editPassword.value = item.password || '';
  editPasswordTouched.value = false;
  editRemovePassword.value = false;
  editExpiresAt.value = item.expiresAt ? new Date(item.expiresAt) : null;
  editVisible.value = true;
}

function markEditPasswordTouched() {
  editPasswordTouched.value = true;
}

function disablePastDates(date: Date) {
  const today = new Date();
  today.setHours(0, 0, 0, 0);
  return date.getTime() < today.getTime();
}

async function submitEdit() {
  const item = editingShare.value;
  if (!item) return;
  if (editExpiresAt.value && editExpiresAt.value.getTime() <= Date.now()) {
    ElMessage.warning('过期时间必须晚于当前时间');
    return;
  }
  const body: { title: string; password?: string; expiresAt: string } = {
    title: item.title,
    expiresAt: editExpiresAt.value ? editExpiresAt.value.toISOString() : '',
  };
  if (editRemovePassword.value) body.password = '';
  else if (editPasswordTouched.value) body.password = editPassword.value;

  editSaving.value = true;
  try {
    await shares.update(item.id, body);
    editVisible.value = false;
    toastSuccess('分享设置已更新');
  } catch (error) {
    toastError(error, '更新分享失败');
  } finally {
    editSaving.value = false;
  }
}

async function remove(item: ShareRecord) {
  if (!(await confirmAction(`确定删除“${item.title}”吗？旧链接会立即失效。`, '删除分享'))) return;
  try { await shares.remove(item.id); toastSuccess('分享已删除'); }
  catch (error) { toastError(error, '删除分享失败'); }
}

async function rotate(item: ShareRecord) {
  if (item.url && !item.url.endsWith('/s/')) {
    await copyURL(`${window.location.origin}${item.url}`);
    return;
  }
  try {
    const result = await shares.rotate(item.id);
    await copyURL(`${window.location.origin}${result.url}`);
  } catch (error) { toastError(error, '重新生成链接失败'); }
}
</script>

<template>
  <div class="shares-view">
    <section class="page-head glass-card">
      <div><div class="eyebrow">SHARE MANAGEMENT</div><h2>应用分享</h2><p>通过应用生成的链接分享 139 个人网盘内容。</p></div>
      <div class="head-actions"><span class="count">{{ shareCountText }}</span><el-button type="primary" :icon="Share" @click="openCreate">创建分享</el-button></div>
    </section>

    <section class="table-card glass-card">
      <el-table v-loading="shares.loading" :data="shares.items" row-key="id">
        <el-table-column label="内容" min-width="220"><template #default="{ row }"><strong>{{ row.title }}</strong><small>{{ row.objects?.length > 1 ? `${row.objects.length} 个对象` : row.objectName }}</small></template></el-table-column>
        <el-table-column label="类型" width="90"><template #default="{ row }">{{ row.objects?.length > 1 ? '多项' : (row.isDir ? '文件夹' : '文件') }}</template></el-table-column>
        <el-table-column label="访问密码" min-width="170"><template #default="{ row }"><span v-if="!row.hasPassword">无密码</span><div v-else class="password-cell"><code>{{ row.password ? (visiblePasswords.includes(row.id) ? row.password : '••••••••') : '历史密码不可恢复' }}</code><el-button v-if="row.password" link size="small" @click="togglePassword(row.id)">{{ visiblePasswords.includes(row.id) ? '隐藏' : '显示' }}</el-button></div></template></el-table-column>
        <el-table-column label="到期时间" min-width="150"><template #default="{ row }">{{ row.expiresAt ? formatDateTime(row.expiresAt) : '永不过期' }}</template></el-table-column>
        <el-table-column label="访问" width="80" prop="accessCount" />
        <el-table-column label="状态" width="100"><template #default="{ row }"><el-tag :type="row.enabled ? 'success' : 'info'">{{ row.enabled ? '启用' : '已禁用' }}</el-tag></template></el-table-column>
        <el-table-column label="操作" width="310" fixed="right"><template #default="{ row }"><el-button link :icon="Edit" @click="openEdit(rowShare(row))">编辑</el-button><el-button link :icon="Link" @click="toggle(rowShare(row))">{{ row.enabled ? '禁用' : '启用' }}</el-button><el-button link :icon="CopyDocument" @click="rotate(rowShare(row))">{{ row.url && !row.url.endsWith('/s/') ? '复制链接' : '生成并复制' }}</el-button><el-button link type="danger" :icon="Delete" @click="remove(rowShare(row))">删除</el-button></template></el-table-column>
        <template #empty>
          <el-empty description="还没有分享">
            <el-button type="primary" @click="openCreate">创建第一个分享</el-button>
          </el-empty>
        </template>
      </el-table>
    </section>

    <el-dialog v-model="createVisible" title="创建应用分享" width="min(560px, calc(100vw - 32px))">
      <el-form label-position="top">
        <el-form-item label="分享标题"><el-input v-model="title" placeholder="例如：项目资料" /></el-form-item>
        <el-form-item label="分享对象">
          <div class="selected-objects">
            <div v-if="!selectedObjects.length" class="selected-empty">尚未选择文件或文件夹</div>
            <div v-for="item in selectedObjects" :key="item.id" class="selected-object-row"><el-icon><Folder v-if="item.isDir" /><Document v-else /></el-icon><span><strong>{{ item.name }}</strong><small>{{ item.isDir ? '文件夹' : formatBytes(item.size) }}</small></span><el-button link :icon="Close" :aria-label="`移除 ${item.name}`" @click="removeObject(item.id)" /></div>
            <el-button type="primary" plain @click="openPicker">{{ selectedObjects.length ? '继续选择' : '从个人网盘选择' }}</el-button>
          </div>
        </el-form-item>
        <el-form-item label="访问密码（可选）"><el-input v-model="password" show-password /></el-form-item>
        <el-form-item label="过期时间（可选）"><el-date-picker v-model="expiresAt" type="datetime" value-format="YYYY-MM-DDTHH:mm:ssZ" placeholder="不设置则永不过期" /></el-form-item>
      </el-form>
      <template #footer><el-button @click="createVisible = false">取消</el-button><el-button type="primary" @click="submitCreate">创建并复制链接</el-button></template>
    </el-dialog>

    <el-dialog v-model="editVisible" title="编辑分享设置" width="min(520px, calc(100vw - 32px))">
      <el-form label-position="top" @submit.prevent="submitEdit">
        <el-form-item label="访问密码">
          <div class="field-stack">
            <el-input v-model="editPassword" :disabled="editRemovePassword" show-password placeholder="留空表示无密码" @input="markEditPasswordTouched" />
            <el-checkbox v-if="editingShare?.hasPassword" v-model="editRemovePassword">清除访问密码</el-checkbox>
            <small v-if="editingShare?.hasPassword && !editingShare.password && !editPasswordTouched">当前为历史密码；不修改此项将保留原密码。</small>
          </div>
        </el-form-item>
        <el-form-item label="到期时间">
          <div class="field-stack">
            <el-date-picker v-model="editExpiresAt" type="datetime" :disabled-date="disablePastDates" placeholder="不设置则永不过期" />
            <small>清空时间后，此分享将永不过期。</small>
          </div>
        </el-form-item>
      </el-form>
      <template #footer><el-button :disabled="editSaving" @click="editVisible = false">取消</el-button><el-button type="primary" :loading="editSaving" @click="submitEdit">保存设置</el-button></template>
    </el-dialog>

    <el-dialog v-model="pickerVisible" title="选择个人网盘内容" width="min(620px, calc(100vw - 32px))">
      <div class="picker-path"><el-button text :icon="ArrowLeft" :disabled="!pickerPath.length" @click="pickerBack">返回上级</el-button><span>{{ pickerPath.length ? pickerPath.map((item) => item.name).join(' / ') : '个人网盘根目录' }}</span><el-button text size="small" :disabled="!pickerEntries.length" @click="togglePickerPage">{{ allPickerEntriesSelected ? '取消本页全选' : '本页全选' }}</el-button><el-button v-if="selectedObjects.length" text size="small" @click="selectedObjects = []">清空已选</el-button><strong>已选 {{ selectedObjects.length }} 项</strong></div>
      <div v-loading="pickerLoading" class="picker-list">
        <div v-for="entry in pickerEntries" :key="entry.id" class="picker-entry" :class="{ 'is-selected': isObjectSelected(entry.id) }" role="checkbox" :aria-checked="isObjectSelected(entry.id)" tabindex="0" @click="toggleObject(entry)" @keydown.space.prevent="toggleObject(entry)"><input class="picker-checkbox" type="checkbox" :checked="isObjectSelected(entry.id)" :aria-label="`选择 ${entry.name}`" @click.stop @change="toggleObject(entry)" /><el-icon><Folder v-if="entry.isDir" /><Document v-else /></el-icon><span>{{ entry.name }}</span><small>{{ entry.isDir ? '文件夹' : formatBytes(entry.size) }}</small><el-button v-if="entry.isDir" text size="small" @click.stop="enterPickerFolder(entry)">进入</el-button><el-button link size="small" @click.stop="toggleObject(entry)">{{ isObjectSelected(entry.id) ? '取消' : '选择' }}</el-button></div>
        <el-empty v-if="!pickerLoading && !pickerEntries.length" description="此目录为空" />
      </div>
      <template #footer><el-button @click="pickerVisible = false">完成（{{ selectedObjects.length }}）</el-button></template>
    </el-dialog>
  </div>
</template>

<style scoped lang="scss">
.shares-view { display: grid; gap: 18px; }
.page-head { display: flex; justify-content: space-between; gap: 18px; padding: 24px; }
.page-head h2 { margin: 6px 0; }
.page-head p, small { display: block; color: var(--text-3); margin: 0; }
.eyebrow { color: var(--brand-1); font-size: 11px; letter-spacing: .12em; }
.head-actions { display: flex; align-items: center; gap: 14px; }
.count { color: var(--text-2); white-space: nowrap; }
.table-card { overflow: hidden; }
.table-card :deep(.el-table) { background: transparent; }
.table-card :deep(.el-table__row) { background: transparent; }
.password-cell { display: flex; align-items: center; gap: 8px; } .password-cell code { min-width: 76px; color: var(--text-2); }
.field-stack { display: grid; gap: 8px; width: 100%; } .field-stack :deep(.el-date-editor) { width: 100%; } .field-stack small { line-height: 1.5; }
.selected-objects { display: grid; gap: 8px; width: 100%; } .selected-empty { padding: 16px; border: 1px dashed var(--border-1); border-radius: 8px; color: var(--text-3); text-align: center; } .selected-object-row { display: flex; align-items: center; gap: 10px; min-height: 48px; padding: 7px 10px; border: 1px solid var(--border-1); border-radius: 8px; color: var(--text-2); } .selected-object-row > span { min-width: 0; flex: 1; } .selected-object-row strong { display: block; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; color: var(--text-1); }
.picker-path { display: flex; align-items: center; gap: 8px; margin-bottom: 12px; color: var(--text-2); } .picker-path span { min-width: 80px; flex: 1; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; } .picker-path strong { white-space: nowrap; } .picker-list { min-height: 240px; max-height: 420px; overflow: auto; border: 1px solid var(--border-1); border-radius: 8px; } .picker-entry { width: 100%; display: flex; align-items: center; gap: 10px; min-height: 50px; padding: 8px 12px; border-bottom: 1px solid var(--border-1); background: transparent; color: var(--text-1); text-align: left; cursor: pointer; } .picker-entry:hover, .picker-entry.is-selected { background: var(--surface-3); } .picker-entry:focus-visible { outline: 2px solid var(--brand-1); outline-offset: -2px; } .picker-checkbox { width: 18px; height: 18px; margin: 0; accent-color: var(--brand-1); cursor: pointer; } .picker-entry span { flex: 1; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; } .picker-entry small { color: var(--text-3); }
@media (max-width: 680px) { .page-head { flex-direction: column; } .head-actions { justify-content: space-between; } .picker-path { flex-wrap: wrap; } .picker-path span { order: -1; flex-basis: 100%; } }
</style>
