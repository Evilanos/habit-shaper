<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref } from 'vue';
import { useI18n } from 'vue-i18n';
import { useRegisterSW } from 'virtual:pwa-register/vue';
import { useOnline } from '@/composables/useOnline';
import AppIcon from './AppIcon.vue';

/**
 * Everything that makes the web app behave like an installed one:
 *  - an install banner when the browser says the app is installable,
 *  - an iOS hint, because Safari never fires `beforeinstallprompt`,
 *  - an "update available" prompt instead of a silent reload,
 *  - an offline strip while the network is gone.
 */

interface BeforeInstallPromptEvent extends Event {
  prompt(): Promise<void>;
  userChoice: Promise<{ outcome: 'accepted' | 'dismissed' }>;
}

const DISMISS_KEY = 'habit-shaper.install-dismissed';
const online = useOnline();
const { t } = useI18n();
const installEvent = ref<BeforeInstallPromptEvent | null>(null);
const showIosHint = ref(false);

const { needRefresh, offlineReady, updateServiceWorker } = useRegisterSW({
  // Check for a new version hourly while the app stays open.
  onRegisteredSW(_url, registration) {
    if (registration) setInterval(() => void registration.update(), 60 * 60 * 1000);
  },
});

function wasDismissed(): boolean {
  try {
    return localStorage.getItem(DISMISS_KEY) === '1';
  } catch {
    return false;
  }
}

function dismissInstall() {
  installEvent.value = null;
  showIosHint.value = false;
  try {
    localStorage.setItem(DISMISS_KEY, '1');
  } catch {
    /* ignore */
  }
}

async function install() {
  const evt = installEvent.value;
  if (!evt) return;
  await evt.prompt();
  await evt.userChoice;
  installEvent.value = null;
}

function onBeforeInstall(e: Event) {
  e.preventDefault();
  if (!wasDismissed()) installEvent.value = e as BeforeInstallPromptEvent;
}

onMounted(() => {
  window.addEventListener('beforeinstallprompt', onBeforeInstall);
  const standalone =
    window.matchMedia('(display-mode: standalone)').matches ||
    (navigator as Navigator & { standalone?: boolean }).standalone === true;
  const ios = /iphone|ipad|ipod/i.test(navigator.userAgent);
  showIosHint.value = ios && !standalone && !wasDismissed();
  window.setTimeout(() => (offlineReady.value = false), 4000);
});
onBeforeUnmount(() => window.removeEventListener('beforeinstallprompt', onBeforeInstall));
</script>

<template>
  <div v-if="!online" class="offline" role="status">
    <AppIcon name="offline" :size="16" />
    {{ t('pwa.offline') }}
  </div>

  <div v-if="needRefresh" class="banner" role="alert">
    <span>{{ t('pwa.updateReady') }}</span>
    <button type="button" class="btn btn--primary" @click="updateServiceWorker(true)">{{ t('pwa.reload') }}</button>
    <button type="button" class="btn btn--ghost" @click="needRefresh = false">{{ t('pwa.later') }}</button>
  </div>
  <div v-else-if="installEvent" class="banner">
    <img src="/icons/icon-192.png" alt="" width="36" height="36" />
    <span><strong>{{ t('pwa.installTitle') }}</strong><br /><span class="small muted">{{ t('pwa.installBody') }}</span></span>
    <button type="button" class="btn btn--primary" @click="install">{{ t('pwa.install') }}</button>
    <button type="button" class="btn btn--ghost btn--icon" :aria-label="t('pwa.dismiss')" @click="dismissInstall">
      <AppIcon name="close" />
    </button>
  </div>
  <div v-else-if="showIosHint" class="banner">
    <img src="/icons/icon-192.png" alt="" width="36" height="36" />
    <i18n-t keypath="pwa.iosHint" tag="span" class="small">
      <template #share><strong>{{ t('pwa.iosShare') }}</strong></template>
      <template #add><strong>{{ t('pwa.iosAdd') }}</strong></template>
    </i18n-t>
    <button type="button" class="btn btn--ghost btn--icon" :aria-label="t('pwa.dismiss')" @click="dismissInstall">
      <AppIcon name="close" />
    </button>
  </div>
  <div v-else-if="offlineReady" class="banner" role="status">{{ t('pwa.offlineReady') }}</div>
</template>

<style scoped>
.offline {
  position: sticky; top: 0; z-index: 40;
  display: flex; align-items: center; justify-content: center; gap: var(--space-2);
  padding: calc(var(--space-2) + var(--safe-top)) var(--space-4) var(--space-2);
  background: var(--gold-soft); color: var(--gold); font-size: var(--text-xs); font-weight: 600;
  text-align: center;
}
.banner {
  position: fixed; z-index: 55; left: var(--space-3); right: var(--space-3);
  bottom: calc(var(--tabbar-h) + var(--safe-bottom) + var(--space-3));
  display: flex; align-items: center; gap: var(--space-3);
  max-width: 520px; margin: 0 auto; padding: var(--space-3);
  background: var(--surface); border: 1px solid var(--border);
  border-radius: var(--radius-lg); box-shadow: var(--shadow-sheet); font-size: var(--text-sm);
}
.banner > span { flex: 1; }
.banner img { border-radius: 9px; }
</style>
