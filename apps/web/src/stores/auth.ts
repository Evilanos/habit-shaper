import { defineStore } from 'pinia';
import { computed, ref } from 'vue';
import { setUnauthorizedHandler, tokenStore } from '@/api/client';
import { authApi } from '@/api/endpoints';
import type { AuthResponse, PublicUser } from '@/api/types';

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

export const useAuthStore = defineStore('auth', () => {
  const user = ref<PublicUser | null>(null);
  const token = ref<string | null>(tokenStore.get());
  const ready = ref(false);

  const isAuthenticated = computed(() => token.value !== null);
  const name = computed(() => user.value?.displayName || user.value?.email.split('@')[0] || '');

  function accept(res: AuthResponse) {
    token.value = res.token;
    user.value = res.user;
    tokenStore.set(res.token);
  }

  async function login(email: string, password: string) {
    accept(await authApi.login({ email, password }));
  }

  async function register(email: string, password: string, displayName: string | null) {
    accept(await authApi.register({ email, password, displayName }));
  }

  function logout() {
    token.value = null;
    user.value = null;
    tokenStore.set(null);
    void clearApiCache();
  }

  /** Restores the session on boot. Offline, the stored token is trusted until the API says otherwise. */
  async function bootstrap() {
    if (token.value) {
      try {
        user.value = await authApi.me();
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

  setUnauthorizedHandler(logout);

  return {
    user, token, ready, isAuthenticated, name,
    login, register, logout, bootstrap, updateProfile, changePassword, signOutOtherDevices,
  };
});
