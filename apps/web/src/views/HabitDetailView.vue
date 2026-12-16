<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { useRouter } from 'vue-router';
import { messageOf } from '@/api/client';
import { habitsApi } from '@/api/endpoints';
import type { Habit, HabitInput, HabitLog } from '@/api/types';
import AppIcon from '@/components/AppIcon.vue';
import BottomSheet from '@/components/BottomSheet.vue';
import HabitForm from '@/components/HabitForm.vue';
import { useForm } from '@/composables/useForm';
import { useOnline } from '@/composables/useOnline';
import { useToast } from '@/composables/useToast';
import { useToday } from '@/composables/useToday';
import { useFormat } from '@/i18n/useFormat';
import { shiftDays } from '@/lib/dates';
import { buildWeeks, isEditable, type DayCell } from '@/lib/weeks';
import type { DayOp } from '@/offline/outbox';
import { useHabitsStore } from '@/stores/habits';

const props = defineProps<{ id: number }>();
const WEEKS = 12;

const router = useRouter();
const store = useHabitsStore();
const today = useToday();
const online = useOnline();
const toast = useToast();
const form = useForm();
const { t, days, date, weekday, relative, percent } = useFormat();

const habit = ref<Habit | null>(null);
const logs = ref<HabitLog[]>([]);
const loading = ref(true);
const error = ref<string | null>(null);
const busyDay = ref<string | null>(null);
const editing = ref(false);
const confirmingDelete = ref(false);

async function load() {
  loading.value = true;
  error.value = null;
  try {
    const from = shiftDays(today.value, -7 * WEEKS);
    const [h, l] = await Promise.all([habitsApi.get(props.id, today.value), habitsApi.logs(props.id, from, today.value)]);
    habit.value = h;
    logs.value = l;
  } catch (e) {
    error.value = messageOf(e);
  } finally {
    loading.value = false;
  }
}
watch([() => props.id, today], load, { immediate: true });

const isBuild = computed(() => habit.value?.type === 'build');
const weeklyHabit = computed(() => habit.value?.stats.streakUnit === 'weeks');
const weeks = computed(() =>
  habit.value ? buildWeeks({ today: today.value, createdOn: habit.value.createdOn, logs: logs.value, weeks: WEEKS, schedule: habit.value.schedule }) : [],
);
const slips = computed(() => [...logs.value].filter((l) => l.status === 'relapsed').reverse().slice(0, 8));

function cellLabel(cell: DayCell): string {
  const what = isBuild.value
    ? t(cell.marked ? 'detail.done' : 'detail.notDone')
    : t(cell.marked ? 'detail.slippedCell' : 'detail.clean');
  const state = cell.isFuture || cell.isBeforeStart ? t('detail.notTracked') : what;
  return `${weekday(cell.date)} ${date(cell.date, today.value)}: ${state}`;
}

/** Back-filling a forgotten day is the most common correction, so any past cell is one tap. */
async function toggleDay(cell: DayCell) {
  const h = habit.value;
  if (!h || !isEditable(cell, today.value) || busyDay.value || h.archivedAt) return;
  busyDay.value = cell.date;
  try {
    // A past day of a measurable habit is corrected to "reached the target";
    // finer amounts are logged from the Today screen.
    const op: DayOp = cell.marked
      ? { kind: 'unmark' }
      : { kind: 'mark', amount: h.target ? h.target.amount : undefined };
    // Same path as the Today screen, so a correction made offline is queued too.
    const result = await store.logDay(h, cell.date, op);
    logs.value = [...logs.value.filter((l) => l.date !== cell.date), ...(result.log ? [result.log] : [])];
    if (result.stats) h.stats = result.stats;
    if (cell.isToday) h.todayLog = result.log;
    if (result.queued) toast.show(t('today.savedOffline'), 'info');
  } catch (e) {
    toast.show(messageOf(e), 'error');
  } finally {
    busyDay.value = null;
  }
}

async function save(input: HabitInput) {
  const updated = await form.submit(() =>
    store.update(props.id, {
      name: input.name, description: input.description, color: input.color, icon: input.icon,
      reminderTime: input.reminderTime, schedule: input.schedule, target: input.target,
    }),
  );
  if (updated) {
    habit.value = updated;
    editing.value = false;
    toast.show(t('detail.saved'), 'success');
  }
}

async function setArchived(archived: boolean) {
  try {
    habit.value = await store.update(props.id, { archived });
    toast.show(archived ? t('detail.archivedToast') : t('detail.restoredToast'), 'success');
  } catch (e) {
    toast.show(messageOf(e), 'error');
  }
}

async function remove() {
  try {
    await store.remove(props.id);
    toast.show(t('detail.deleted'));
    await router.replace({ name: 'today' });
  } catch (e) {
    toast.show(messageOf(e), 'error');
  }
}
</script>

