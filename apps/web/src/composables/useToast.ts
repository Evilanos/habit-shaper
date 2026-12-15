import { readonly, ref } from 'vue';

export interface Toast {
  id: number;
  message: string;
  tone: 'info' | 'success' | 'error';
  action?: { label: string; run: () => void };
}

const toasts = ref<Toast[]>([]);
let next = 1;

/** Short, non-blocking feedback — "Marked done", "Couldn't save", with an optional Undo. */
export function useToast() {
  function show(message: string, tone: Toast['tone'] = 'info', action?: Toast['action'], ms = 3500) {
    const id = next++;
    toasts.value = [...toasts.value.slice(-2), { id, message, tone, action }];
    window.setTimeout(() => dismiss(id), ms);
  }
  function dismiss(id: number) {
    toasts.value = toasts.value.filter((t) => t.id !== id);
  }
  return { toasts: readonly(toasts), show, dismiss };
}
