<!--
  SetupView：初始化向导。
  视觉记忆点：全屏渐变 + 玻璃拟态卡片 + 自定义步骤指示器。
  步骤：
    1. 欢迎说明（本机访问 + 配置敏感性提示）
    2. 本地目录（用 DirPicker 添加，设置名称/权限，至少 1 个）
    3. 上传设置（maxConcurrentFiles 1-8）
    4. 139 凭据（Authorization 或 账号密码 + MailCookie）
    5. 提交 bootstrap，成功后跳转 /
-->
<script setup lang="ts">
import { ref, computed, reactive } from 'vue';
import { useRouter } from 'vue-router';
import {
  ArrowLeft,
  ArrowRight,
  Check,
  Plus,
  Delete,
  InfoFilled,
  Lock,
  Folder as IconFolder,
  Upload as IconUpload,
  Key,
  Connection,
} from '@element-plus/icons-vue';
import {
  useBootstrapStore,
  useSettingsStore,
  emptyCredentials,
} from '@/stores';
import type {
  LocalRootInput,
  RootMode,
  Yun139CredentialsInput,
  BootstrapRequest,
} from '@/types';
import { toastError, toastSuccess, confirmAction } from '@/utils/ui';
import DirPicker from '@/components/common/DirPicker.vue';

const router = useRouter();
const bootstrap = useBootstrapStore();
const settings = useSettingsStore();

const step = ref(0);
const steps = [
  { title: '欢迎', icon: InfoFilled },
  { title: '本地目录', icon: IconFolder },
  { title: '上传设置', icon: IconUpload },
  { title: '139 账号', icon: Key },
  { title: '完成', icon: Check },
] as const;

// 表单状态
const localRoots = ref<LocalRootInput[]>([]);
const maxConcurrent = ref(2);
const creds = reactive<Yun139CredentialsInput>(emptyCredentials());
const authMode = ref<'skip' | 'token' | 'password'>('token');

// DirPicker
const dirPickerVisible = ref(false);

function onPickPath(path: string) {
  // 默认名称取最后一段
  const seg =
    path
      .replace(/[\\/]+$/, '')
      .split(/[\\/]/)
      .pop() || path;
  localRoots.value.push({ name: seg, path, mode: 'read-write' });
}

function removeRoot(idx: number) {
  localRoots.value.splice(idx, 1);
}

function changeMode(idx: number, mode: RootMode) {
  localRoots.value[idx].mode = mode;
}

// 步骤校验
const step1Valid = computed(
  () =>
    localRoots.value.length > 0 &&
    localRoots.value.every((r) => r.name.trim() && r.path),
);
const step2Valid = computed(
  () => maxConcurrent.value >= 1 && maxConcurrent.value <= 8,
);
const step3Valid = computed(() => {
  if (authMode.value === 'skip') return true;
  if (authMode.value === 'token') return !!creds.authorization.trim();
  return (
    !!creds.username.trim() &&
    !!creds.password.trim() &&
    !!creds.mailCookies.trim()
  );
});

const canNext = computed(() => {
  switch (step.value) {
    case 0:
      return true;
    case 1:
      return step1Valid.value;
    case 2:
      return step2Valid.value;
    case 3:
      return step3Valid.value;
    default:
      return false;
  }
});

function next() {
  if (!canNext.value) return;
  if (step.value < steps.length - 1) step.value++;
}

function prev() {
  if (step.value > 0) step.value--;
}

// 提交
const submitting = ref(false);