<template>
  <section class="detail">
    <header class="detail__top">
      <RouterLink :to="{ name: 'today' }" class="btn btn--ghost btn--icon" :aria-label="t('detail.backToToday')">
        <AppIcon name="back" />
      </RouterLink>
      <span class="spacer" />
      <template v-if="habit">
        <button type="button" class="btn btn--ghost btn--icon" :aria-label="t('detail.editHabit')" :disabled="!online" @click="editing = true">
          <AppIcon name="edit" />
        </button>
      </template>
    </header>

    <p v-if="error" class="alert" role="alert">{{ error }}</p>
    <div v-else-if="loading && !habit" class="skeleton" />

    <template v-else-if="habit">
      <div class="detail__head" :style="{ '--accent': habit.color ?? 'var(--brand)' }">
        <span class="detail__icon" aria-hidden="true">{{ habit.icon || (isBuild ? '🌱' : '✋') }}</span>
        <div>
          <span class="chip" :class="isBuild ? 'chip--build' : 'chip--break'">{{ isBuild ? t('common.building') : t('common.breaking') }}</span>
          <span v-if="habit.archivedAt" class="chip">{{ t('common.archived') }}</span>
          <h1>{{ habit.name }}</h1>
          <p v-if="habit.description" class="muted">{{ habit.description }}</p>
        </div>
      </div>

      <div class="tiles">
        <div class="tile card">
          <span class="tile__value">{{ habit.stats.currentStreak }}</span>
          <span class="tile__label">{{ !isBuild ? t('detail.daysClean') : weeklyHabit ? t('detail.weekStreak') : t('detail.currentStreak') }}</span>
        </div>
        <div class="tile card">
          <span class="tile__value">{{ habit.stats.longestStreak }}</span>
          <span class="tile__label">{{ weeklyHabit ? t('detail.bestWeeks') : t('detail.bestRun') }}</span>
        </div>
        <div class="tile card">
          <span class="tile__value">{{ percent(habit.stats.weeklyCompletionRate) }}</span>
          <span class="tile__label">
            <template v-if="weeklyHabit">{{ t('habit.thisWeek', { done: habit.stats.weeklyCompletedDays, target: habit.stats.weeklyWindowDays }) }}</template>
            <template v-else>{{ habit.stats.weeklyCompletedDays }}/{{ habit.stats.weeklyWindowDays }} {{ isBuild ? t('detail.done') : t('detail.clean') }}</template>
          </span>
        </div>
      </div>

      <section class="card history" aria-labelledby="history-title">
        <div class="row">
          <h2 id="history-title">{{ t('detail.lastWeeks', { n: WEEKS }) }}</h2>
          <span class="spacer" />
          <span class="small muted">{{ t('detail.tapToCorrect') }}</span>
        </div>
        <div class="grid" role="grid" :aria-label="t('detail.historyFor', { name: habit.name })">
          <div class="grid__labels" aria-hidden="true">
            <span v-for="(d, i) in t('detail.weekdaysShort').split(',')" :key="i">{{ d }}</span>
          </div>
          <div v-for="w in weeks" :key="w.start" class="grid__week" role="row">
            <button
              v-for="cell in w.days"
              :key="cell.date"
              type="button"
              role="gridcell"
              class="cell"
              :class="{
                'is-marked': cell.marked,
                'is-today': cell.isToday,
                'is-off': cell.isFuture || cell.isBeforeStart,
                'is-rest': cell.isRest && !cell.isFuture && !cell.isBeforeStart,
                'is-partial': cell.isPartial,
                'is-busy': busyDay === cell.date,
                [`cell--${habit.type}`]: true,
              }"
              :disabled="!isEditable(cell, today) || !!habit.archivedAt"
              :aria-pressed="cell.marked"
              :aria-label="cellLabel(cell)"
              :title="cell.note ?? undefined"
              @click="toggleDay(cell)"
            />
          </div>
        </div>
        <div class="legend small muted">
          <span><i class="cell cell--legend" :class="`cell--${habit.type} is-marked`" /> {{ isBuild ? t('detail.legendDone') : t('habit.slip') }}</span>
          <span><i class="cell cell--legend" :class="`cell--${habit.type}`" /> {{ isBuild ? t('detail.missed') : t('detail.legendClean') }}</span>
          <span>{{ t('detail.trackingSince', { date: date(habit.createdOn, today) }) }}</span>
        </div>
      </section>

      <section v-if="!isBuild" class="card stack" aria-labelledby="slips-title">
        <h2 id="slips-title">{{ t('detail.recentSlips') }}</h2>
        <p v-if="!slips.length" class="muted">{{ t('detail.noSlipsIn', { n: WEEKS }) }}</p>
        <ul v-else class="slips">
          <li v-for="s in slips" :key="s.id">
            <strong>{{ relative(s.date, today) }}</strong>
            <span class="muted"> — {{ s.note || t('detail.noNote') }}</span>
          </li>
        </ul>
        <p v-if="habit.stats.lastRelapseDate" class="small muted">
          {{ t('detail.sinceLast', { days: days(habit.stats.currentStreak) }) }}
        </p>
      </section>

      <section class="danger-zone">
        <button v-if="!habit.archivedAt" type="button" class="btn" :disabled="!online" @click="setArchived(true)">
          <AppIcon name="archive" :size="18" /> {{ t('detail.archive') }}
        </button>
        <button v-else type="button" class="btn" :disabled="!online" @click="setArchived(false)">
          <AppIcon name="restore" :size="18" /> {{ t('detail.restore') }}
        </button>
        <button type="button" class="btn btn--ghost danger" :disabled="!online" @click="confirmingDelete = true">
          <AppIcon name="trash" :size="18" /> {{ t('common.delete') }}
        </button>
      </section>

      <BottomSheet :open="editing" :title="t('detail.editHabit')" @close="editing = false">
        <HabitForm :habit="habit" :busy="form.busy.value" :errors="form.fieldErrors.value" @submit="save" @cancel="editing = false" />
      </BottomSheet>

      <BottomSheet :open="confirmingDelete" :title="t('detail.deleteTitle')" @close="confirmingDelete = false">
        <div class="stack">
          <p class="muted">
            {{ t('detail.deleteBody', { name: habit.name }) }}
          </p>
          <div class="row">
            <button type="button" class="btn" @click="confirmingDelete = false">{{ t('detail.keep') }}</button>
            <span class="spacer" />
            <button type="button" class="btn btn--danger" @click="remove">{{ t('detail.deleteForever') }}</button>
          </div>
        </div>
      </BottomSheet>
    </template>
  </section>
