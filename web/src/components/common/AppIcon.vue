<!--
  AppIcon：统一封装 Element Plus 图标 + 颜色与尺寸。
  使用：<AppIcon name="Folder" :size="18" color="brand" />
  color 可选：brand / text / muted / success / warning / danger 或任意 CSS 颜色。
-->
<script setup lang="ts">
import { computed } from 'vue';
import * as Icons from '@element-plus/icons-vue';

const props = withDefaults(
  defineProps<{
    name: keyof typeof Icons | string;
    size?: number | string;
    color?:
      'brand' | 'text' | 'muted' | 'success' | 'warning' | 'danger' | string;
  }>(),
  { size: 18, color: 'text' },
);

const resolvedColor = computed(() => {
  switch (props.color) {
    case 'brand':
      return 'var(--brand-1)';
    case 'text':
      return 'var(--text-1)';
    case 'muted':
      return 'var(--text-3)';
    case 'success':
      return 'var(--success-1)';
    case 'warning':
      return 'var(--warning-1)';
    case 'danger':
      return 'var(--danger-1)';
    default:
      return props.color;
  }
});

const px = computed(() =>
  typeof props.size === 'number' ? `${props.size}px` : props.size,
);

const component = computed(
  () => (Icons as Record<string, unknown>)[props.name] ?? Icons.Document,
);
</script>

<template>
  <component
    :is="component"
    class="app-icon"
    :style="{ width: px, height: px, color: resolvedColor }"
    aria-hidden="true"
  />
</template>

<style scoped>
.app-icon {
  display: inline-flex;
  flex-shrink: 0;
  vertical-align: middle;
}
</style>
