<script setup lang="ts">
import { watch } from 'vue';
import PwaPrompts from '@/components/PwaPrompts.vue';
import ToastHost from '@/components/ToastHost.vue';
import { useAuthStore } from '@/stores/auth';
import { useGoalsStore } from '@/stores/goals';
import { useHabitsStore } from '@/stores/habits';
import { router } from '@/router';
import { i18n, translate } from '@/i18n';
import { useI18n } from 'vue-i18n';
import { useOnline } from '@/composables/useOnline';
import { useToast } from '@/composables/useToast';
import { useToday } from '@/composables/useToday';

const { t } = useI18n();
const toast = useToast();
const auth = useAuthStore();
const habits = useHabitsStore();
const goals = useGoalsStore();

// Signing out (by choice or by an expired token) clears every user-scoped
// store and returns to the sign-in screen.
watch(
  () => auth.isAuthenticated,
  (signedIn) => {
    if (signedIn) return;
    habits.reset();
    goals.reset();
    if (!router.currentRoute.value.meta.guestOnly) void router.replace({ name: 'login' });
  },
);

// Offline check-ins are sent as soon as there is a chance to: the device
// reconnects, the app comes back to the foreground, or the session is
// restored on launch.
async function syncOutbox() {
  if (!auth.user) return;
  const result = await habits.sync().catch(() => null);
  if (!result) return;
  if (result.sent) toast.show(t('sync.synced', { n: result.sent }, result.sent), 'success');
  for (const r of result.rejected) toast.show(t('sync.rejected', { message: r.message }), 'error', undefined, 6000);
}

const online = useOnline();
const today = useToday();
watch(online, (isOnline) => isOnline && void syncOutbox());
watch(() => auth.user?.id, (id) => id !== undefined && void syncOutbox(), { immediate: true });
document.addEventListener('visibilitychange', () => document.visibilityState === 'visible' && void syncOutbox());
// A queue made yesterday is still synced against today's date for stats.
watch(today, () => void syncOutbox());
// The server being down while the phone is online fires no event at all, so
// a non-empty queue is also retried every 30 s (a no-op when it is empty).
window.setInterval(() => void syncOutbox(), 30_000);

// Switching language re-titles the current tab without waiting for a navigation.
watch(i18n.global.locale, () => {
  const key = router.currentRoute.value.meta.title;
  document.title = key ? `${translate(`titles.${key}`)} · Habit Shaper` : 'Habit Shaper';
});
</script>

<template>
  <RouterView />
  <PwaPrompts />
  <ToastHost />
</template>