async function submit() {
  const configureYun139 = authMode.value !== 'skip';
  if (
    !(await confirmAction(
      configureYun139
        ? '将创建配置文件并验证 139 凭据。敏感信息会保存在本机 config.json 中，请确认操作环境安全。'
        : '将创建本地配置。可稍后在设置中配置并启动 139 服务。',
      '确认初始化',
    ))
  )
    return;

  submitting.value = true;
  try {
    const body: BootstrapRequest = {
      localRoots: localRoots.value.map((r) => ({
        name: r.name.trim(),
        path: r.path,
        mode: r.mode,
      })),
      upload: { maxConcurrentFiles: maxConcurrent.value },
      yun139: configureYun139 ? { ...creds } : emptyCredentials(),
    };
    const s = await bootstrap.submit(body);
    // 用返回的 SettingsView 初始化 settings store
    settings.settings = s;
    bootstrap.markInitialized();
    toastSuccess('初始化成功，正在进入应用…');
    step.value = steps.length - 1;
    setTimeout(() => router.replace('/'), 900);
  } catch (e) {
    toastError(e, '初始化失败');
  } finally {
    submitting.value = false;
  }
}
</script>

<template>
  <div class="setup">
    <!-- 顶部品牌 -->
    <header class="setup-header">
      <div class="brand-mark">
        <span class="brand-mark-inner">139</span>
      </div>
      <div class="brand-text-block">
        <h1 class="brand-title brand-text">139Pan Manager</h1>
        <p class="brand-subtitle">本机文件与 139 个人网盘管理</p>
      </div>
    </header>

    <!-- 步骤指示器 -->
    <div class="stepper">
      <template v-for="(s, i) in steps" :key="i">
        <button
          type="button"
          class="step-node"
          :class="{ 'is-active': i === step, 'is-done': i < step }"
          :disabled="i > step"
          @click="i <= step && (step = i)"
        >
          <span class="step-circle">
            <el-icon v-if="i < step"><Check /></el-icon>
            <el-icon v-else><component :is="s.icon" /></el-icon>
          </span>
          <span class="step-label">{{ s.title }}</span>
        </button>
        <div
          v-if="i < steps.length - 1"
          class="step-bar"
          :class="{ 'is-done': i < step }"
        />
      </template>
    </div>

    <!-- 内容卡片 -->
    <div class="card glass-card">
      <Transition name="fade-slide" mode="out-in">
        <div :key="step" class="step-content">
          <!-- 步骤 0：欢迎 -->
          <section v-if="step === 0">
            <div class="hero-icon">
              <el-icon :size="56"><InfoFilled /></el-icon>
            </div>
            <h2 class="step-title">欢迎使用 139Pan Manager</h2>
            <p class="step-desc">
              本应用监听
              <code>0.0.0.0</code>，同一网络内的设备可能访问此服务。请先配置
              防火墙和可信网络，再完成初始配置。
            </p>
            <div class="notice-list">
              <div class="notice-item">
                <el-icon class="notice-icon is-warn"><Lock /></el-icon>
                <div>
                  <div class="notice-title">配置文件包含敏感信息</div>
                  <div class="notice-desc">
                    Authorization、密码和 Mail Cookie 会明文保存在 config.json
                    中。请妥善保管该文件，不要共享或上传。
                  </div>
                </div>
              </div>
              <div class="notice-item">
                <el-icon class="notice-icon is-info"><IconFolder /></el-icon>
                <div>
                  <div class="notice-title">仅访问你授权的目录</div>
                  <div class="notice-desc">
                    应用只能访问你接下来选择的本地目录，无法越权访问其他位置。
                  </div>
                </div>
              </div>
              <div class="notice-item">
                <el-icon class="notice-icon is-info"><Connection /></el-icon>
                <div>
                  <div class="notice-title">需要有效的 139 账号</div>
                  <div class="notice-desc">
                    初始化时会实际调用 139 服务验证凭据，请确保网络可用。
                  </div>
                </div>
              </div>
            </div>
          </section>

          <!-- 步骤 1：本地目录 -->
          <section v-else-if="step === 1" class="step-content">
            <h2 class="step-title">配置本地目录</h2>
            <p class="step-desc">
              添加至少一个本地目录，应用将仅在这些目录内操作文件。
            </p>

            <div class="root-list">
              <div v-for="(r, i) in localRoots" :key="i" class="root-row">
                <div class="root-index">{{ i + 1 }}</div>
                <div class="root-fields">
                  <el-input
                    v-model="r.name"
                    placeholder="显示名称"
                    size="default"
                    class="root-name-input"
                  />
                  <el-input
                    v-model="r.path"
                    placeholder="本地路径"
                    size="default"
                    readonly
                    class="root-path-input"
                  >
                    <template #prefix
                      ><el-icon><IconFolder /></el-icon
                    ></template>
                  </el-input>
                  <el-radio-group
                    v-model="r.mode"
                    size="default"
                    @change="changeMode(i, r.mode)"
                  >
                    <el-radio-button value="read-write">可读写</el-radio-button>
                    <el-radio-button value="read-only">只读</el-radio-button>
                  </el-radio-group>
                  <el-button
                    type="danger"
                    plain
                    circle
                    size="default"
                    @click="removeRoot(i)"
                  >
                    <el-icon><Delete /></el-icon>
                  </el-button>
                </div>
              </div>
            </div>

            <el-button
              class="add-root-btn"
              plain
              round
              @click="dirPickerVisible = true"
            >
              <el-icon><Plus /></el-icon>
              <span>从本机选择目录</span>
            </el-button>

            <p v-if="!step1Valid" class="step-hint is-warn">
              请至少添加一个目录，并填写名称
            </p>
          </section>

          <!-- 步骤 2：上传设置 -->
          <section v-else-if="step === 2" class="step-content">
            <h2 class="step-title">上传并发设置</h2>
            <p class="step-desc">
              同时上传的文件数，范围 1-8。提高并发会占用更多带宽和内存。
            </p>

            <div class="concurrent-card">
              <div class="concurrent-display">
                <span class="concurrent-num brand-text">{{
                  maxConcurrent
                }}</span>
                <span class="concurrent-unit">个文件同时上传</span>
              </div>
              <el-slider
                v-model="maxConcurrent"
                :min="1"
                :max="8"
                :step="1"
                :marks="{ 1: '1', 2: '2', 4: '4', 8: '8' }"
                show-stops
              />
              <div class="concurrent-presets">
                <el-button
                  v-for="n in [1, 2, 4, 8]"
                  :key="n"
                  size="small"
                  :type="maxConcurrent === n ? 'primary' : 'default'"
                  round
                  @click="maxConcurrent = n"
                >
                  {{ n }}
                </el-button>
              </div>
            </div>
          </section>

          <!-- 步骤 3：139 凭据 -->
          <section v-else-if="step === 3" class="step-content">
            <h2 class="step-title">139 账号配置</h2>
            <p class="step-desc">
              可暂时跳过，或选择一种方式登录 139 个人云（PersonalNew）。
            </p>

            <el-radio-group v-model="authMode" class="auth-mode-switch">
              <el-radio-button value="skip">暂不配置</el-radio-button>
              <el-radio-button value="token"
                >Authorization Token</el-radio-button
              >
              <el-radio-button value="password"
                >账号密码 + Mail Cookie</el-radio-button
              >
            </el-radio-group>

            <p v-if="authMode === 'skip'" class="step-hint">
              完成初始化后，可随时前往设置填写凭据并连接 139 网盘。
            </p>

            <div v-else-if="authMode === 'token'" class="cred-form">
              <el-input
                v-model="creds.authorization"
                type="textarea"
                :rows="4"
                placeholder="粘贴 Authorization 值（通常以 eyJ... 开头）"
                class="cred-textarea"
              />
              <p class="cred-tip">
                <el-icon><InfoFilled /></el-icon>
                可从 139 网页端请求头抓包获取，通常较长。
              </p>
            </div>

            <div v-else-if="authMode === 'password'" class="cred-form">
              <el-input
                v-model="creds.username"
                placeholder="139 邮箱或手机号"
                class="cred-input"
              >
                <template #prefix
                  ><el-icon><Key /></el-icon
                ></template>
              </el-input>
              <el-input
                v-model="creds.password"
                type="password"
                show-password
                placeholder="密码"
                class="cred-input"
              >
                <template #prefix
                  ><el-icon><Lock /></el-icon
                ></template>
              </el-input>
              <el-input
                v-model="creds.mailCookies"
                type="textarea"
                :rows="3"
                placeholder="Mail Cookie，必须包含 RMKEY 字段"
                class="cred-textarea"
              />
              <p class="cred-tip">
                <el-icon><InfoFilled /></el-icon>
                Mail Cookie 用于密码登录鉴权，从邮箱抓包获取。
              </p>
            </div>

            <p v-if="!step3Valid" class="step-hint is-warn">
              请填写完整的凭据信息
            </p>
          </section>

          <!-- 步骤 4：完成 -->
          <section v-else class="step-content">
            <div class="hero-icon is-success">
              <el-icon :size="56"><Check /></el-icon>
            </div>
            <h2 class="step-title">准备就绪</h2>
            <p class="step-desc">
              确认以下配置后将创建 config.json 并验证 139 凭据。
            </p>

            <div class="summary">
              <div class="summary-row">
                <span class="summary-label">本地目录</span>
                <span class="summary-value">{{ localRoots.length }} 个</span>
              </div>
              <div class="summary-row">
                <span class="summary-label">上传并发</span>
                <span class="summary-value">{{ maxConcurrent }}</span>
              </div>
              <div class="summary-row">
                <span class="summary-label">登录方式</span>
                <span class="summary-value">{{
                  authMode === 'skip'
                    ? '暂不配置'
                    : authMode === 'token'
                      ? 'Authorization Token'
                      : '账号密码'
                }}</span>
              </div>
            </div>
          </section>
        </div>
      </Transition>
    </div>

    <!-- 底部操作 -->
    <div class="setup-footer">
      <el-button
        v-if="step > 0 && step < steps.length - 1"
        plain
        round
        @click="prev"
      >
        <el-icon><ArrowLeft /></el-icon>
        <span>上一步</span>
      </el-button>
      <div class="footer-spacer" />
      <el-button
        v-if="step < steps.length - 1"
        type="primary"
        round
        :disabled="!canNext"
        @click="next"
      >
        <span>下一步</span>
        <el-icon><ArrowRight /></el-icon>
      </el-button>
      <el-button
        v-if="step === steps.length - 1"
        type="primary"
        round
        :loading="submitting"
        @click="submit"
      >
        <el-icon><Check /></el-icon>
        <span>完成初始化</span>
      </el-button>
    </div>

    <DirPicker v-model="dirPickerVisible" @select="onPickPath" />
  </div>
