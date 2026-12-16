<script setup lang="ts">
import { computed, reactive } from 'vue';
import type { Goal, GoalInput, Habit } from '@/api/types';
import { useI18n } from 'vue-i18n';
import FormField from './FormField.vue';

const props = defineProps<{ goal?: Goal; habits: Habit[]; busy: boolean; errors: Record<string, string> }>();
const emit = defineEmits<{ submit: [input: GoalInput]; cancel: [] }>();
const { t } = useI18n();

/** Targets are counted in the habit's streak unit: weeks for a weekly habit. */
const unit = computed(() =>
  props.goal?.streakUnit ?? props.habits.find((h) => h.id === Number(form.habitId))?.stats.streakUnit ?? 'days',
);
const presets = computed(() => (unit.value === 'weeks' ? [2, 4, 8, 12] : PRESETS));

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
    <FormField v-if="!goal" id="goal-habit" :label="t('goalForm.habit')" :error="errors.habitId"
      :hint="t('goalForm.habitHint')" v-slot="{ describedby, invalid }">
      <select id="goal-habit" v-model="form.habitId" class="select" :aria-invalid="invalid" :aria-describedby="describedby">
        <option v-for="h in habits" :key="h.id" :value="h.id">
          {{ h.icon ? `${h.icon} ` : '' }}{{ h.name }} ({{ h.type === 'build' ? t('common.build') : t('common.break') }})
        </option>
      </select>
    </FormField>

    <FormField id="goal-title" :label="t('goalForm.goal')" :error="errors.title" v-slot="{ describedby, invalid }">
      <input id="goal-title" v-model="form.title" class="input" maxlength="160" :placeholder="t('goalForm.goalPlaceholder')"
        :aria-invalid="invalid" :aria-describedby="describedby" />
    </FormField>

    <FormField id="goal-days" :label="unit === 'weeks' ? t('goalForm.targetWeeks') : t('goalForm.target')" :error="errors.targetDays" v-slot="{ describedby, invalid }">
      <input id="goal-days" v-model="form.targetDays" class="input" type="number" inputmode="numeric" min="1" max="3650"
        :aria-invalid="invalid" :aria-describedby="describedby" />
    </FormField>
    <div class="presets" role="group" :aria-label="t('goalForm.presets')">
      <button v-for="p in presets" :key="p" type="button" class="chip" @click="form.targetDays = String(p)">{{ t(unit === 'weeks' ? 'common.weeks' : 'common.days', { n: p }, p) }}</button>
    </div>

    <FormField id="goal-date" :label="t('goalForm.deadline')" :error="errors.targetDate" v-slot="{ describedby, invalid }">
      <input id="goal-date" v-model="form.targetDate" class="input" type="date" :aria-invalid="invalid" :aria-describedby="describedby" />
    </FormField>

    <FormField id="goal-desc" :label="t('goalForm.notes')" :error="errors.description" v-slot="{ describedby, invalid }">
      <textarea id="goal-desc" v-model="form.description" class="textarea" maxlength="500" :aria-invalid="invalid" :aria-describedby="describedby" />
    </FormField>

    <div class="row">
      <button type="button" class="btn" @click="emit('cancel')">{{ t('common.cancel') }}</button>
      <span class="spacer" />
      <button type="submit" class="btn btn--primary" :disabled="busy || !form.title.trim() || (!goal && !form.habitId)">
        {{ goal ? t('goalForm.save') : t('goalForm.add') }}
      </button>
    </div>
  </form>
</template>

<style scoped>
.presets { display: flex; flex-wrap: wrap; gap: var(--space-2); margin-top: calc(var(--space-2) * -1); }
.presets .chip { border: 0; cursor: pointer; padding: 6px var(--space-3); }
</style>
