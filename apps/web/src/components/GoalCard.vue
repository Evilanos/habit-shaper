<script setup lang="ts">
import { computed } from 'vue';
import type { Goal } from '@/api/types';
import { useFormat } from '@/i18n/useFormat';
import { daysBetween } from '@/lib/dates';
import AppIcon from './AppIcon.vue';

const props = defineProps<{ goal: Goal; today: string; disabled: boolean }>();
const emit = defineEmits<{ edit: [goal: Goal]; abandon: [goal: Goal]; reopen: [goal: Goal]; remove: [goal: Goal] }>();
const { t, days, units, date } = useFormat();
const unit = computed(() => props.goal.streakUnit);

const percent = computed(() => Math.round((props.goal.progressRate ?? 0) * 100));
const remaining = computed(() =>
  props.goal.targetDays === null ? null : Math.max(0, props.goal.targetDays - props.goal.progressDays),
);
const deadline = computed(() => {
  const d = props.goal.targetDate;
  if (!d) return null;
  const left = daysBetween(props.today, d);
  if (left < 0) return { text: t('goals.deadlinePassed', { date: date(d, props.today) }), late: true };
  if (left === 0) return { text: t('goals.dueToday'), late: false };
  return { text: t('goals.deadlineLeft', { days: days(left), date: date(d, props.today) }), late: false };
});
</script>

<template>
  <article class="goal card" :class="'goal--' + goal.status">
    <div class="row">
      <span class="chip" :class="goal.habitType === 'build' ? 'chip--build' : 'chip--break'">{{ goal.habitName }}</span>
      <span v-if="goal.status === 'achieved'" class="chip chip--gold"><AppIcon name="trophy" :size="12" /> {{ t('goals.achieved') }}</span>
      <span v-if="goal.status === 'abandoned'" class="chip">{{ t('goals.abandoned') }}</span>
    </div>
    <h3>{{ goal.title }}</h3>
    <p v-if="goal.description" class="small muted">{{ goal.description }}</p>

    <template v-if="goal.targetDays !== null">
      <div class="meter" role="progressbar" :aria-valuenow="percent" aria-valuemin="0" aria-valuemax="100"
        :aria-label="t('goals.progressLabel', { title: goal.title })">
        <span class="meter__fill" :style="{ width: percent + '%' }" />
      </div>
      <p v-if="goal.achievedOn" class="small">
        <AppIcon name="trophy" :size="14" /> {{ t('goals.reachedOn', { date: date(goal.achievedOn, today) }) }}
        <span class="muted"> · {{ t('goals.currentStreakShort', { days: units(goal.progressDays, unit) }) }}</span>
      </p>
      <p v-else class="small">
        {{ goal.progressDays }} / {{ units(goal.targetDays, unit) }}
        <span v-if="goal.status === 'active' && remaining" class="muted"> · {{ t('goals.toGo', { days: units(remaining, unit) }) }}</span>
      </p>
    </template>
    <p v-else class="small">{{ t('goals.currentStreak', { days: units(goal.progressDays, unit) }) }}</p>

    <p v-if="deadline && goal.status === 'active'" class="small" :class="deadline.late ? 'late' : 'muted'">
      <AppIcon name="calendar" :size="14" /> {{ deadline.text }}
    </p>

    <div class="goal__actions">
      <button type="button" class="btn btn--ghost" :disabled="disabled" @click="emit('edit', goal)">{{ t('common.edit') }}</button>
      <button v-if="goal.status === 'active'" type="button" class="btn btn--ghost" :disabled="disabled" @click="emit('abandon', goal)">{{ t('goals.setAside') }}</button>
      <button v-if="goal.status === 'abandoned'" type="button" class="btn btn--ghost" :disabled="disabled" @click="emit('reopen', goal)">{{ t('goals.reopen') }}</button>
      <button type="button" class="btn btn--ghost danger" :disabled="disabled" @click="emit('remove', goal)">{{ t('common.delete') }}</button>
    </div>
  </article>
</template>

<style scoped>
.goal { display: grid; gap: var(--space-2); }
.goal--achieved { border-color: color-mix(in srgb, var(--gold) 40%, transparent); }
.goal--achieved .meter__fill { background: var(--gold); }
.goal--abandoned { opacity: 0.75; }
.goal__actions { display: flex; gap: var(--space-1); margin: 0 calc(var(--space-3) * -1) calc(var(--space-2) * -1); }
.goal__actions .btn { min-height: 36px; padding: 0 var(--space-3); }
.late { color: var(--danger); }
.danger { color: var(--danger); }
</style>
