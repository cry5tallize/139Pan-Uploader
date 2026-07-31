/**
 * 主题切换：自动跟随系统 + 手动覆盖。
 *
 * - 默认跟随系统 prefers-color-scheme；
 * - 用户可手动选择 light / dark / auto；
 * - 选择持久化到 localStorage，刷新后恢复；
 * - 通过在 <html> 上添加/移除 `dark` class 触发 Element Plus 暗黑模式与自定义主题变量。
 */

export type ThemeMode = 'light' | 'dark' | 'auto';

const STORAGE_KEY = 'pan139.theme';
const DARK_CLASS = 'dark';

const storedMode = (): ThemeMode => {
  if (typeof localStorage === 'undefined') return 'auto';
  const v = localStorage.getItem(STORAGE_KEY);
  return v === 'light' || v === 'dark' || v === 'auto' ? v : 'auto';
};

const systemPrefersDark = (): boolean =>
  typeof window !== 'undefined' &&
  typeof window.matchMedia === 'function' &&
  window.matchMedia('(prefers-color-scheme: dark)').matches;

const applyDark = (dark: boolean) => {
  if (typeof document === 'undefined') return;
  const root = document.documentElement;
  if (dark) root.classList.add(DARK_CLASS);
  else root.classList.remove(DARK_CLASS);
  // 同步 color-scheme，让原生表单控件、滚动条也跟随
  root.style.colorScheme = dark ? 'dark' : 'light';
};

// 模块级响应式状态（在 initTheme 之前就绪）
import { ref, computed, watch } from 'vue';

const mode = ref<ThemeMode>(storedMode());
const systemDark = ref<boolean>(systemPrefersDark());

const isDark = computed(() =>
  mode.value === 'auto' ? systemDark.value : mode.value === 'dark',
);

let mqListener: ((e: MediaQueryListEvent) => void) | null = null;
let initialized = false;

/** 在应用挂载前同步调用，避免首屏闪烁。 */
export function initTheme(): void {
  if (initialized) return;
  initialized = true;

  applyDark(isDark.value);

  // 监听系统主题变化
  if (
    typeof window !== 'undefined' &&
    typeof window.matchMedia === 'function'
  ) {
    const mq = window.matchMedia('(prefers-color-scheme: dark)');
    systemDark.value = mq.matches;
    mqListener = (e) => {
      systemDark.value = e.matches;
    };
    // Safari < 14 使用 addListener
    if (typeof mq.addEventListener === 'function') {
      mq.addEventListener('change', mqListener);
    } else if (typeof (mq as MediaQueryList).addListener === 'function') {
      (mq as MediaQueryList).addListener(mqListener);
    }
  }

  // 主题变化时同步 DOM
  watch(isDark, (v) => applyDark(v), { immediate: true });
}

export function useTheme() {
  const setMode = (m: ThemeMode) => {
    mode.value = m;
    try {
      localStorage.setItem(STORAGE_KEY, m);
    } catch {
      /* localStorage 不可用时静默降级 */
    }
  };

  const toggle = () => {
    setMode(isDark.value ? 'light' : 'dark');
  };

  return {
    mode,
    isDark,
    systemDark,
    setMode,
    toggle,
  };
}
