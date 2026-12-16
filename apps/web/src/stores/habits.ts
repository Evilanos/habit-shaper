import { defineStore } from 'pinia';
import { computed, ref } from 'vue';
import { habitsApi } from '@/api/endpoints';
import type { Habit, HabitInput, HabitPatch, HabitStats } from '@/api/types';
import { currentDay } from '@/composables/useToday';
import { isOnTrack } from '@/lib/habit';

/**
 * Habits for the day being viewed. Mutations update the one affected card
 * from the response instead of refetching the list, which keeps a check-in
 * instant on a slow mobile connection.
 */
export const useHabitsStore = defineStore('habits', () => {
  const habits = ref<Habit[]>([]);
  const loadedFor = ref<string | null>(null);
  const loading = ref(false);
  const error = ref<string | null>(null);
  /** Habit ids with a toggle in flight, so a double tap is ignored. */
  const pending = ref(new Set<number>());

  const active = computed(() => habits.value.filter((h) => h.archivedAt === null));
  const archived = computed(() => habits.value.filter((h) => h.archivedAt !== null));
  /** Habits that are part of today's plan: not on a day off, not a weekly target already met. */
  const dueToday = computed(() => active.value.filter((h) => h.stats.scheduledToday));
  const doneToday = computed(() => dueToday.value.filter(isOnTrack).length);

  async function load(force = false) {
    const day = currentDay();
    if (!force && loadedFor.value === day && habits.value.length) return;
    loading.value = true;
    error.value = null;
    try {
      habits.value = await habitsApi.list(day, true);
      loadedFor.value = day;
    } catch (e) {
      error.value = e instanceof Error ? e.message : String(e);
    } finally {
      loading.value = false;
    }
  }

  function replace(habit: Habit) {
    const i = habits.value.findIndex((h) => h.id === habit.id);
    if (i >= 0) habits.value[i] = habit;
    else habits.value.push(habit);
  }

  function patchStats(id: number, stats: HabitStats, todayLog: Habit['todayLog']) {
    const h = habits.value.find((x) => x.id === id);
    if (h) {
      h.stats = stats;
      h.todayLog = todayLog;
    }
  }

  async function create(input: HabitInput) {
    const habit = await habitsApi.create(input, currentDay());
    replace(habit);
    return habit;
  }

  async function update(id: number, patch: HabitPatch) {
    const habit = await habitsApi.update(id, patch, currentDay());
    replace(habit);
    return habit;
  }

  async function remove(id: number) {
    await habitsApi.remove(id);
    habits.value = habits.value.filter((h) => h.id !== id);
  }

  /** Marks or unmarks today. Optimistic, rolled back if the server refuses. */
  async function toggleToday(habit: Habit, note?: string | null) {
    if (pending.value.has(habit.id)) return;
    const today = currentDay();
    const wasMarked = habit.todayLog !== null;
    const before = { stats: habit.stats, todayLog: habit.todayLog };

    pending.value.add(habit.id);
    patchStats(
      habit.id,
      habit.stats,
      wasMarked
        ? null
        : { id: -1, habitId: habit.id, date: today, status: habit.type === 'build' ? 'completed' : 'relapsed', note: note ?? null, amount: null },
    );
    try {
      if (wasMarked) {
        const { stats } = await habitsApi.unmark(habit.id, today, today);
        patchStats(habit.id, stats, null);
      } else {
        const { log, stats } = await habitsApi.mark(habit.id, today, today, { note });
        patchStats(habit.id, stats, log);
      }
    } catch (e) {
      patchStats(habit.id, before.stats, before.todayLog);
      throw e;
    } finally {
      pending.value.delete(habit.id);
    }
  }

  /**
   * Sets today's total for a measurable habit (0 clears the day). The server
   * decides completed vs partial; the optimistic guess uses the same rule.
   */
  async function setAmount(habit: Habit, amount: number) {
    if (pending.value.has(habit.id) || !habit.target) return;
    const today = currentDay();
    const before = { stats: habit.stats, todayLog: habit.todayLog };

    pending.value.add(habit.id);
    patchStats(
      habit.id,
      habit.stats,
      amount > 0
        ? { id: habit.todayLog?.id ?? -1, habitId: habit.id, date: today, note: habit.todayLog?.note ?? null, amount,
            status: amount >= habit.target.amount ? 'completed' : 'partial' }
        : null,
    );
    try {
      if (amount > 0) {
        const { log, stats } = await habitsApi.mark(habit.id, today, today, { amount });
        patchStats(habit.id, stats, log);
      } else {
        const { stats } = await habitsApi.unmark(habit.id, today, today);
        patchStats(habit.id, stats, null);
      }
    } catch (e) {
      patchStats(habit.id, before.stats, before.todayLog);
      throw e;
    } finally {
      pending.value.delete(habit.id);
    }
  }

  function reset() {
    habits.value = [];
    loadedFor.value = null;
  }

  return { habits, active, archived, dueToday, doneToday, loading, error, pending, load, create, update, remove, toggleToday, setAmount, replace, reset };
});
