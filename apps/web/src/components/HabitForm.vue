<script setup lang="ts">
import { reactive } from 'vue';
import type { Habit, HabitInput, HabitType } from '@/api/types';
import FormField from './FormField.vue';

const props = defineProps<{
  habit?: Habit;
  busy: boolean;
  errors: Record<string, string>;
}>();
const emit = defineEmits<{ submit: [input: HabitInput]; cancel: [] }>();

const COLORS = ['#2f7d5d', '#3a6ea5', '#c27c0e', '#1f8a9e', '#8a4f9e', '#b4543a', '#5b6470'];
const ICONS = {
  build: ['🌱', '🧘', '📚', '🏃', '💧', '🥗', '😴', '✍️', '🎸', '🧹'],
  break: ['✋', '📱', '🚭', '🍔', '🍺', '🛒', '🎮', '☕', '🍬', '⏰'],
};

const form = reactive({
  name: props.habit?.name ?? '',
  type: (props.habit?.type ?? 'build') as HabitType,
  description: props.habit?.description ?? '',
  color: props.habit?.color ?? COLORS[0]!,
  icon: props.habit?.icon ?? '',
});

function onSubmit() {
  emit('submit', {
    name: form.name.trim(),
    type: form.type,
    description: form.description.trim() || null,
    color: form.color,
    icon: form.icon || null,
  });
}
</script>

<template>
  <form class="stack" novalidate @submit.prevent="onSubmit">
    <fieldset v-if="!habit" class="kind">
      <legend class="field__label">What kind of habit?</legend>
      <div class="kind__options">
        <label class="kind__option" :class="{ 'is-on': form.type === 'build' }">
          <input v-model="form.type" type="radio" value="build" class="sr-only" />
          <strong>Build</strong><span class="small muted">Something to do every day</span>
        </label>
        <label class="kind__option kind__option--break" :class="{ 'is-on': form.type === 'break' }">
          <input v-model="form.type" type="radio" value="break" class="sr-only" />
          <strong>Break</strong><span class="small muted">Something to stop doing</span>
        </label>
      </div>
      <p class="field__hint">This can't change later — it decides what every logged day means.</p>
    </fieldset>

    <FormField id="habit-name" label="Name" :error="errors.name" v-slot="{ describedby, invalid }">
      <input id="habit-name" v-model="form.name" class="input" maxlength="120" required
        :placeholder="form.type === 'build' ? 'e.g. Meditate' : 'e.g. Doomscrolling'"
        :aria-invalid="invalid" :aria-describedby="describedby" />
    </FormField>

    <FormField id="habit-desc" label="Why it matters (optional)" :error="errors.description" v-slot="{ describedby, invalid }">
      <textarea id="habit-desc" v-model="form.description" class="textarea" maxlength="500"
        :aria-invalid="invalid" :aria-describedby="describedby" />
    </FormField>

    <div class="field">
      <span class="field__label">Icon</span>
      <div class="picker" role="radiogroup" aria-label="Icon">
        <button v-for="i in ICONS[form.type]" :key="i" type="button" class="picker__item" role="radio"
          :aria-checked="form.icon === i" @click="form.icon = form.icon === i ? '' : i">{{ i }}</button>
      </div>
    </div>

    <div class="field">
      <span class="field__label">Color</span>
      <div class="picker" role="radiogroup" aria-label="Color">
        <button v-for="c in COLORS" :key="c" type="button" class="picker__swatch" role="radio"
          :aria-checked="form.color === c" :aria-label="c" :style="{ background: c }" @click="form.color = c" />
      </div>
      <p v-if="errors.color" class="field__error">{{ errors.color }}</p>
    </div>

    <div class="row">
      <button type="button" class="btn" @click="emit('cancel')">Cancel</button>
      <span class="spacer" />
      <button type="submit" class="btn btn--primary" :disabled="busy || !form.name.trim()">
        {{ habit ? 'Save changes' : 'Create habit' }}
      </button>
    </div>
  </form>
</template>

<style scoped>
.kind { border: 0; padding: 0; margin: 0; display: grid; gap: var(--space-2); }
.kind__options { display: grid; grid-template-columns: 1fr 1fr; gap: var(--space-2); }
.kind__option {
  display: grid; gap: 2px; padding: var(--space-3); cursor: pointer;
  border: 2px solid var(--border); border-radius: var(--radius-md);
}
.kind__option.is-on { border-color: var(--build); background: var(--build-soft); }
.kind__option--break.is-on { border-color: var(--break); background: var(--break-soft); }
.picker { display: flex; flex-wrap: wrap; gap: var(--space-2); }
.picker__item {
  width: 44px; height: 44px; font-size: 22px; cursor: pointer;
  border: 2px solid var(--border); border-radius: 12px; background: var(--surface);
}
.picker__item[aria-checked="true"] { border-color: var(--brand); background: var(--build-soft); }
.picker__swatch {
  width: 36px; height: 36px; border-radius: 50%; cursor: pointer;
  border: 3px solid var(--surface); box-shadow: 0 0 0 1px var(--border);
}
.picker__swatch[aria-checked="true"] { box-shadow: 0 0 0 2px var(--text); }
</style>
