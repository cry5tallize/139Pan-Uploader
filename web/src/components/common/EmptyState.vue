<script setup lang="ts">
import { computed } from 'vue';
import {
  Folder as IconFolder,
  UploadFilled,
  Cloudy,
  Document,
} from '@element-plus/icons-vue';

const props = withDefaults(
  defineProps<{
    icon?: string;
    iconSize?: number;
    title: string;
    description?: string;
    actionText?: string;
    actionRoute?: string;
  }>(),
  {
    icon: 'folder',
    iconSize: 64,
  },
);

const emit = defineEmits<{ action: [] }>();

const iconMap: Record<string, unknown> = {
  folder: IconFolder,
  upload: UploadFilled,
  cloud: Cloudy,
  doc: Document,
};

const iconComp = computed(() => iconMap[props.icon] ?? IconFolder);
</script>

<template>
  <div class="empty-state">
    <el-icon :size="iconSize" class="empty-icon">
      <component :is="iconComp" />
    </el-icon>
    <h3 class="empty-title">{{ title }}</h3>
    <p v-if="description" class="empty-desc">{{ description }}</p>
    <router-link
      v-if="actionText && actionRoute"
      :to="actionRoute"
      class="empty-action-link"
    >
      <el-button type="primary" round>{{ actionText }}</el-button>
    </router-link>
    <el-button
      v-else-if="actionText"
      type="primary"
      round
      @click="emit('action')"
    >
      {{ actionText }}
    </el-button>
  </div>
</template>

<style lang="scss" scoped>
@use '@/styles/variables.scss' as *;

.empty-state {
  display: flex;
  flex-direction: column;
  align-items: center;
  text-align: center;
  padding: 48px 24px;
}

.empty-icon {
  color: var(--text-3);
  opacity: 0.18;
  margin-bottom: 16px;
  filter: blur(0.5px);
}

.empty-title {
  font-size: 18px;
  font-weight: 700;
  color: var(--text-1);
  margin: 0 0 6px;
}

.empty-desc {
  font-size: 13px;
  color: var(--text-3);
  margin: 0 0 20px;
  max-width: 360px;
  line-height: 1.5;
}

.empty-action-link {
  text-decoration: none;
}
</style>
