<script setup lang="ts">
import { computed } from 'vue';
import type { Habit } from '@/api/types';
import { useFormat } from '@/i18n/useFormat';
import { isDone } from '@/lib/habit';
import AppIcon from './AppIcon.vue';

const props = defineProps<{ habit: Habit; today: string; busy: boolean; disabled?: boolean; unsynced?: boolean }>();
const emit = defineEmits<{ toggle: [habit: Habit]; amount: [habit: Habit] }>();

const isBuild = computed(() => props.habit.type === 'build');
// For a build habit, "marked" means done: a measurable habit's partial day is not.
const marked = computed(() => (isBuild.value ? isDone(props.habit.todayLog) : props.habit.todayLog !== null));
const target = computed(() => props.habit.target);
const todayAmount = computed(() => props.habit.todayLog?.amount ?? 0);
const stats = computed(() => props.habit.stats);
const accent = computed(() => props.habit.color ?? (isBuild.value ? 'var(--build)' : 'var(--break)'));

const { t, days, relative } = useFormat();
const weeklyHabit = computed(() => props.habit.stats.streakUnit === 'weeks');
/** Not part of today's plan: a day off, or a weekly target already met. */
const offToday = computed(() => isBuild.value && !stats.value.scheduledToday && !marked.value);

const headline = computed(() => {
  const n = stats.value.currentStreak;
  if (!isBuild.value) return { value: n, label: t('habit.daysClean', n) };
  return { value: n, label: weeklyHabit.value ? t('habit.weekStreak', n) : t('habit.dayStreak') };
});

/**
 * "Safe until midnight": a build streak alive from yesterday has not broken
 * just because today is still unchecked. Saying so stops the number reading
 * as a threat every morning.
 */
const status = computed(() => {
  if (isBuild.value) {
    if (target.value && todayAmount.value > 0) {
      return t('habit.amountToday', { done: todayAmount.value, target: target.value.amount, unit: target.value.unit });
    }
    if (marked.value) return t('habit.doneToday');
    if (offToday.value) return weeklyHabit.value ? t('habit.weekMet') : t('habit.dayOff');
    return stats.value.currentStreak > 0 ? t('habit.keepAlive') : t('habit.notDone');
  }
  if (marked.value) return t('habit.slippedToday');
  return stats.value.lastRelapseDate
    ? t('habit.lastSlip', { when: relative(stats.value.lastRelapseDate, props.today) })
    : t('habit.noSlips');
});

const weekly = computed(() => {
  const s = stats.value;
  if (weeklyHabit.value) return t('habit.thisWeek', { done: s.weeklyCompletedDays, target: s.weeklyWindowDays });
  const values = { done: s.weeklyCompletedDays, window: days(s.weeklyWindowDays) };
  return isBuild.value ? t('habit.weeklyDone', values) : t('habit.weeklyClean', values);
});

const actionLabel = computed(() => {
  const name = props.habit.name;
  if (target.value) return t('habit.logAmount', { name });
  if (isBuild.value) return marked.value ? t('habit.undoDone', { name }) : t('habit.markDone', { name });
  return marked.value ? t('habit.removeSlip', { name }) : t('habit.logSlip', { name });
});
</script>

