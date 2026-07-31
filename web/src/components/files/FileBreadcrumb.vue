<!--
  FileBreadcrumb：文件路径面包屑。点击任意段跳转。
  - 第一项为根（图标）；
  - 末项高亮；
  - 中间段过长时省略。
-->
<script setup lang="ts">
import { HomeFilled, ArrowRight } from '@element-plus/icons-vue';
import type { FileBreadcrumbItem } from './types';

defineProps<{
  items: FileBreadcrumbItem[];
  rootLabel?: string;
}>();

const emit = defineEmits<{ jump: [key: string] }>();
</script>

<template>
  <nav class="breadcrumb" aria-label="路径导航">
    <button
      type="button"
      class="bc-item is-root"
      :title="rootLabel || '根目录'"
      @click="emit('jump', items[0]?.key ?? '')"
    >
      <el-icon><HomeFilled /></el-icon>
      <span v-if="rootLabel" class="bc-root-label">{{ rootLabel }}</span>
    </button>
    <template v-for="(it, i) in items.slice(1)" :key="it.key">
      <el-icon class="bc-sep"><ArrowRight /></el-icon>
      <button
        type="button"
        class="bc-item"
        :class="{ 'is-last': i === items.length - 2 }"
        :title="it.name"
        @click="emit('jump', it.key)"
      >
        {{ it.name }}
      </button>
    </template>
  </nav>
</template>

<style lang="scss" scoped>
@use '@/styles/variables.scss' as *;

.breadcrumb {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 2px;
  min-width: 0;
}

.bc-item {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  background: none;
  border: none;
  cursor: pointer;
  color: var(--text-2);
  font-size: 13px;
  font-weight: 500;
  padding: 5px 10px;
  border-radius: 8px;
  max-width: 220px;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
  transition: all #{$duration-fast} #{$ease-out};

  &:hover {
    background: var(--surface-3);
    color: var(--brand-1);
  }

  &.is-root {
    background: var(--brand-gradient-soft);
    color: var(--brand-1);
    border: 1px solid var(--surface-glass-border);
  }

  &.is-last {
    color: var(--text-1);
    font-weight: 700;
    background: var(--surface-3);
    cursor: default;
  }
}

.bc-root-label {
  max-width: 120px;
  overflow: hidden;
  text-overflow: ellipsis;
}

.bc-sep {
  color: var(--text-3);
  font-size: 12px;
}
</style>
