<script setup lang="ts">
/** Label, control, hint and error wired together with the right aria ids. */
defineProps<{ id: string; label: string; error?: string; hint?: string }>();
</script>

<template>
  <div class="field">
    <label class="field__label" :for="id">{{ label }}</label>
    <slot :describedby="error ? `${id}-error` : hint ? `${id}-hint` : undefined" :invalid="!!error" />
    <p v-if="error" :id="`${id}-error`" class="field__error">{{ error }}</p>
    <p v-else-if="hint" :id="`${id}-hint`" class="field__hint">{{ hint }}</p>
  </div>
</template>
