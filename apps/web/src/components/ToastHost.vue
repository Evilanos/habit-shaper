<script setup lang="ts">
import { useToast } from '@/composables/useToast';

const { toasts, dismiss } = useToast();
</script>

<template>
  <div class="toasts" role="status" aria-live="polite">
    <TransitionGroup name="toast">
      <div v-for="t in toasts" :key="t.id" class="toast" :class="`toast--${t.tone}`">
        <span>{{ t.message }}</span>
        <button
          v-if="t.action"
          type="button"
          class="toast__action"
          @click="
            t.action.run();
            dismiss(t.id);
          "
        >
          {{ t.action.label }}
        </button>
      </div>
    </TransitionGroup>
  </div>
</template>

<style scoped>
.toasts {
  position: fixed; left: 0; right: 0; z-index: 60;
  bottom: calc(var(--tabbar-h) + var(--safe-bottom) + var(--space-3));
  display: grid; justify-items: center; gap: var(--space-2);
  padding: 0 var(--space-4); pointer-events: none;
}
.toast {
  display: flex; align-items: center; gap: var(--space-3);
  max-width: 480px; padding: var(--space-3) var(--space-4);
  border-radius: var(--radius-pill); background: #1c1c1a; color: #fff;
  font-size: var(--text-sm); box-shadow: var(--shadow-sheet); pointer-events: auto;
}
.toast--error { background: var(--danger); }
.toast__action {
  border: 0; background: none; color: #9fe3c0; font: inherit; font-weight: 700; cursor: pointer;
}
.toast-enter-from, .toast-leave-to { opacity: 0; transform: translateY(8px); }
.toast-enter-active, .toast-leave-active { transition: all 0.2s ease; }
</style>