</template>

<style scoped>
.detail { display: grid; gap: var(--space-4); }
.detail__top { display: flex; align-items: center; margin: calc(var(--space-2) * -1) calc(var(--space-2) * -1) 0; }
.detail__head { display: flex; gap: var(--space-4); align-items: flex-start; }
.detail__head .chip { margin-right: var(--space-1); }
.detail__icon {
  flex: none; display: grid; place-items: center; width: 64px; height: 64px; font-size: 32px;
  border-radius: 20px; background: color-mix(in srgb, var(--accent) 16%, transparent);
}
.tiles { display: grid; grid-template-columns: repeat(3, 1fr); gap: var(--space-2); }
.tile { display: grid; gap: 2px; padding: var(--space-3); text-align: center; }
.tile__value { font-size: var(--text-xl); font-weight: 800; }
.tile__label { font-size: var(--text-xs); color: var(--text-muted); }

.history { display: grid; gap: var(--space-3); }
.grid { display: flex; gap: 4px; justify-content: space-between; overflow-x: auto; }
.grid__labels, .grid__week { display: grid; grid-template-rows: repeat(7, 1fr); gap: 4px; }
.grid__labels span { display: grid; place-items: center; height: 22px; font-size: 10px; color: var(--text-muted); }
.cell {
  width: 22px; height: 22px; padding: 0; border: 0; border-radius: 6px;
  background: var(--surface-muted); cursor: pointer;
}
.cell:disabled { cursor: default; }
.cell.is-off { background: transparent; outline: 1px dashed var(--border); outline-offset: -1px; }
.cell--build.is-marked { background: var(--build); }
.cell--break.is-marked { background: var(--break); }
/* Partial: the habit's colour at half strength — progress, not a done day. */
.cell.is-partial { background: color-mix(in srgb, var(--build) 40%, var(--surface-muted)); }
.cell--break:not(.is-marked):not(.is-off) { background: var(--build-soft); }
.cell.is-today { box-shadow: 0 0 0 2px var(--text); }
/* A day off: hatched, so it reads as "not expected" rather than "missed". */
.cell.is-rest:not(.is-marked) {
  background: repeating-linear-gradient(45deg, var(--surface-muted) 0 3px, transparent 3px 6px);
}
.cell.is-busy { opacity: 0.4; }
.cell.cell--legend { display: inline-block; width: 12px; height: 12px; border-radius: 3px; vertical-align: -1px; }
.legend { display: flex; flex-wrap: wrap; gap: var(--space-3); }

.slips { margin: 0; padding: 0; list-style: none; display: grid; gap: var(--space-2); font-size: var(--text-sm); }
.danger-zone { display: flex; gap: var(--space-2); justify-content: center; }
.danger { color: var(--danger); }
@media (min-width: 640px) { .cell:not(.cell--legend), .grid__labels span { width: 28px; height: 28px; } }
</style>
