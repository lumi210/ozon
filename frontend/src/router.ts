import { createRouter, createWebHistory } from 'vue-router';
import { session } from './api';
import { recoverRelease } from './release-recovery';
export const router = createRouter({ history: createWebHistory(), routes: [
  { path: '/', component: () => import('./views/Landing.vue') },
  { path: '/login', component: () => import('./views/Login.vue') },
  { path: '/:pathMatch(.*)*', component: () => import('./views/Workspace.vue') },
] });
router.beforeEach(to => { if (!session()?.access_token && to.path !== '/' && to.path !== '/login') return { path: '/login', query: { redirect: to.fullPath } }; if (session()?.access_token && to.path === '/login') return '/dashboard'; });
window.addEventListener('session-expired', () => router.replace('/login'));
router.onError((error, to) => { recoverRelease(error, to.fullPath); });
