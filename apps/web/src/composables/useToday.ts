import { onScopeDispose, readonly, ref } from 'vue';
import { localToday } from '@/lib/dates';

/**
 * The user's current calendar day, kept fresh.
 *
 * An installed PWA can sit in the background overnight; when it comes back
 * to the foreground "today" must roll over, or the next tap would mark
 * yesterday. The day is re-read on focus, on visibility change and once a
 * minute, and the ref only changes when the day actually does.
 */
const today = ref(localToday());
let listeners = 0;
let timer: number | undefined;

function refresh() {
  const now = localToday();
  if (now !== today.value) today.value = now;
}

export function useToday() {
  if (listeners++ === 0) {
    window.addEventListener('focus', refresh);
    document.addEventListener('visibilitychange', refresh);
    timer = window.setInterval(refresh, 60_000);
  }
  onScopeDispose(() => {
    if (--listeners === 0) {
      window.removeEventListener('focus', refresh);
      document.removeEventListener('visibilitychange', refresh);
      window.clearInterval(timer);
    }
  });
  return readonly(today);
}

/** Non-reactive read for stores and one-off calls. */
export function currentDay(): string {
  refresh();
  return today.value;
}
