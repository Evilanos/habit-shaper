<script setup lang="ts">
import { computed, reactive } from 'vue';
import type { Habit, HabitInput, HabitType, Schedule, ScheduleKind } from '@/api/types';
import { useI18n } from 'vue-i18n';
import FormField from './FormField.vue';

const props = defineProps<{
  habit?: Habit;
  busy: boolean;
  errors: Record<string, string>;
}>();
const emit = defineEmits<{ submit: [input: HabitInput]; cancel: [] }>();
const { t } = useI18n();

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
  reminderTime: props.habit?.reminderTime ?? '',
  scheduleKind: (props.habit?.schedule.kind ?? 'daily') as ScheduleKind,
  // Sensible starting points when switching kind: Mon–Fri, and 3 a week.
  days: props.habit?.schedule.kind === 'weekdays' ? [...props.habit.schedule.days] : [0, 1, 2, 3, 4],
  perWeek: props.habit?.schedule.perWeek ?? 3,
  measured: props.habit?.target != null,
  targetAmount: props.habit?.target?.amount ?? 20,
  targetUnit: props.habit?.target?.unit ?? '',
});

const weekdayNames = computed(() => t('habitForm.weekdayNames').split(','));

function toggleDay(d: number) {
  form.days = form.days.includes(d) ? form.days.filter((x) => x !== d) : [...form.days, d].sort();
}

/** Break habits are always daily: "stop smoking 3 times a week" is not a thing. */
function schedule(): Schedule {
  if (form.type === 'break' || form.scheduleKind === 'daily') return { kind: 'daily', days: [], perWeek: null };
  if (form.scheduleKind === 'weekly') return { kind: 'weekly', days: [], perWeek: form.perWeek };
  return { kind: 'weekdays', days: form.days, perWeek: null };
}

function onSubmit() {
  emit('submit', {
    name: form.name.trim(),
    type: form.type,
    description: form.description.trim() || null,
    color: form.color,
    icon: form.icon || null,
    reminderTime: form.reminderTime || null,
    schedule: schedule(),
    target: form.type === 'build' && form.measured
      ? { amount: Math.round(Number(form.targetAmount)), unit: form.targetUnit.trim() }
      : null,
  });
}
</script>

