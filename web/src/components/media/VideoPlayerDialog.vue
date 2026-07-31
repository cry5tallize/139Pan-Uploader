<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue';
import { RefreshRight } from '@element-plus/icons-vue';
import type Artplayer from 'artplayer';

const props = withDefaults(
  defineProps<{
    modelValue: boolean;
    title: string;
    url?: string;
    loading?: boolean;
    error?: string;
  }>(),
  {
    url: '',
    loading: false,
    error: '',
  },
);

const emit = defineEmits<{
  'update:modelValue': [value: boolean];
  retry: [];
}>();

const visible = computed({
  get: () => props.modelValue,
  set: (value) => emit('update:modelValue', value),
});

const containerRef = ref<HTMLDivElement | null>(null);
const playbackError = ref('');
let player: Artplayer | null = null;
let createId = 0;

function destroyPlayer() {
  createId += 1;
  player?.destroy(false);
  player = null;
  if (containerRef.value) containerRef.value.innerHTML = '';
}

async function createPlayer() {
  if (!visible.value || props.loading || props.error || !props.url) return;
  const requestId = ++createId;
  playbackError.value = '';
  await nextTick();
  const container = containerRef.value;
  if (!container) return;
  const { default: Artplayer } = await import('artplayer');
  if (
    requestId !== createId ||
    !visible.value ||
    container !== containerRef.value
  )
    return;

  player?.destroy(false);
  container.innerHTML = '';
  const art = new Artplayer({
    container,
    url: props.url,
    autoplay: true,
    lang: 'zh-cn',
    volume: 0.7,
    setting: true,
    playbackRate: true,
    aspectRatio: true,
    pip: true,
    mutex: true,
    fullscreen: true,
    fullscreenWeb: true,
    hotkey: true,
    miniProgressBar: true,
    playsInline: true,
    lock: true,
    gesture: true,
    fastForward: true,
    autoOrientation: true,
    airplay: true,
    theme: '#6366f1',
    moreVideoAttr: {
      preload: 'metadata',
      title: props.title,
    },
  });
  art.on('error', () => {
    playbackError.value =
      '视频加载失败，可能是链接已失效或浏览器不支持此格式。';
  });
  player = art;
}

async function retry() {
  destroyPlayer();
  playbackError.value = '';
  emit('retry');
  await nextTick();
  if (!props.loading && !props.error) void createPlayer();
}

watch(
  () => [props.modelValue, props.url, props.loading, props.error] as const,
  ([isVisible, url, loading, error], previous) => {
    const previousUrl = previous?.[1];
    if (!isVisible || loading || error || !url) {
      destroyPlayer();
      return;
    }
    if (!player || url !== previousUrl) void createPlayer();
  },
  { flush: 'post' },
);

onBeforeUnmount(destroyPlayer);
</script>

<template>
  <el-dialog
    v-model="visible"
    class="video-player-dialog"
    width="min(960px, calc(100vw - 32px))"
    align-center
    destroy-on-close
    @opened="createPlayer"
    @closed="destroyPlayer"
  >
    <template #header>
      <div class="video-title" :title="title">{{ title }}</div>
    </template>

    <div class="video-stage">
      <div v-if="loading" class="video-status" role="status" aria-live="polite">
        <el-icon class="is-loading" :size="28"><RefreshRight /></el-icon>
        <span>正在获取播放地址...</span>
      </div>
      <div
        v-else-if="error || playbackError"
        class="video-status is-error"
        role="alert"
      >
        <span>{{ error || playbackError }}</span>
        <el-button :icon="RefreshRight" @click="retry">重试</el-button>
      </div>
      <div v-else ref="containerRef" class="artplayer-container" />
    </div>
  </el-dialog>
</template>

<style lang="scss">
.video-player-dialog {
  --el-dialog-padding-primary: 16px;
  max-height: calc(100dvh - 32px);
  border-radius: 8px;
  overflow: hidden;

  .el-dialog__header {
    padding: 14px 52px 12px 16px;
    border-bottom: 1px solid var(--border-1);
  }

  .el-dialog__body {
    padding: 0;
    background: #050505;
  }
}

.video-title {
  overflow: hidden;
  color: var(--text-1);
  font-size: 14px;
  font-weight: 600;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.video-stage,
.artplayer-container {
  width: 100%;
  aspect-ratio: 16 / 9;
  min-height: 240px;
  max-height: calc(100dvh - 112px);
}

.video-stage {
  position: relative;
  background: #050505;
}

.video-status {
  position: absolute;
  inset: 0;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 14px;
  padding: 24px;
  color: #e5e7eb;
  font-size: 14px;
  text-align: center;

  &.is-error {
    color: #fecaca;
  }
}

@media (max-width: 640px) {
  .video-player-dialog {
    width: calc(100vw - 16px) !important;
    margin: 8px auto;
  }

  .video-stage,
  .artplayer-container {
    min-height: 220px;
  }
}
</style>
