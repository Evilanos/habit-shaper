<script setup lang="ts">
import { watch } from 'vue';
import PwaPrompts from '@/components/PwaPrompts.vue';
import ToastHost from '@/components/ToastHost.vue';
import { useAuthStore } from '@/stores/auth';
import { useGoalsStore } from '@/stores/goals';
import { useHabitsStore } from '@/stores/habits';
import { router } from '@/router';
import { i18n, translate } from '@/i18n';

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
