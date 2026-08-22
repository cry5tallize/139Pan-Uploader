<script setup lang="ts">
import { computed, onMounted, ref } from 'vue';
import { CopyDocument, Delete, Link, Share } from '@element-plus/icons-vue';
import { useSharesStore } from '@/stores';
import { createShare } from '@/api/shares';
import { toastError, toastSuccess, confirmAction } from '@/utils/ui';
import type { ShareRecord } from '@/types';

const shares = useSharesStore();
const createVisible = ref(false);
const title = ref('');
const password = ref('');
const expiresAt = ref('');
const objectId = ref('');
const objectIsDir = ref(false);
const objectName = ref('');
const createdURL = ref('');

const shareCountText = computed(() => `${shares.items.length} 个分享`);

onMounted(() => shares.load().catch((error) => toastError(error, '加载分享失败')));

function openCreate() {
  title.value = '';
  password.value = '';
  expiresAt.value = '';
  objectId.value = '';
  objectName.value = '';
  objectIsDir.value = false;
  createVisible.value = true;
}

function pickObject() {
  ElMessageBox.prompt('输入云端对象 ID。请从个人网盘文件表中复制真实 ID。', '选择分享对象', {
    inputPlaceholder: '云端对象 ID',
    confirmButtonText: '使用此对象',
    cancelButtonText: '取消',
  }).then(({ value }) => {
    objectId.value = value.trim();
    objectName.value = value.trim();
  }).catch(() => {});
}

async function submitCreate() {
  if (!objectId.value.trim() || !title.value.trim()) {
    ElMessage.warning('请填写分享标题和云端对象 ID');
    return;
  }
  try {
    const result = await createShare({
      title: title.value.trim(),
      object: { id: objectId.value.trim(), isDir: objectIsDir.value },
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
  await navigator.clipboard.writeText(url);
  toastSuccess('分享链接已复制');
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

async function remove(item: ShareRecord) {
  if (!(await confirmAction(`确定删除“${item.title}”吗？旧链接会立即失效。`, '删除分享'))) return;
  try { await shares.remove(item.id); toastSuccess('分享已删除'); }
  catch (error) { toastError(error, '删除分享失败'); }
}

async function rotate(item: ShareRecord) {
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
        <el-table-column label="内容" min-width="220"><template #default="{ row }"><strong>{{ row.title }}</strong><small>{{ row.objectName }}</small></template></el-table-column>
        <el-table-column label="类型" width="90"><template #default="{ row }">{{ row.isDir ? '文件夹' : '文件' }}</template></el-table-column>
        <el-table-column label="保护" width="90"><template #default="{ row }">{{ row.hasPassword ? '密码' : '公开' }}</template></el-table-column>
        <el-table-column label="访问" width="80" prop="accessCount" />
        <el-table-column label="状态" width="100"><template #default="{ row }"><el-tag :type="row.enabled ? 'success' : 'info'">{{ row.enabled ? '启用' : '已禁用' }}</el-tag></template></el-table-column>
        <el-table-column label="操作" width="250" fixed="right"><template #default="{ row }"><el-button link :icon="Link" @click="toggle(rowShare(row))">{{ row.enabled ? '禁用' : '启用' }}</el-button><el-button link :icon="CopyDocument" @click="rotate(rowShare(row))">新链接</el-button><el-button link type="danger" :icon="Delete" @click="remove(rowShare(row))">删除</el-button></template></el-table-column>
        <template #empty>
          <el-empty description="还没有分享">
            <el-button type="primary" @click="openCreate">创建第一个分享</el-button>
          </el-empty>
        </template>
      </el-table>
    </section>

    <el-dialog v-model="createVisible" title="创建应用分享" width="520px">
      <el-form label-position="top">
        <el-form-item label="分享标题"><el-input v-model="title" placeholder="例如：项目资料" /></el-form-item>
        <el-form-item label="云端对象 ID"><el-input v-model="objectId" placeholder="从个人网盘文件表复制 ID"><template #append><el-button @click="pickObject">填写</el-button></template></el-input></el-form-item>
        <el-form-item label="对象类型"><el-radio-group v-model="objectIsDir"><el-radio :value="false">文件</el-radio><el-radio :value="true">文件夹</el-radio></el-radio-group></el-form-item>
        <el-form-item label="访问密码（可选）"><el-input v-model="password" show-password /></el-form-item>
        <el-form-item label="过期时间（可选）"><el-date-picker v-model="expiresAt" type="datetime" value-format="YYYY-MM-DDTHH:mm:ssZ" placeholder="不设置则永不过期" /></el-form-item>
      </el-form>
      <template #footer><el-button @click="createVisible = false">取消</el-button><el-button type="primary" @click="submitCreate">创建并复制链接</el-button></template>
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
@media (max-width: 680px) { .page-head { flex-direction: column; } .head-actions { justify-content: space-between; } }
</style>
