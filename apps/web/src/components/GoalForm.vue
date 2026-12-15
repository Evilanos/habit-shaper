<script setup lang="ts">
import { reactive } from 'vue';
import type { Goal, GoalInput, Habit } from '@/api/types';
import FormField from './FormField.vue';

const props = defineProps<{ goal?: Goal; habits: Habit[]; busy: boolean; errors: Record<string, string> }>();
const emit = defineEmits<{ submit: [input: GoalInput]; cancel: [] }>();

const form = reactive({
  habitId: props.goal?.habitId ?? props.habits[0]?.id ?? 0,
  title: props.goal?.title ?? '',
  description: props.goal?.description ?? '',
  targetDays: props.goal?.targetDays?.toString() ?? '30',
  targetDate: props.goal?.targetDate ?? '',
});

const PRESETS = [7, 21, 30, 66, 100];

function onSubmit() {
  const days = Number.parseInt(form.targetDays, 10);
  emit('submit', {
    habitId: Number(form.habitId),
    title: form.title.trim(),
    description: form.description.trim() || null,
    targetDays: Number.isFinite(days) ? days : null,
    targetDate: form.targetDate || null,
  });
}
</script>

<template>
  <form class="stack" novalidate @submit.prevent="onSubmit">
    <FormField v-if="!goal" id="goal-habit" label="Habit" :error="errors.habitId"
      hint="A goal measures this habit's live streak." v-slot="{ describedby, invalid }">
      <select id="goal-habit" v-model="form.habitId" class="select" :aria-invalid="invalid" :aria-describedby="describedby">
        <option v-for="h in habits" :key="h.id" :value="h.id">
          {{ h.icon ? `${h.icon} ` : '' }}{{ h.name }} ({{ h.type === 'build' ? 'build' : 'break' }})
        </option>
      </select>
    </FormField>

    <FormField id="goal-title" label="Goal" :error="errors.title" v-slot="{ describedby, invalid }">
      <input id="goal-title" v-model="form.title" class="input" maxlength="160" placeholder="e.g. Meditate 30 days straight"
        :aria-invalid="invalid" :aria-describedby="describedby" />
    </FormField>

    <FormField id="goal-days" label="Streak target (days)" :error="errors.targetDays" v-slot="{ describedby, invalid }">
      <input id="goal-days" v-model="form.targetDays" class="input" type="number" inputmode="numeric" min="1" max="3650"
        :aria-invalid="invalid" :aria-describedby="describedby" />
    </FormField>
    <div class="presets" role="group" aria-label="Common targets">
      <button v-for="p in PRESETS" :key="p" type="button" class="chip" @click="form.targetDays = String(p)">{{ p }} days</button>
    </div>

    <FormField id="goal-date" label="Deadline (optional)" :error="errors.targetDate" v-slot="{ describedby, invalid }">
      <input id="goal-date" v-model="form.targetDate" class="input" type="date" :aria-invalid="invalid" :aria-describedby="describedby" />
    </FormField>

    <FormField id="goal-desc" label="Notes (optional)" :error="errors.description" v-slot="{ describedby, invalid }">
      <textarea id="goal-desc" v-model="form.description" class="textarea" maxlength="500" :aria-invalid="invalid" :aria-describedby="describedby" />
    </FormField>

    <div class="row">
      <button type="button" class="btn" @click="emit('cancel')">Cancel</button>
      <span class="spacer" />
      <button type="submit" class="btn btn--primary" :disabled="busy || !form.title.trim() || (!goal && !form.habitId)">
        {{ goal ? 'Save goal' : 'Add goal' }}
      </button>
    </div>
  </form>
</template>

<style scoped>
.presets { display: flex; flex-wrap: wrap; gap: var(--space-2); margin-top: calc(var(--space-2) * -1); }
.presets .chip { border: 0; cursor: pointer; padding: 6px var(--space-3); }
</style>
