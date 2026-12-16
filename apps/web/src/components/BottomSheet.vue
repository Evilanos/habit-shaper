<script setup lang="ts">
import { nextTick, ref, watch } from 'vue';
import { useI18n } from 'vue-i18n';
import AppIcon from './AppIcon.vue';

/**
 * A modal built on <dialog>, so focus trapping, Escape and the backdrop come
 * from the browser. Slides up from the bottom on phones, centres on wide
 * screens — the native pattern on each.
 */
const props = defineProps<{ open: boolean; title: string }>();
const emit = defineEmits<{ close: [] }>();
const dialog = ref<HTMLDialogElement | null>(null);
const { t } = useI18n();

watch(
  () => props.open,
  async (open) => {
    await nextTick();
    const el = dialog.value;
    if (!el) return;
    if (open && !el.open) el.showModal();
    if (!open && el.open) el.close();
  },
  { immediate: true },
);

function onBackdrop(e: MouseEvent) {
  if (e.target === dialog.value) emit('close');
}
</script>

<template>
  <dialog
    ref="dialog"
    class="sheet"
    :aria-label="title"
    @cancel.prevent="emit('close')"
    @click="onBackdrop"
  >
    <div class="sheet__body">
      <header class="sheet__header">
        <h2>{{ title }}</h2>
        <button type="button" class="btn btn--ghost btn--icon" :aria-label="t('common.close')" @click="emit('close')">
          <AppIcon name="close" />
        </button>
      </header>
      <slot v-if="open" />
    </div>
  </dialog>
</template>

<style scoped>
.sheet {
  width: 100%; max-width: 100%; max-height: 92dvh;
  margin: auto 0 0; padding: 0; border: 0;
  border-radius: var(--radius-lg) var(--radius-lg) 0 0;
  background: var(--surface); color: var(--text); box-shadow: var(--shadow-sheet);
}
.sheet[open] { animation: up 0.22s ease-out; }
.sheet::backdrop { background: rgba(0, 0, 0, 0.45); }
.sheet__body {
  padding: var(--space-4) var(--space-4) calc(var(--space-5) + var(--safe-bottom));
  overflow-y: auto;
}
.sheet__header { display: flex; align-items: center; justify-content: space-between; margin-bottom: var(--space-3); }

@media (min-width: 640px) {
  .sheet { max-width: 520px; margin: auto; border-radius: var(--radius-lg); }
  .sheet__body { padding-bottom: var(--space-5); }
}
@keyframes up { from { transform: translateY(40px); opacity: 0; } }
</style>