<template>
  <form class="stack" novalidate @submit.prevent="onSubmit">
    <fieldset v-if="!habit" class="kind">
      <legend class="field__label">{{ t('habitForm.kindLegend') }}</legend>
      <div class="kind__options">
        <label class="kind__option" :class="{ 'is-on': form.type === 'build' }">
          <input v-model="form.type" type="radio" value="build" class="sr-only" />
          <strong>{{ t('common.build') }}</strong><span class="small muted">{{ t('habitForm.buildHint') }}</span>
        </label>
        <label class="kind__option kind__option--break" :class="{ 'is-on': form.type === 'break' }">
          <input v-model="form.type" type="radio" value="break" class="sr-only" />
          <strong>{{ t('common.break') }}</strong><span class="small muted">{{ t('habitForm.breakHint') }}</span>
        </label>
      </div>
      <p class="field__hint">{{ t('habitForm.kindLocked') }}</p>
    </fieldset>

    <FormField id="habit-name" :label="t('habitForm.name')" :error="errors.name" v-slot="{ describedby, invalid }">
      <input id="habit-name" v-model="form.name" class="input" maxlength="120" required
        :placeholder="form.type === 'build' ? t('habitForm.namePlaceholderBuild') : t('habitForm.namePlaceholderBreak')"
        :aria-invalid="invalid" :aria-describedby="describedby" />
    </FormField>

    <FormField id="habit-desc" :label="t('habitForm.why')" :error="errors.description" v-slot="{ describedby, invalid }">
      <textarea id="habit-desc" v-model="form.description" class="textarea" maxlength="500"
        :aria-invalid="invalid" :aria-describedby="describedby" />
    </FormField>

    <div class="field">
      <span class="field__label">{{ t('habitForm.icon') }}</span>
      <div class="picker" role="radiogroup" :aria-label="t('habitForm.icon')">
        <button v-for="i in ICONS[form.type]" :key="i" type="button" class="picker__item" role="radio"
          :aria-checked="form.icon === i" @click="form.icon = form.icon === i ? '' : i">{{ i }}</button>
      </div>
    </div>

    <div class="field">
      <span class="field__label">{{ t('habitForm.color') }}</span>
      <div class="picker" role="radiogroup" :aria-label="t('habitForm.color')">
        <button v-for="c in COLORS" :key="c" type="button" class="picker__swatch" role="radio"
          :aria-checked="form.color === c" :aria-label="c" :style="{ background: c }" @click="form.color = c" />
      </div>
      <p v-if="errors.color" class="field__error">{{ errors.color }}</p>
    </div>

    <fieldset v-if="form.type === 'build'" class="schedule">
      <legend class="field__label">{{ t('habitForm.schedule') }}</legend>
      <div class="segmented" role="group" :aria-label="t('habitForm.schedule')">
        <button v-for="k in (['daily', 'weekdays', 'weekly'] as const)" :key="k" type="button"
          :aria-pressed="form.scheduleKind === k" @click="form.scheduleKind = k">{{ t('habitForm.kind_' + k) }}</button>
      </div>
      <div v-if="form.scheduleKind === 'weekdays'" class="days" role="group" :aria-label="t('habitForm.whichDays')">
        <button v-for="(name, d) in weekdayNames" :key="d" type="button" class="days__day"
          :aria-pressed="form.days.includes(d)" @click="toggleDay(d)">{{ name }}</button>
      </div>
      <div v-if="form.scheduleKind === 'weekly'" class="row">
        <button type="button" class="btn btn--icon" :aria-label="t('habitForm.fewer')" :disabled="form.perWeek <= 1" @click="form.perWeek--">−</button>
        <strong class="per-week">{{ t('habitForm.perWeek', { n: form.perWeek }) }}</strong>
        <button type="button" class="btn btn--icon" :aria-label="t('habitForm.more')" :disabled="form.perWeek >= 6" @click="form.perWeek++">+</button>
      </div>
      <p class="field__hint">{{ t('habitForm.scheduleHint_' + form.scheduleKind) }}</p>
      <p v-if="errors.schedule" class="field__error">{{ errors.schedule }}</p>
    </fieldset>

    <fieldset v-if="form.type === 'build'" class="schedule">
      <label class="row measure">
        <input v-model="form.measured" type="checkbox" />
        <span><strong>{{ t('habitForm.measure') }}</strong><br /><span class="small muted">{{ t('habitForm.measureHint') }}</span></span>
      </label>
      <div v-if="form.measured" class="target">
        <FormField id="target-amount" :label="t('habitForm.targetAmount')">
          <input id="target-amount" v-model.number="form.targetAmount" class="input" type="number" inputmode="numeric" min="1" max="100000" step="1" />
        </FormField>
        <FormField id="target-unit" :label="t('habitForm.targetUnit')">
          <input id="target-unit" v-model="form.targetUnit" class="input" maxlength="16" :placeholder="t('habitForm.targetUnitPlaceholder')" />
        </FormField>
      </div>
      <p v-if="errors.target" class="field__error">{{ errors.target }}</p>
    </fieldset>

    <FormField id="habit-reminder" :label="t('habitForm.reminder')" :hint="t('habitForm.reminderHint')"
      :error="errors.reminderTime" v-slot="{ describedby, invalid }">
      <input id="habit-reminder" v-model="form.reminderTime" class="input" type="time" step="60"
        :aria-invalid="invalid" :aria-describedby="describedby" />
    </FormField>

    <div class="row">
      <button type="button" class="btn" @click="emit('cancel')">{{ t('common.cancel') }}</button>
      <span class="spacer" />
      <button type="submit" class="btn btn--primary" :disabled="busy || !form.name.trim()">
        {{ habit ? t('habitForm.save') : t('habitForm.create') }}
      </button>
    </div>
  </form>
</template>

<style scoped>
.kind, .schedule { border: 0; padding: 0; margin: 0; display: grid; gap: var(--space-2); }
.days { display: grid; grid-template-columns: repeat(7, 1fr); gap: var(--space-1); }
.days__day {
  min-height: 40px; border: 2px solid var(--border); border-radius: var(--radius-sm);
  background: var(--surface); color: var(--text-muted); font: inherit; font-size: var(--text-xs); font-weight: 700; cursor: pointer;
}
.days__day[aria-pressed="true"] { border-color: var(--build); background: var(--build-soft); color: var(--build); }
.per-week { flex: 1; text-align: center; }
.measure { align-items: flex-start; cursor: pointer; }
.measure input { width: 20px; height: 20px; margin-top: 2px; accent-color: var(--build); }
.target { display: grid; grid-template-columns: 1fr 1fr; gap: var(--space-2); }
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
