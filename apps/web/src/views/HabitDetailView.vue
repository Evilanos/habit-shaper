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
import { pluralDays, relativeDay, shiftDays, shortDate, weekdayLabel } from '@/lib/dates';
import { buildWeeks, isEditable, type DayCell } from '@/lib/weeks';
import { useHabitsStore } from '@/stores/habits';

const props = defineProps<{ id: number }>();
const WEEKS = 12;

const router = useRouter();
const store = useHabitsStore();
const today = useToday();
const online = useOnline();
const toast = useToast();
const form = useForm();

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
const weeks = computed(() =>
  habit.value ? buildWeeks({ today: today.value, createdOn: habit.value.createdOn, logs: logs.value, weeks: WEEKS }) : [],
);
const slips = computed(() => [...logs.value].filter((l) => l.status === 'relapsed').reverse().slice(0, 8));

function cellLabel(cell: DayCell): string {
  const what = isBuild.value ? (cell.marked ? 'done' : 'not done') : cell.marked ? 'slipped' : 'clean';
  return `${weekdayLabel(cell.date)} ${shortDate(cell.date, today.value)}: ${cell.isFuture || cell.isBeforeStart ? 'not tracked' : what}`;
}

/** Back-filling a forgotten day is the most common correction, so any past cell is one tap. */
async function toggleDay(cell: DayCell) {
  const h = habit.value;
  if (!h || !isEditable(cell, today.value) || busyDay.value || !online.value || h.archivedAt) return;
  busyDay.value = cell.date;
  try {
    if (cell.marked) {
      const { stats } = await habitsApi.unmark(h.id, cell.date, today.value);
      logs.value = logs.value.filter((l) => l.date !== cell.date);
      h.stats = stats;
      if (cell.isToday) h.todayLog = null;
    } else {
      const { log, stats } = await habitsApi.mark(h.id, cell.date, today.value);
      logs.value = [...logs.value, log];
      h.stats = stats;
      if (cell.isToday) h.todayLog = log;
    }
    store.replace({ ...h });
  } catch (e) {
    toast.show(messageOf(e), 'error');
  } finally {
    busyDay.value = null;
  }
}

async function save(input: HabitInput) {
  const updated = await form.submit(() =>
    store.update(props.id, { name: input.name, description: input.description, color: input.color, icon: input.icon }),
  );
  if (updated) {
    habit.value = updated;
    editing.value = false;
    toast.show('Saved', 'success');
  }
}

async function setArchived(archived: boolean) {
  try {
    habit.value = await store.update(props.id, { archived });
    toast.show(archived ? 'Archived — history kept' : 'Restored', 'success');
  } catch (e) {
    toast.show(messageOf(e), 'error');
  }
}

async function remove() {
  try {
    await store.remove(props.id);
    toast.show('Habit deleted');
    await router.replace({ name: 'today' });
  } catch (e) {
    toast.show(messageOf(e), 'error');
  }
}
</script>

