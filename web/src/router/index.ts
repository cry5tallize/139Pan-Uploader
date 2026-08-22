/**
 * 路由配置 + 守卫。
 *
 * 守卫规则（BACKEND_API.md "前端如何进入初始化页面"）：
 * - 首次进入调用 GET /bootstrap/status；
 * - 未初始化时跳转 /setup，已初始化时访问 /setup 跳回 /；
 * - 状态在 bootstrap store 中缓存，避免每次跳转都请求。
 */

import {
  createRouter,
  createWebHistory,
  type RouteRecordRaw,
} from 'vue-router';
import { useBootstrapStore } from '@/stores/bootstrap';

const routes: RouteRecordRaw[] = [
  {
    path: '/s/:token',
    name: 'public-share',
    component: () => import('@/views/ShareView.vue'),
    meta: { public: true, title: '文件分享' },
  },
  {
    path: '/setup',
    name: 'setup',
    component: () => import('@/views/SetupView.vue'),
    meta: { public: true, title: '初始化' },
  },
  {
    path: '/',
    component: () => import('@/layouts/MainLayout.vue'),
    children: [
      {
        path: '',
        name: 'home',
        redirect: { name: 'local' },
      },
      {
        path: 'local',
        name: 'local',
        component: () => import('@/views/LocalView.vue'),
        meta: { title: '本地文件', icon: 'Folder' },
      },
      {
        path: 'cloud',
        name: 'cloud',
        component: () => import('@/views/CloudView.vue'),
        meta: { title: '个人网盘', icon: 'Cloudy' },
      },
      {
        path: 'transfers',
        name: 'transfers',
        component: () => import('@/views/TransfersView.vue'),
        meta: { title: '传输任务', icon: 'Upload' },
      },
      {
        path: 'settings',
        name: 'settings',
        component: () => import('@/views/SettingsView.vue'),
        meta: { title: '设置', icon: 'Setting' },
      },
      {
        path: 'shares',
        name: 'shares',
        component: () => import('@/views/SharesView.vue'),
        meta: { title: '分享管理', icon: 'Share' },
      },
    ],
  },
  {
    path: '/:pathMatch(.*)*',
    redirect: '/',
  },
];

export const router = createRouter({
  history: createWebHistory(import.meta.env.BASE_URL),
  routes,
  scrollBehavior() {
    return { top: 0 };
  },
});

let bootstrapLoaded = false;

router.beforeEach(async (to) => {
  const bootstrap = useBootstrapStore();

  // 首次进入或状态未知时拉取一次
  if (!bootstrapLoaded) {
    bootstrapLoaded = true;
    try {
      await bootstrap.load();
    } catch {
      // 后端不可用时也允许进入 /setup（用户可看到错误并重试）
    }
  }

  const initialized = bootstrap.initialized;

  // 公开分享页不依赖管理端初始化向导，必须允许访客直接访问。
  if (to.meta?.public && to.name === 'public-share') {
    return true;
  }

  // 未初始化：除 /setup 外全部跳转
  if (!initialized) {
    if (to.name !== 'setup') {
      return { name: 'setup' };
    }
    return true;
  }

  // 已初始化：访问 /setup 跳回首页
  if (to.name === 'setup') {
    return { name: 'home' };
  }

  return true;
});

router.afterEach((to) => {
  const base = '139Pan Manager';
  document.title = to.meta?.title ? `${to.meta.title} · ${base}` : base;
});
