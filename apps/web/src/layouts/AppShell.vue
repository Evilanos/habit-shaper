<script setup lang="ts">
import { useI18n } from 'vue-i18n';
import { useRoute } from 'vue-router';
import AppIcon from '@/components/AppIcon.vue';
import type { IconName } from '@/components/icons';

const { t } = useI18n();
const tabs: { to: string; label: string; icon: IconName }[] = [
  { to: '/', label: 'nav.today', icon: 'today' },
  { to: '/goals', label: 'nav.goals', icon: 'goals' },
  { to: '/insights', label: 'nav.insights', icon: 'insights' },
  { to: '/profile', label: 'nav.profile', icon: 'profile' },
];

const route = useRoute();
/** A habit's detail page belongs to the Today tab it was opened from. */
function isActive(to: string): boolean {
  if (to === '/') return route.path === '/' || route.path.startsWith('/habits/');
  return route.path.startsWith(to);
}
</script>

<template>
  <div class="shell">
    <main class="shell__main">
      <RouterView v-slot="{ Component }">
        <Transition name="fade" mode="out-in">
          <component :is="Component" />
        </Transition>
      </RouterView>
    </main>

    <!-- Bottom tab bar on phones, a left rail on wide screens: the native pattern for each. -->
    <nav class="tabbar" :aria-label="t('nav.main')">
      <div class="tabbar__brand">
        <img src="/favicon.svg" alt="" width="28" height="28" />
        <span>Habit Shaper</span>
      </div>
      <RouterLink
        v-for="tab in tabs"
        :key="tab.to"
        :to="tab.to"
        class="tabbar__item"
        :class="{ 'is-active': isActive(tab.to) }"
        :aria-current="isActive(tab.to) ? 'page' : undefined"
      >
        <AppIcon :name="tab.icon" />
        <span>{{ t(tab.label) }}</span>
      </RouterLink>
    </nav>
  </div>
</template>

<style scoped>
.shell__main {
  max-width: var(--content-max); margin: 0 auto;
  padding: calc(var(--space-4) + var(--safe-top)) var(--space-4)
    calc(var(--tabbar-h) + var(--safe-bottom) + var(--space-6));
}

.tabbar {
  position: fixed; left: 0; right: 0; bottom: 0; z-index: 50;
  display: grid; grid-template-columns: repeat(4, 1fr);
  height: calc(var(--tabbar-h) + var(--safe-bottom)); padding-bottom: var(--safe-bottom);
  background: color-mix(in srgb, var(--surface) 88%, transparent);
  backdrop-filter: blur(14px); -webkit-backdrop-filter: blur(14px);
  border-top: 1px solid var(--border);
}
.tabbar__brand { display: none; }
.tabbar__item {
  display: grid; place-items: center; align-content: center; gap: 2px;
  color: var(--text-muted); text-decoration: none; font-size: var(--text-xs); font-weight: 600;
}
.tabbar__item.is-active { color: var(--brand); }

@media (min-width: 900px) {
  .tabbar {
    top: 0; right: auto; width: 220px; height: auto;
    grid-template-columns: 1fr; grid-auto-rows: min-content; gap: var(--space-1);
    padding: var(--space-5) var(--space-3); border-top: 0; border-right: 1px solid var(--border);
  }
  .tabbar__brand {
    display: flex; align-items: center; gap: var(--space-2);
    margin: 0 var(--space-2) var(--space-5); font-weight: 700;
  }
  .tabbar__item {
    display: flex; justify-content: flex-start; gap: var(--space-3);
    padding: var(--space-3); border-radius: var(--radius-md); font-size: var(--text-sm);
  }
  .tabbar__item.is-active { background: var(--build-soft); }
  .shell__main { padding-left: calc(220px + var(--space-5)); max-width: calc(var(--content-max) + 220px); padding-bottom: var(--space-7); }
}

.fade-enter-from, .fade-leave-to { opacity: 0; }
.fade-enter-active, .fade-leave-active { transition: opacity 0.12s ease; }
</style>
