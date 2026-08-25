<script setup lang="ts">
import { computed, onMounted, ref } from 'vue';
import { ArrowLeft, Download, Folder, Lock, Picture, VideoPlay } from '@element-plus/icons-vue';
import { useRoute } from 'vue-router';
import { fetchPublicShare, fetchPublicShareContent, listPublicShareEntries, unlockPublicShare } from '@/api/shares';
import { formatBytes } from '@/utils/format';
import { toastError } from '@/utils/ui';
import type { PublicShare, PublicShareEntry } from '@/types';

const route = useRoute();
const token = computed(() => String(route.params.token || ''));
const share = ref<PublicShare | null>(null);
const entries = ref<PublicShareEntry[]>([]);
const currentPath = ref('');
const ticket = ref('');
const password = ref('');
const loading = ref(true);
const locked = ref(false);
const error = ref('');
const selectedPaths = ref<string[]>([]);
const batchLoading = ref(false);

const fileEntries = computed(() => entries.value.filter((entry) => !entry.isDir));
const allFilesSelected = computed(() => fileEntries.value.length > 0 && fileEntries.value.every((entry) => selectedPaths.value.includes(entry.path)));

onMounted(() => loadShare());

async function loadShare() {
  loading.value = true; error.value = '';
  try {
    share.value = await fetchPublicShare(token.value);
    locked.value = !!share.value.hasPassword;
    if (!locked.value) await loadEntries('');
  } catch (e) { error.value = e instanceof Error ? e.message : '分享不可用'; }
  finally { loading.value = false; }
}

async function unlock() {
  try { const result = await unlockPublicShare(token.value, password.value); ticket.value = result.ticket; locked.value = false; await loadEntries(''); }
  catch (e) { toastError(e, '密码错误'); }
}

async function loadEntries(path: string) {
  loading.value = true; error.value = '';
  try { const result = await listPublicShareEntries(token.value, path, ticket.value); share.value = result.share; entries.value = result.items; currentPath.value = result.path; selectedPaths.value = []; }
  catch (e) { error.value = e instanceof Error ? e.message : '目录加载失败'; }
  finally { loading.value = false; }
}

function isSingleFile() {
  return !!share.value && !share.value.isCollection && !share.value.isDir;
}

function open(entry: PublicShareEntry) { if (entry.isDir) void loadEntries(entry.path); else void download(entry); }
function toggleSelected(entry: PublicShareEntry) {
  if (entry.isDir) return;
  selectedPaths.value = selectedPaths.value.includes(entry.path)
    ? selectedPaths.value.filter((path) => path !== entry.path)
    : [...selectedPaths.value, entry.path];
}
function toggleAllFiles() {
  selectedPaths.value = allFilesSelected.value ? [] : fileEntries.value.map((entry) => entry.path);
}
async function download(entry: PublicShareEntry) {
  try {
    const result = await fetchPublicShareContent(token.value, entry.path, ticket.value);
    // 获取地址后直接交给浏览器访问 139，应用不参与文件流转发。
    window.location.assign(result.url);
  } catch (e) {
    toastError(e, '获取 139 下载地址失败');
  }
}
async function batchDownload() {
  const selected = fileEntries.value.filter((entry) => selectedPaths.value.includes(entry.path));
  if (!selected.length) return;
  batchLoading.value = true;
  try {
    for (const entry of selected) {
      const result = await fetchPublicShareContent(token.value, entry.path, ticket.value);
      const link = document.createElement('a');
      link.href = result.url;
      link.target = '_blank';
      link.rel = 'noopener';
      link.click();
      await new Promise((resolve) => window.setTimeout(resolve, 120));
    }
    selectedPaths.value = [];
  } catch (e) {
    toastError(e, '批量获取 139 下载地址失败');
  } finally {
    batchLoading.value = false;
  }
}
function back() { const parts = currentPath.value.split('/').filter(Boolean); parts.pop(); void loadEntries(parts.join('/')); }
</script>

