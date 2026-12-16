import { computed, ref } from 'vue';
import { pushApi } from '@/api/endpoints';

/**
 * Web Push on this device: whether it can work here, whether the user has
 * allowed it, and turning it on or off.
 *
 * The states map to what the person can do about them:
 *  - unsupported: this browser cannot receive pushes at all;
 *  - needs-install: iOS delivers pushes only to a Home Screen app;
 *  - denied: blocked in browser settings, only the user can undo it;
 *  - off / on: the toggle.
 */
export type PushState = 'loading' | 'unsupported' | 'needs-install' | 'denied' | 'off' | 'on';

const state = ref<PushState>('loading');

function isIos(): boolean {
  return /iphone|ipad|ipod/i.test(navigator.userAgent) ||
    (navigator.platform === 'MacIntel' && navigator.maxTouchPoints > 1);
}

function isStandalone(): boolean {
  return window.matchMedia('(display-mode: standalone)').matches ||
    (navigator as Navigator & { standalone?: boolean }).standalone === true;
}

/** The VAPID key arrives base64url-encoded; PushManager wants raw bytes. */
export function base64UrlToBytes(value: string): Uint8Array<ArrayBuffer> {
  const padded = value.replace(/-/g, '+').replace(/_/g, '/').padEnd(Math.ceil(value.length / 4) * 4, '=');
  const raw = atob(padded);
  const out = new Uint8Array(new ArrayBuffer(raw.length));
  for (let i = 0; i < raw.length; i++) out[i] = raw.charCodeAt(i);
  return out;
}

async function registration(): Promise<ServiceWorkerRegistration | null> {
  if (!('serviceWorker' in navigator)) return null;
  // In `vite dev` no worker is registered; ready would never resolve.
  const reg = await navigator.serviceWorker.getRegistration();
  return reg ? navigator.serviceWorker.ready : null;
}

async function refresh(): Promise<void> {
  if (!('PushManager' in window) || !('Notification' in window)) {
    state.value = isIos() && !isStandalone() ? 'needs-install' : 'unsupported';
    return;
  }
  if (Notification.permission === 'denied') {
    state.value = 'denied';
    return;
  }
  const reg = await registration();
  if (!reg) {
    state.value = 'unsupported';
    return;
  }
  state.value = (await reg.pushManager.getSubscription()) ? 'on' : 'off';
}

async function enable(): Promise<void> {
  const permission = await Notification.requestPermission();
  if (permission !== 'granted') {
    state.value = permission === 'denied' ? 'denied' : 'off';
    return;
  }
  const reg = await registration();
  if (!reg) throw new Error('Service worker unavailable');
  const key = await pushApi.publicKey();
  const subscription = await reg.pushManager.subscribe({
    userVisibleOnly: true,
    applicationServerKey: base64UrlToBytes(key),
  });
  await pushApi.subscribe(subscription.toJSON());
  state.value = 'on';
}

async function disable(): Promise<void> {
  const reg = await registration();
  const subscription = await reg?.pushManager.getSubscription();
  if (subscription) {
    // Server first, while we still know the endpoint; then the browser.
    await pushApi.unsubscribe(subscription.endpoint).catch(() => undefined);
    await subscription.unsubscribe();
  }
  state.value = 'off';
}

/**
 * Detaches this device on sign-out, so the next person to sign in on a shared
 * phone does not receive the previous user's reminders. Best effort: the
 * server also prunes subscriptions the push service reports gone.
 */
export async function detachDevicePush(): Promise<void> {
  try {
    await disable();
  } catch {
    /* offline or no worker: the browser-side unsubscribe is what matters */
  }
}

export function usePush() {
  if (state.value === 'loading') void refresh();
  return {
    state: computed(() => state.value),
    refresh,
    enable,
    disable,
    sendTest: pushApi.test,
  };
}