</template>

<style lang="scss" scoped>
@use '@/styles/variables.scss' as *;

.setup {
  min-height: 100vh;
  display: flex;
  flex-direction: column;
  align-items: center;
  padding: 40px 24px 80px;
  gap: 28px;
}

.setup-header {
  display: flex;
  align-items: center;
  gap: 16px;
}

.brand-mark {
  width: 56px;
  height: 56px;
  border-radius: 16px;
  background: var(--brand-gradient);
  display: grid;
  place-items: center;
  box-shadow: var(--brand-shadow);
  position: relative;
  overflow: hidden;

  &::before {
    content: '';
    position: absolute;
    inset: 0;
    background: radial-gradient(
      circle at 30% 20%,
      rgba(255, 255, 255, 0.5),
      transparent 50%
    );
  }
}

.brand-mark-inner {
  position: relative;
  color: #fff;
  font-weight: 800;
  font-size: 18px;
}

.brand-text-block {
  line-height: 1.2;
}

.brand-title {
  font-size: 26px;
  font-weight: 800;
  letter-spacing: -0.02em;
  margin: 0;
}

.brand-subtitle {
  font-size: 13px;
  color: var(--text-3);
  margin: 4px 0 0;
}

/* 步骤指示器 */
.stepper {
  display: flex;
  align-items: center;
  width: 100%;
  max-width: 720px;
  padding: 0 8px;
}