<template>
  <section class="detail">
    <header class="detail__top">
      <RouterLink :to="{ name: 'today' }" class="btn btn--ghost btn--icon" aria-label="Back to today">
        <AppIcon name="back" />
      </RouterLink>
      <span class="spacer" />
      <template v-if="habit">
        <button type="button" class="btn btn--ghost btn--icon" aria-label="Edit habit" :disabled="!online" @click="editing = true">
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
          <span class="chip" :class="isBuild ? 'chip--build' : 'chip--break'">{{ isBuild ? 'Building' : 'Breaking' }}</span>
          <span v-if="habit.archivedAt" class="chip">Archived</span>
          <h1>{{ habit.name }}</h1>
          <p v-if="habit.description" class="muted">{{ habit.description }}</p>
        </div>
      </div>

      <div class="tiles">
        <div class="tile card">
          <span class="tile__value">{{ habit.stats.currentStreak }}</span>
          <span class="tile__label">{{ isBuild ? 'Current streak' : 'Days clean' }}</span>
        </div>
        <div class="tile card">
          <span class="tile__value">{{ habit.stats.longestStreak }}</span>
          <span class="tile__label">Best run</span>
        </div>
        <div class="tile card">
          <span class="tile__value">{{ Math.round(habit.stats.weeklyCompletionRate * 100) }}%</span>
          <span class="tile__label">
            {{ habit.stats.weeklyCompletedDays }}/{{ habit.stats.weeklyWindowDays }} {{ isBuild ? 'done' : 'clean' }}
          </span>
        </div>
      </div>

      <section class="card history" aria-labelledby="history-title">
        <div class="row">
          <h2 id="history-title">Last {{ WEEKS }} weeks</h2>
          <span class="spacer" />
          <span class="small muted">Tap a day to correct it</span>
        </div>
        <div class="grid" role="grid" :aria-label="`History for ${habit.name}`">
          <div class="grid__labels" aria-hidden="true">
            <span v-for="(d, i) in ['M', 'T', 'W', 'T', 'F', 'S', 'S']" :key="i">{{ d }}</span>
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
                'is-busy': busyDay === cell.date,
                [`cell--${habit.type}`]: true,
              }"
              :disabled="!isEditable(cell, today) || !online || !!habit.archivedAt"
              :aria-pressed="cell.marked"
              :aria-label="cellLabel(cell)"
              :title="cell.note ?? undefined"
              @click="toggleDay(cell)"
            />
          </div>
        </div>
        <div class="legend small muted">
          <span><i class="cell cell--legend" :class="`cell--${habit.type} is-marked`" /> {{ isBuild ? 'Done' : 'Slip' }}</span>
          <span><i class="cell cell--legend" :class="`cell--${habit.type}`" /> {{ isBuild ? 'Missed' : 'Clean' }}</span>
          <span>Tracking since {{ shortDate(habit.createdOn, today) }}</span>
        </div>
      </section>

      <section v-if="!isBuild" class="card stack" aria-labelledby="slips-title">
        <h2 id="slips-title">Recent slips</h2>
        <p v-if="!slips.length" class="muted">None in the last {{ WEEKS }} weeks. 🎉</p>
        <ul v-else class="slips">
          <li v-for="s in slips" :key="s.id">
            <strong>{{ relativeDay(s.date, today) }}</strong>
            <span class="muted"> — {{ s.note || 'no note' }}</span>
          </li>
        </ul>
        <p v-if="habit.stats.lastRelapseDate" class="small muted">
          {{ pluralDays(habit.stats.currentStreak) }} since the last one.
        </p>
      </section>

      <section class="danger-zone">
        <button v-if="!habit.archivedAt" type="button" class="btn" :disabled="!online" @click="setArchived(true)">
          <AppIcon name="archive" :size="18" /> Archive
        </button>
        <button v-else type="button" class="btn" :disabled="!online" @click="setArchived(false)">
          <AppIcon name="restore" :size="18" /> Restore
        </button>
        <button type="button" class="btn btn--ghost danger" :disabled="!online" @click="confirmingDelete = true">
          <AppIcon name="trash" :size="18" /> Delete
        </button>
      </section>

      <BottomSheet :open="editing" title="Edit habit" @close="editing = false">
        <HabitForm :habit="habit" :busy="form.busy.value" :errors="form.fieldErrors.value" @submit="save" @cancel="editing = false" />
      </BottomSheet>

      <BottomSheet :open="confirmingDelete" title="Delete this habit?" @close="confirmingDelete = false">
        <div class="stack">
          <p class="muted">
            This removes <strong>{{ habit.name }}</strong>, its whole history and any goals linked to it.
            Archiving keeps the history instead.
          </p>
          <div class="row">
            <button type="button" class="btn" @click="confirmingDelete = false">Keep it</button>
            <span class="spacer" />
            <button type="button" class="btn btn--danger" @click="remove">Delete forever</button>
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
.cell--break:not(.is-marked):not(.is-off) { background: var(--build-soft); }
.cell.is-today { box-shadow: 0 0 0 2px var(--text); }
.cell.is-busy { opacity: 0.4; }
.cell.cell--legend { display: inline-block; width: 12px; height: 12px; border-radius: 3px; vertical-align: -1px; }
.legend { display: flex; flex-wrap: wrap; gap: var(--space-3); }

.slips { margin: 0; padding: 0; list-style: none; display: grid; gap: var(--space-2); font-size: var(--text-sm); }
.danger-zone { display: flex; gap: var(--space-2); justify-content: center; }
.danger { color: var(--danger); }
@media (min-width: 640px) { .cell:not(.cell--legend), .grid__labels span { width: 28px; height: 28px; } }
</style>
