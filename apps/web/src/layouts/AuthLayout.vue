<script setup lang="ts">
defineProps<{ title: string; subtitle: string }>();
</script>

<template>
  <div class="auth">
    <div class="auth__panel">
      <div class="auth__brand">
        <img src="/icons/icon-192.png" alt="" width="56" height="56" />
        <p class="muted small">{{ $t('app.name') }}</p>
      </div>
      <h1>{{ title }}</h1>
      <p class="muted">{{ subtitle }}</p>
      <slot />
    </div>
  </div>
</template>

<style scoped>
.auth {
  min-height: 100dvh; display: grid; place-items: center;
  padding: calc(var(--space-5) + var(--safe-top)) var(--space-4) calc(var(--space-5) + var(--safe-bottom));
  background:
    radial-gradient(circle at 20% 0%, var(--build-soft), transparent 55%),
    radial-gradient(circle at 100% 100%, var(--break-soft), transparent 50%), var(--bg);
}
.auth__panel { width: 100%; max-width: 400px; display: grid; gap: var(--space-3); }
.auth__brand { display: grid; justify-items: start; gap: var(--space-2); margin-bottom: var(--space-3); }
.auth__brand img { border-radius: 14px; box-shadow: var(--shadow-card); }
</style>
