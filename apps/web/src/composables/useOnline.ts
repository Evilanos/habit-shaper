import { readonly, ref } from 'vue';

const online = ref(typeof navigator === 'undefined' ? true : navigator.onLine);

if (typeof window !== 'undefined') {
  window.addEventListener('online', () => (online.value = true));
  window.addEventListener('offline', () => (online.value = false));
}

/** Reactive connectivity. Mutating controls bind `:disabled="!online"`. */
export function useOnline() {
  return readonly(online);
}
