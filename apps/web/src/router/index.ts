import { createRouter, createWebHistory } from 'vue-router';
import { translate } from '@/i18n';
import { useAuthStore } from '@/stores/auth';

declare module 'vue-router' {
  interface RouteMeta {
    /** Reachable without signing in; signed-in users are sent home instead. */
    guestOnly?: boolean;
    /** Key under `titles.` in the message catalog. */
    title?: string;
  }
}

export const router = createRouter({
  history: createWebHistory(),
  scrollBehavior: (_to, _from, saved) => saved ?? { top: 0 },
  routes: [
    { path: '/login', name: 'login', component: () => import('@/views/LoginView.vue'), meta: { guestOnly: true, title: 'login' } },
    { path: '/register', name: 'register', component: () => import('@/views/RegisterView.vue'), meta: { guestOnly: true, title: 'register' } },
    {
      path: '/',
      component: () => import('@/layouts/AppShell.vue'),
      children: [
        { path: '', name: 'today', component: () => import('@/views/TodayView.vue'), meta: { title: 'today' } },
        { path: 'habits/:id', name: 'habit', component: () => import('@/views/HabitDetailView.vue'), props: (r) => ({ id: Number(r.params.id) }), meta: { title: 'habit' } },
        { path: 'goals', name: 'goals', component: () => import('@/views/GoalsView.vue'), meta: { title: 'goals' } },
        { path: 'insights', name: 'insights', component: () => import('@/views/InsightsView.vue'), meta: { title: 'insights' } },
        { path: 'profile', name: 'profile', component: () => import('@/views/ProfileView.vue'), meta: { title: 'profile' } },
      ],
    },
    { path: '/:pathMatch(.*)*', redirect: '/' },
  ],
});

router.beforeEach(async (to) => {
  const auth = useAuthStore();
  if (!auth.ready) await auth.bootstrap();

  const guestOnly = to.matched.some((r) => r.meta.guestOnly);
  if (guestOnly && auth.isAuthenticated) return { name: 'today' };
  if (!guestOnly && !auth.isAuthenticated) {
    return { name: 'login', query: to.fullPath !== '/' ? { next: to.fullPath } : undefined };
  }
  return true;
});

router.afterEach((to) => {
  document.title = to.meta.title ? `${translate(`titles.${to.meta.title}`)} · Habit Shaper` : 'Habit Shaper';
});
