import { createApp } from 'vue';
import App from '@/App.vue';
import { router } from '@/router';
import { createPinia } from 'pinia';
import { initTheme } from '@/composables/useTheme';

// 全局样式（含 Element Plus 暗黑模式 css-vars）
import '@/styles/index.scss';

// 在挂载前同步应用主题，避免首屏闪烁
initTheme();

const app = createApp(App);
app.use(createPinia());
app.use(router);
app.mount('#root');
