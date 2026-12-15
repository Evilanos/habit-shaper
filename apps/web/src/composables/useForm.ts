import { ref } from 'vue';
import { ApiError, messageOf } from '@/api/client';

/**
 * Submission state for a form: a busy flag, per-field errors from the API's
 * `fields`, and one banner message for anything not tied to a field.
 */
export function useForm() {
  const busy = ref(false);
  const fieldErrors = ref<Record<string, string>>({});
  const formError = ref<string | null>(null);

  async function submit<T>(action: () => Promise<T>): Promise<T | undefined> {
    if (busy.value) return undefined;
    busy.value = true;
    fieldErrors.value = {};
    formError.value = null;
    try {
      return await action();
    } catch (e) {
      if (e instanceof ApiError && Object.keys(e.fields).length > 0) {
        fieldErrors.value = e.fields;
      } else {
        formError.value = messageOf(e);
      }
      return undefined;
    } finally {
      busy.value = false;
    }
  }

  return { busy, fieldErrors, formError, submit };
}