<template>
  <main class="share-page">
    <section v-if="loading && !share" class="share-panel"><el-skeleton :rows="5" animated /></section>
    <section v-else-if="error && !share" class="share-panel state"><h1>分享不可用</h1><p>{{ error }}</p></section>
    <section v-else class="share-panel">
      <header class="share-head"><div class="share-icon"><el-icon :size="28"><Folder /></el-icon></div><div class="share-heading"><div class="eyebrow">139PAN SHARE</div><h1>{{ share?.title }}</h1><p>{{ share?.isCollection ? `共 ${share.objectCount} 个分享对象` : share?.objectName }}</p><div class="share-meta"><el-tag size="small">{{ share?.isCollection ? '多项' : (share?.isDir ? '文件夹' : '文件') }}</el-tag><span v-if="share?.isCollection">{{ share.objectCount }} 项</span><span v-else-if="!share?.isDir">{{ formatBytes(share?.size || 0) }}</span><span v-else>{{ entries.length }} 项</span></div></div></header>
      <div v-if="locked" class="unlock"><el-icon :size="28"><Lock /></el-icon><h2>此分享需要密码</h2><el-input v-model="password" type="password" show-password placeholder="输入访问密码" @keyup.enter="unlock"><template #append><el-button @click="unlock">进入</el-button></template></el-input></div>
      <template v-else>
        <div class="path-bar"><el-button v-if="currentPath" text :icon="ArrowLeft" @click="back">返回上级</el-button><span class="current-path">{{ currentPath || '根目录' }}</span><span class="path-spacer" /><el-button v-if="fileEntries.length" size="small" text @click="toggleAllFiles">{{ allFilesSelected ? '取消全选' : '全选文件' }}</el-button><el-button v-if="selectedPaths.length" size="small" type="primary" :loading="batchLoading" :icon="Download" @click="batchDownload">下载已选 {{ selectedPaths.length }} 项</el-button></div>
        <div v-if="isSingleFile() && share" class="single-file"><el-icon :size="32"><Download /></el-icon><div><strong>{{ share.objectName }}</strong><span>文件大小 {{ formatBytes(share.size) }}</span><span>点击下载后将由 139 网盘提供文件</span></div><el-button type="primary" :icon="Download" @click="download({ id: '', name: share.objectName, path: '', size: share.size, isDir: false })">从 139 下载</el-button></div>
        <div v-if="error" class="inline-error">{{ error }}</div>
        <div v-if="!isSingleFile()" v-loading="loading" class="entry-list">
           <div v-for="entry in entries" :key="entry.path" class="entry" :class="{ 'is-selected': selectedPaths.includes(entry.path) }"><label v-if="!entry.isDir" class="entry-check" @click.stop><input type="checkbox" :checked="selectedPaths.includes(entry.path)" :aria-label="`选择 ${entry.name}`" @change="toggleSelected(entry)" /><span /></label><button class="entry-main" type="button" @click="open(entry)"><el-icon class="entry-icon"><Folder v-if="entry.isDir" /><Picture v-else-if="/\.(jpg|jpeg|png|gif|webp)$/i.test(entry.name)" /><VideoPlay v-else /></el-icon><span class="entry-name">{{ entry.name }}</span><span class="entry-size">{{ entry.isDir ? '文件夹' : formatBytes(entry.size) }}</span></button><el-button v-if="!entry.isDir" text class="entry-download" :icon="Download" aria-label="下载" @click="download(entry)" /></div>
          <el-empty v-if="!loading && !entries.length" description="此目录为空" />
        </div>
      </template>
    </section>
    <footer>139Pan Manager · 应用分享</footer>
  </main>
</template>

<style scoped lang="scss">
.share-page { min-height: 100vh; display: grid; place-items: center; padding: 32px 16px; background: var(--surface-1); color: var(--text-1); }
.share-panel { width: min(760px, 100%); padding: 28px; border: 1px solid var(--border-1); border-radius: 12px; background: var(--surface-2); box-shadow: var(--shadow-pop); }
.share-head { display: flex; align-items: center; gap: 16px; padding-bottom: 24px; border-bottom: 1px solid var(--border-1); } .share-heading { min-width: 0; } .share-heading h1, .share-heading p { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; } .share-meta { display: flex; align-items: center; gap: 10px; margin-top: 10px; color: var(--text-3); font-size: 13px; }
.share-icon { display: grid; place-items: center; width: 52px; height: 52px; color: var(--brand-1); background: var(--brand-gradient-soft); border-radius: 12px; }
.eyebrow { color: var(--brand-1); font-size: 11px; letter-spacing: .12em; } h1 { margin: 5px 0; font-size: 24px; } p { color: var(--text-3); margin: 0; }
.unlock { max-width: 360px; margin: 48px auto 24px; text-align: center; } .unlock h2 { font-size: 18px; margin: 14px 0; }
.path-bar { display: flex; align-items: center; gap: 10px; padding: 16px 0; color: var(--text-2); } .current-path { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; } .path-spacer { flex: 1; }
.single-file { display: flex; align-items: center; gap: 14px; padding: 24px 0; color: var(--brand-1); } .single-file div { display: grid; gap: 4px; flex: 1; } .single-file span { color: var(--text-3); font-size: 13px; }
.entry-list { min-height: 120px; } .entry { width: 100%; display: flex; align-items: center; gap: 10px; padding: 8px; border-bottom: 1px solid var(--border-1); background: transparent; color: var(--text-1); } .entry:hover, .entry.is-selected { background: var(--surface-3); } .entry-check { display: grid; place-items: center; width: 32px; height: 40px; cursor: pointer; } .entry-check input { width: 17px; height: 17px; accent-color: var(--brand-1); } .entry-main { min-width: 0; flex: 1; display: flex; align-items: center; gap: 10px; padding: 7px 0; border: 0; background: transparent; color: inherit; text-align: left; cursor: pointer; } .entry-icon { color: var(--brand-1); flex: 0 0 auto; } .entry-name { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; } .entry-size { color: var(--text-3); font-size: 13px; margin-left: auto; white-space: nowrap; } .entry-download { flex: 0 0 auto; } .download { color: var(--text-3); } .inline-error { color: var(--danger-1); padding: 8px 0; } footer { margin-top: 18px; color: var(--text-3); font-size: 12px; }
@media (max-width: 560px) { .share-panel { padding: 20px 14px; } .path-bar { flex-wrap: wrap; } .path-spacer { display: none; } .entry-size { display: none; } .single-file { align-items: flex-start; flex-wrap: wrap; } .single-file .el-button { width: 100%; margin-left: 46px; } }
</style>
