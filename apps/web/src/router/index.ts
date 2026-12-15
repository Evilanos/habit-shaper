import { createRouter, createWebHistory } from 'vue-router';
import { useAuthStore } from '@/stores/auth';

declare module 'vue-router' {
  interface RouteMeta {
    /** Reachable without signing in; signed-in users are sent home instead. */
    guestOnly?: boolean;
    title?: string;
  }
}

export const router = createRouter({
  history: createWebHistory(),
  scrollBehavior: (_to, _from, saved) => saved ?? { top: 0 },
  routes: [
    { path: '/login', name: 'login', component: () => import('@/views/LoginView.vue'), meta: { guestOnly: true, title: 'Sign in' } },
    { path: '/register', name: 'register', component: () => import('@/views/RegisterView.vue'), meta: { guestOnly: true, title: 'Create account' } },
    {
      path: '/',
      component: () => import('@/layouts/AppShell.vue'),
      children: [
        { path: '', name: 'today', component: () => import('@/views/TodayView.vue'), meta: { title: 'Today' } },
        { path: 'habits/:id', name: 'habit', component: () => import('@/views/HabitDetailView.vue'), props: (r) => ({ id: Number(r.params.id) }), meta: { title: 'Habit' } },
        { path: 'goals', name: 'goals', component: () => import('@/views/GoalsView.vue'), meta: { title: 'Goals' } },
        { path: 'insights', name: 'insights', component: () => import('@/views/InsightsView.vue'), meta: { title: 'Insights' } },
        { path: 'profile', name: 'profile', component: () => import('@/views/ProfileView.vue'), meta: { title: 'Profile' } },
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
  document.title = to.meta.title ? `${to.meta.title} · Habit Shaper` : 'Habit Shaper';
});