.step-node {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 6px;
  background: none;
  border: none;
  cursor: pointer;
  padding: 0;
  flex-shrink: 0;

  &:disabled {
    cursor: default;
  }
}

.step-circle {
  width: 40px;
  height: 40px;
  border-radius: 50%;
  display: grid;
  place-items: center;
  background: var(--surface-2);
  border: 2px solid var(--border-1);
  color: var(--text-3);
  font-size: 18px;
  transition:
    all 300ms var(--ease-out),
    transform 300ms var(--ease-out);
}

.step-label {
  font-size: 12px;
  color: var(--text-3);
  font-weight: 600;
  white-space: nowrap;
  transition: color #{$duration-base} #{$ease-out};
}

.step-node.is-active .step-circle {
  background: var(--brand-gradient);
  border-color: transparent;
  color: #fff;
  box-shadow: var(--brand-shadow);
  animation: step-bounce 400ms var(--ease-out);
}
.step-node.is-active .step-label {
  color: var(--brand-1);
}

.step-node.is-done .step-circle {
  background: var(--success-1);
  border-color: transparent;
  color: #fff;
  animation: step-bounce 400ms var(--ease-out);
}
.step-node.is-done .step-label {
  color: var(--text-2);
}

@keyframes step-bounce {
  0% {
    transform: scale(1);
  }
  40% {
    transform: scale(1.15);
  }
  70% {
    transform: scale(0.95);
  }
  100% {
    transform: scale(1);
  }
}

