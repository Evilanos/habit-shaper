import { defineStore } from 'pinia';
import { computed, ref } from 'vue';
import { setUnauthorizedHandler, tokenStore } from '@/api/client';
import { authApi } from '@/api/endpoints';
import type { AuthResponse, PublicUser } from '@/api/types';
import { detachDevicePush } from '@/composables/usePush';
import { outbox } from '@/offline/outbox';
import { sendQueued } from '@/offline/send';
import { currentLocale } from '@/i18n';

/**
 * The cached API responses belong to whoever was signed in. On sign-out they
 * are dropped so the next person on a shared phone cannot read them offline.
 */
async function clearApiCache() {
  try {
    if ('caches' in window) await caches.delete('api-reads');
  } catch {
    /* no cache storage available */
  }
}

function deviceTimezone(): string {
  try {
    return Intl.DateTimeFormat().resolvedOptions().timeZone || 'UTC';
  } catch {
    return 'UTC';
  }
}

export const useAuthStore = defineStore('auth', () => {
  const user = ref<PublicUser | null>(null);
  const token = ref<string | null>(tokenStore.get());
  const ready = ref(false);
  let signingOut = false;

  const isAuthenticated = computed(() => token.value !== null);
  const name = computed(() => user.value?.displayName || user.value?.email.split('@')[0] || '');

  function accept(res: AuthResponse) {
    token.value = res.token;
    user.value = res.user;
    tokenStore.set(res.token);
  }

  /**
   * Tells the server this device's timezone and language when they differ
   * from what it has, so reminders arrive at local time, in the right words.
   * A phone that travels reports its new zone on the next launch.
   */
  async function syncDevice() {
    const timezone = deviceTimezone();
    const locale = currentLocale();
    if (!user.value || (user.value.timezone === timezone && user.value.locale === locale)) return;
    try {
      user.value = await authApi.updateDevice({ timezone, locale });
    } catch {
      /* offline or an unknown zone: reminders keep the last known values */
    }
  }

  async function login(email: string, password: string) {
    accept(await authApi.login({ email, password }));
    void syncDevice();
  }

  async function register(email: string, password: string, displayName: string | null) {
    accept(await authApi.register({ email, password, displayName }));
    void syncDevice();
  }

  /**
   * Signs out: detaches this device from push first (it still needs the
   * token to tell the server), then forgets the session. Re-entrant calls —
   * e.g. a 401 raised while detaching — are ignored.
   */
  async function logout() {
    if (signingOut) return;
    signingOut = true;
    try {
      const id = user.value?.id;
      if (id !== undefined) {
        // Last chance to send offline check-ins with this session; whatever
        // is still unsent is dropped rather than left for the next account.
        if (token.value && navigator.onLine) await outbox.flush(id, sendQueued).catch(() => undefined);
        outbox.clearUser(id);
      }
      if (token.value) await detachDevicePush();
    } finally {
      token.value = null;
      user.value = null;
      tokenStore.set(null);
      void clearApiCache();
      signingOut = false;
    }
  }

  /** Restores the session on boot. Offline, the stored token is trusted until the API says otherwise. */
  async function bootstrap() {
    if (token.value) {
      try {
        user.value = await authApi.me();
        void syncDevice();
      } catch {
        /* a 401 already signed the user out via the handler; offline keeps the token */
      }
    }
    ready.value = true;
  }

  async function updateProfile(displayName: string | null) {
    user.value = await authApi.updateProfile({ displayName });
  }

  /** Every other device is signed out; this one switches to the fresh token. */
  async function changePassword(currentPassword: string, newPassword: string) {
    accept(await authApi.changePassword({ currentPassword, newPassword }));
  }

  async function signOutOtherDevices() {
    accept(await authApi.revokeSessions());
  }

  setUnauthorizedHandler(() => void logout());

  return {
    user, token, ready, isAuthenticated, name,
    login, register, logout, bootstrap, updateProfile, changePassword, signOutOtherDevices, syncDevice,
  };
});
