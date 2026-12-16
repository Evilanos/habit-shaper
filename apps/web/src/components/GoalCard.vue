<script setup lang="ts">
import { computed } from 'vue';
import type { Goal } from '@/api/types';
import { daysBetween, pluralDays, shortDate } from '@/lib/dates';
import AppIcon from './AppIcon.vue';

const props = defineProps<{ goal: Goal; today: string; disabled: boolean }>();
const emit = defineEmits<{ edit: [goal: Goal]; abandon: [goal: Goal]; reopen: [goal: Goal]; remove: [goal: Goal] }>();

const percent = computed(() => Math.round((props.goal.progressRate ?? 0) * 100));
const remaining = computed(() =>
  props.goal.targetDays === null ? null : Math.max(0, props.goal.targetDays - props.goal.progressDays),
);
const deadline = computed(() => {
  const d = props.goal.targetDate;
  if (!d) return null;
  const left = daysBetween(props.today, d);
  if (left < 0) return { text: `Deadline passed ${shortDate(d, props.today)}`, late: true };
  if (left === 0) return { text: 'Due today', late: false };
  return { text: `${pluralDays(left)} left · ${shortDate(d, props.today)}`, late: false };
});
</script>

<template>
  <article class="goal card" :class="`goal--${goal.status}`">
    <div class="row">
      <span class="chip" :class="goal.habitType === 'build' ? 'chip--build' : 'chip--break'">{{ goal.habitName }}</span>
      <span v-if="goal.status === 'achieved'" class="chip chip--gold"><AppIcon name="trophy" :size="12" /> Achieved</span>
      <span v-if="goal.status === 'abandoned'" class="chip">Set aside</span>
    </div>
    <h3>{{ goal.title }}</h3>
    <p v-if="goal.description" class="small muted">{{ goal.description }}</p>

    <template v-if="goal.targetDays !== null">
      <div class="meter" role="progressbar" :aria-valuenow="percent" aria-valuemin="0" aria-valuemax="100" :aria-label="`${goal.title} progress`">
        <span class="meter__fill" :style="{ width: `${percent}%` }" />
      </div>
      <p v-if="goal.achievedOn" class="small">
        <AppIcon name="trophy" :size="14" /> Reached on <strong>{{ shortDate(goal.achievedOn, today) }}</strong>
        <span class="muted"> · current streak {{ pluralDays(goal.progressDays) }}</span>
      </p>
      <p v-else class="small">
        <strong>{{ goal.progressDays }}</strong> / {{ goal.targetDays }} days
        <span v-if="goal.status === 'active' && remaining" class="muted"> · {{ pluralDays(remaining) }} to go</span>
      </p>
    </template>
    <p v-else class="small">Current streak: <strong>{{ pluralDays(goal.progressDays) }}</strong></p>

    <p v-if="deadline && goal.status === 'active'" class="small" :class="deadline.late ? 'late' : 'muted'">
      <AppIcon name="calendar" :size="14" /> {{ deadline.text }}
    </p>

    <div class="goal__actions">
      <button type="button" class="btn btn--ghost" :disabled="disabled" @click="emit('edit', goal)">Edit</button>
      <button v-if="goal.status === 'active'" type="button" class="btn btn--ghost" :disabled="disabled" @click="emit('abandon', goal)">Set aside</button>
      <button v-if="goal.status === 'abandoned'" type="button" class="btn btn--ghost" :disabled="disabled" @click="emit('reopen', goal)">Reopen</button>
      <button type="button" class="btn btn--ghost danger" :disabled="disabled" @click="emit('remove', goal)">Delete</button>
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