<template>
  <article class="habit" :class="[`habit--${habit.type}`, { 'is-marked': marked, 'is-off': offToday }]" :style="{ '--accent': accent }">
    <RouterLink :to="{ name: 'habit', params: { id: habit.id } }" class="habit__body">
      <span class="habit__icon" aria-hidden="true">{{ habit.icon || (isBuild ? '🌱' : '✋') }}</span>
      <span class="habit__text">
        <span class="habit__name">{{ habit.name }}</span>
        <span class="habit__status">
          {{ status }}
          <span v-if="unsynced" class="habit__unsynced" :title="t('habit.unsyncedHint')">
            · <AppIcon name="cloud" :size="11" /> {{ t('habit.unsynced') }}
          </span>
          <span v-if="habit.reminderTime" class="habit__reminder" :title="t('habit.reminderAt', { time: habit.reminderTime })">
            · <AppIcon name="bell" :size="11" /> {{ habit.reminderTime }}
          </span>
        </span>
        <span class="habit__weekly">
          <span class="meter" role="img" :aria-label="weekly">
            <span class="meter__fill" :style="{ width: `${stats.weeklyCompletionRate * 100}%` }" />
          </span>
          <span class="small muted">{{ weekly }}</span>
        </span>
      </span>
      <span class="habit__streak">
        <AppIcon :name="isBuild ? 'flame' : 'shield'" :size="16" />
        <strong>{{ headline.value }}</strong>
        <span class="sr-only">{{ headline.label }}</span>
      </span>
    </RouterLink>

    <button
      type="button"
      class="habit__toggle"
      :aria-pressed="marked"
      :aria-label="actionLabel"
      :disabled="busy || disabled"
      :class="{ 'is-partial': target && todayAmount > 0 && !marked }"
      :style="target ? { '--fill': Math.min(1, todayAmount / target.amount) } : undefined"
      @click="target ? emit('amount', habit) : emit('toggle', habit)"
    >
      <AppIcon v-if="isBuild && target && !marked" name="plus" :size="26" />
      <AppIcon v-else-if="isBuild" name="check" :size="26" />
      <span v-else class="habit__slip">{{ marked ? t('habit.slipped') : t('habit.slip') }}</span>
    </button>
  </article>
</template>

<style scoped>
.habit {
  display: flex; align-items: center; gap: var(--space-3);
  padding: var(--space-3); padding-left: var(--space-4);
  background: var(--surface); border: 1px solid var(--border);
  border-radius: var(--radius-lg); box-shadow: var(--shadow-card);
  transition: border-color 0.2s ease;
}
.habit--build.is-marked { border-color: color-mix(in srgb, var(--accent) 45%, transparent); }
.habit--break.is-marked { border-color: color-mix(in srgb, var(--break) 45%, transparent); }
/* A day off is calm, not a warning: the card recedes but stays tappable. */
.habit.is-off { opacity: 0.6; box-shadow: none; }

.habit__body { flex: 1; min-width: 0; display: flex; align-items: center; gap: var(--space-3); color: inherit; text-decoration: none; }
.habit__icon {
  flex: none; display: grid; place-items: center; width: 44px; height: 44px;
  border-radius: 14px; font-size: 22px;
  background: color-mix(in srgb, var(--accent) 16%, transparent);
}
.habit__text { flex: 1; min-width: 0; display: grid; gap: 2px; }
.habit__name { font-weight: 700; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.habit__status { font-size: var(--text-xs); color: var(--text-muted); }
.habit__reminder { white-space: nowrap; }
.habit__unsynced { white-space: nowrap; color: var(--gold); font-weight: 600; }
.habit__reminder svg { vertical-align: -1px; }
.habit__weekly { display: grid; grid-template-columns: minmax(48px, 90px) auto; align-items: center; gap: var(--space-2); margin-top: 2px; }
.habit__weekly .meter { height: 6px; }
.habit__weekly .meter__fill { background: var(--accent); }
.habit--break .habit__weekly .meter__fill { background: var(--build); }

.habit__streak {
  flex: none; display: flex; align-items: center; gap: 3px;
  color: var(--accent); font-size: var(--text-lg);
}
.habit--break .habit__streak { color: var(--build); }

.habit__toggle {
  flex: none; display: grid; place-items: center; width: 56px; height: 56px;
  border-radius: 50%; border: 2px solid var(--border); background: var(--surface-muted);
  color: var(--text-muted); cursor: pointer; transition: all 0.15s ease;
}
.habit__toggle:active:not(:disabled) { transform: scale(0.92); }
.habit__toggle:disabled { opacity: 0.5; cursor: not-allowed; }
.habit--build .habit__toggle[aria-pressed="true"] { background: var(--accent); border-color: var(--accent); color: #fff; }
.habit--break .habit__toggle[aria-pressed="true"] { background: var(--break); border-color: var(--break); color: #fff; }
.habit__slip { font-size: var(--text-xs); font-weight: 700; }
/* Partial progress fills the button's ring, so "how far today" reads at a glance. */
.habit__toggle.is-partial {
  border-color: transparent;
  background:
    linear-gradient(var(--surface-muted), var(--surface-muted)) padding-box,
    conic-gradient(var(--accent) calc(var(--fill) * 360deg), var(--border) 0) border-box;
  border-width: 3px; color: var(--accent);
}
</style>
