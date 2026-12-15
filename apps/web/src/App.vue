<script setup lang="ts">
import { watch } from 'vue';
import PwaPrompts from '@/components/PwaPrompts.vue';
import ToastHost from '@/components/ToastHost.vue';
import { useAuthStore } from '@/stores/auth';
import { useGoalsStore } from '@/stores/goals';
import { useHabitsStore } from '@/stores/habits';
import { router } from '@/router';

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
</script>

<template>
  <RouterView />
  <PwaPrompts />
  <ToastHost />
</template>
