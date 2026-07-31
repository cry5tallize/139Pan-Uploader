import { defineConfig } from '@rsbuild/core';
import { pluginVue } from '@rsbuild/plugin-vue';
import { pluginSass } from '@rsbuild/plugin-sass';
import AutoImport from 'unplugin-auto-import/rspack';
import Components from 'unplugin-vue-components/rspack';
import { ElementPlusResolver } from 'unplugin-vue-components/resolvers';

// Docs: https://rsbuild.rs/config/
export default defineConfig({
  plugins: [pluginVue(), pluginSass()],
  html: {
    title: '139Pan Manager',
    favicon: './public/favicon.png',
    // 注入字体：Plus Jakarta Sans（英文展示）+ Noto Sans SC（中文）+ JetBrains Mono（代码）
    // 加载失败时自动回退到系统字体（见 styles/global.scss 的 var(--font-sans)）
    tags: [
      { tag: 'link', attrs: { rel: 'preconnect', href: 'https://fonts.googleapis.com' } },
      {
        tag: 'link',
        attrs: { rel: 'preconnect', href: 'https://fonts.gstatic.com', crossorigin: '' },
      },
      {
        tag: 'link',
        attrs: {
          rel: 'stylesheet',
          href: 'https://fonts.googleapis.com/css2?family=Plus+Jakarta+Sans:wght@400;500;600;700;800&family=Noto+Sans+SC:wght@400;500;600;700&family=JetBrains+Mono:wght@400;500;600&display=swap',
        },
      },
    ],
  },
  tools: {
    rspack: (config) => {
      config.plugins = config.plugins || [];
      config.plugins.push(
        AutoImport({
          imports: ['vue', 'vue-router', 'pinia'],
          resolvers: [ElementPlusResolver()],
          dts: 'auto-imports.d.ts',
        }),
      );
      config.plugins.push(
        Components({
          // 自动扫描 src/components 下的本地组件（PascalCase 文件名）
          dirs: ['src/components'],
          extensions: ['vue'],
          directoryAsNamespace: true,
          resolvers: [ElementPlusResolver()],
          dts: 'components.d.ts',
        }),
      );
      return config;
    },
  },
  server: {
    port: 3000,
    proxy: {
      // 后端 API 文档要求前端使用相对路径 /api/v1/...，由 dev 代理转发到 Go 服务
      '/api': {
        target: 'http://127.0.0.1:13005',
        changeOrigin: true,
      },
    },
  },
});