.step-bar {
  flex: 1;
  height: 2px;
  background: var(--border-1);
  margin: 0 8px;
  position: relative;
  top: -12px;
  transition: background 400ms var(--ease-out);

  &.is-done {
    background: var(--success-1);
  }
}

/* 卡片 */
.card {
  width: 100%;
  max-width: 720px;
  border-radius: #{$radius-xl};
  padding: 32px;
  min-height: 360px;
}

.step-content {
  display: flex;
  flex-direction: column;
  align-items: center;
  text-align: center;
}

.hero-icon {
  width: 96px;
  height: 96px;
  border-radius: 50%;
  display: grid;
  place-items: center;
  background: var(--brand-gradient-soft);
  color: var(--brand-1);
  margin-bottom: 16px;

  &.is-success {
    background: rgba(16, 185, 129, 0.12);
    color: var(--success-1);
    animation: pop 480ms var(--ease-out);
  }
}

@keyframes pop {
  0% {
    transform: scale(0.6);
    opacity: 0;
  }
  60% {
    transform: scale(1.08);
    opacity: 1;
  }
  100% {
    transform: scale(1);
  }
}

.step-title {
  font-size: 22px;
  font-weight: 700;
  margin: 0 0 8px;
}

.step-desc {
  color: var(--text-2);
  font-size: 14px;
  margin: 0 0 24px;
  max-width: 520px;

  code {
    font-family: var(--font-mono);
    color: var(--brand-1);
    background: var(--brand-gradient-soft);
    padding: 2px 6px;
    border-radius: 4px;
    font-size: 13px;
  }
}

.notice-list {
  display: flex;
  flex-direction: column;
  gap: 12px;
  width: 100%;
  text-align: left;
  margin-top: 12px;
}

.notice-item {
  display: flex;
  gap: 12px;
  padding: 14px 16px;
  border-radius: #{$radius-md};
  background: var(--surface-2);
  border: 1px solid var(--border-1);
}

.notice-icon {
  flex-shrink: 0;
  font-size: 20px;
  &.is-warn {
    color: var(--warning-1);
  }
  &.is-info {
    color: var(--brand-1);
  }
}

.notice-title {
  font-weight: 700;
  font-size: 14px;
  color: var(--text-1);
  margin-bottom: 2px;
}

.notice-desc {
  font-size: 12px;
  color: var(--text-2);
  line-height: 1.5;
}

/* 本地目录列表 */
.root-list {
  display: flex;
  flex-direction: column;
  gap: 10px;
  width: 100%;
  margin-bottom: 12px;
}

.root-row {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 12px;
  border-radius: #{$radius-md};
  background: var(--surface-2);
  border: 1px solid var(--border-1);
}

.root-index {
  width: 28px;
  height: 28px;
  border-radius: 50%;
  background: var(--brand-gradient);
  color: #fff;
  display: grid;
  place-items: center;
  font-size: 12px;
  font-weight: 700;
  flex-shrink: 0;
}

.root-fields {
  display: flex;
  align-items: center;
  gap: 8px;
  flex: 1;
  flex-wrap: wrap;
}

.root-name-input {
  width: 140px;
}
.root-path-input {
  flex: 1;
  min-width: 200px;
}

.add-root-btn {
  margin-top: 4px;
}

.step-hint {
  margin-top: 12px;
  font-size: 12px;
  color: var(--text-3);
  &.is-warn {
    color: var(--warning-1);
  }
}

/* 上传并发 */
.concurrent-card {
  width: 100%;
  max-width: 480px;
  padding: 24px;
  border-radius: #{$radius-lg};
  background: var(--surface-2);
  border: 1px solid var(--border-1);
}

.concurrent-display {
  text-align: center;
  margin-bottom: 20px;
}

.concurrent-num {
  font-size: 56px;
  font-weight: 800;
  line-height: 1;
}

.concurrent-unit {
  display: block;
  font-size: 13px;
  color: var(--text-3);
  margin-top: 6px;
}

.concurrent-presets {
  display: flex;
  justify-content: center;
  gap: 8px;
  margin-top: 16px;
}

/* 凭据表单 */
.auth-mode-switch {
  margin-bottom: 20px;
}

.skip-auth-notice {
  display: flex;
  align-items: flex-start;
  gap: 12px;
  width: 100%;
  max-width: 520px;
  padding: 16px 0;
  border-top: 1px solid var(--border-1);
  border-bottom: 1px solid var(--border-1);
  color: var(--brand-1);
  text-align: left;

  strong {
    display: block;
    color: var(--text-1);
    font-size: 14px;
  }

  p {
    margin: 4px 0 0;
    color: var(--text-2);
    font-size: 12px;
    line-height: 1.5;
  }
}

.cred-form {
  width: 100%;
  max-width: 520px;
  display: flex;
  flex-direction: column;
  gap: 12px;
  text-align: left;
}

.cred-input {
  width: 100%;
}
.cred-textarea {
  width: 100%;
}

.cred-tip {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 12px;
  color: var(--text-3);
  margin: 0;
}

/* 摘要 */
.summary {
  width: 100%;
  max-width: 420px;
  text-align: left;
  background: var(--surface-2);
  border-radius: #{$radius-md};
  border: 1px solid var(--border-1);
  padding: 8px 16px;
}

.summary-row {
  display: flex;
  justify-content: space-between;
  align-items: center;
  padding: 10px 0;
  border-bottom: 1px solid var(--border-1);

  &:last-child {
    border-bottom: none;
  }
}

.summary-label {
  color: var(--text-3);
  font-size: 13px;
}
.summary-value {
  color: var(--text-1);
  font-weight: 700;
  font-size: 14px;
}

/* 底部 */
.setup-footer {
  display: flex;
  align-items: center;
  width: 100%;
  max-width: 720px;
  gap: 12px;
}

.footer-spacer {
  flex: 1;
}

@media (max-width: 640px) {
  .setup {
    padding: 24px 16px 60px;
  }
  .card {
    padding: 20px;
  }
  .step-label {
    display: none;
  }
  .root-fields {
    flex-direction: column;
    align-items: stretch;
  }
  .root-name-input,
  .root-path-input {
    width: 100%;
  }
}
</style>
