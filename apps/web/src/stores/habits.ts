import { defineStore } from 'pinia';
import { computed, ref } from 'vue';
import { ApiError } from '@/api/client';
import { habitsApi } from '@/api/endpoints';
import type { Habit, HabitInput, HabitLog, HabitPatch, HabitStats, IsoDate } from '@/api/types';
import { currentDay } from '@/composables/useToday';
import { isOnTrack } from '@/lib/habit';
import { outbox, type DayOp, type FlushResult } from '@/offline/outbox';
import { sendDayOp, sendQueued } from '@/offline/send';
import { useAuthStore } from './auth';

export interface LogResult {
  /** True when the check-in was saved on the device to sync later. */
  queued: boolean;
  log: HabitLog | null;
  /** Fresh stats from the server; absent while queued. */
  stats?: HabitStats;
}

/**
 * What a day's log will look like once the server applies `op`, so the UI can
 * show it before (or without) a round trip. Measurable habits use the same
 * completed/partial rule as the server.
 */
function predictLog(habit: Habit, day: IsoDate, op: DayOp, previous: HabitLog | null): HabitLog | null {
  if (op.kind === 'unmark') return null;
  const amount = op.amount ?? null;
  const status =
    habit.type === 'break' ? 'relapsed' : habit.target && (amount ?? 0) < habit.target.amount ? 'partial' : 'completed';
  return { id: previous?.id ?? -1, habitId: habit.id, date: day, status, note: op.note ?? previous?.note ?? null, amount };
}

/**
 * Habits for the day being viewed. Mutations update the one affected card
 * from the response instead of refetching the list, which keeps a check-in
 * instant on a slow mobile connection — and, offline, check-ins go to the
 * outbox and sync when the connection returns.
 */
export const useHabitsStore = defineStore('habits', () => {
  const habits = ref<Habit[]>([]);
  const loadedFor = ref<string | null>(null);
  const loading = ref(false);
  const error = ref<string | null>(null);
  /** Habit ids with a request in flight, so a double tap is ignored. */
  const pending = ref(new Set<number>());

  const userId = () => useAuthStore().user?.id;

  const active = computed(() => habits.value.filter((h) => h.archivedAt === null));
  const archived = computed(() => habits.value.filter((h) => h.archivedAt !== null));
  /** Habits that are part of today's plan: not on a day off, not a weekly target already met. */
  const dueToday = computed(() => active.value.filter((h) => h.stats.scheduledToday));
  const doneToday = computed(() => dueToday.value.filter(isOnTrack).length);
  /** Habit ids with check-ins waiting in the outbox. */
  const unsynced = computed(() => {
    const id = userId();
    return new Set(id === undefined ? [] : outbox.ops.value.filter((o) => o.userId === id).map((o) => o.habitId));
  });

  /**
   * Shows queued check-ins for today on top of whatever the list says — the
   * list may come from the offline cache, from before they were made.
   */
  function overlayQueued() {
    const id = userId();
    if (id === undefined) return;
    const today = currentDay();
    for (const q of outbox.forUser(id)) {
      const h = habits.value.find((x) => x.id === q.habitId);
      if (h && q.day === today) h.todayLog = predictLog(h, today, q.op, h.todayLog);
    }
  }

  async function load(force = false) {
    const day = currentDay();
    if (!force && loadedFor.value === day && habits.value.length) return;
    loading.value = true;
    error.value = null;
    try {
      habits.value = await habitsApi.list(day, true);
      loadedFor.value = day;
      overlayQueued();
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

  function patch(id: number, changes: { stats?: HabitStats; todayLog?: HabitLog | null }) {
    const h = habits.value.find((x) => x.id === id);
    if (!h) return;
    if (changes.stats) h.stats = changes.stats;
    if (changes.todayLog !== undefined) h.todayLog = changes.todayLog;
  }

  async function create(input: HabitInput) {
    const habit = await habitsApi.create(input, currentDay());
    replace(habit);
    return habit;
  }

  async function update(id: number, changes: HabitPatch) {
    const habit = await habitsApi.update(id, changes, currentDay());
    replace(habit);
    return habit;
  }

  async function remove(id: number) {
    await habitsApi.remove(id);
    habits.value = habits.value.filter((h) => h.id !== id);
  }

  /**
   * The one path every check-in takes: today's toggle, an amount, a corrected
   * past day. Online it is sent at once (optimistic, rolled back on refusal).
   * Offline — or while this habit still has queued check-ins, so nothing
   * overtakes them — it goes to the outbox and the prediction stays on screen.
   */
  async function logDay(habit: Habit, day: IsoDate, op: DayOp): Promise<LogResult> {
    const today = currentDay();
    const isToday = day === today;
    const before = habit.todayLog;
    const guess = predictLog(habit, day, op, isToday ? habit.todayLog : null);
    const uid = userId();

    const queue = (): LogResult => {
      outbox.enqueue(uid!, habit.id, day, op);
      return { queued: true, log: guess };
    };

    if (isToday) patch(habit.id, { todayLog: guess });
    if (uid !== undefined && (!navigator.onLine || outbox.hasPending(uid, habit.id))) return queue();

    pending.value.add(habit.id);
    try {
      const { log, stats } = await sendDayOp(habit.id, day, op, today);
      patch(habit.id, isToday ? { stats, todayLog: log } : { stats });
      return { queued: false, log, stats };
    } catch (e) {
      if (e instanceof ApiError && e.isOffline && uid !== undefined) return queue();
      if (isToday) patch(habit.id, { todayLog: before });
      throw e;
    } finally {
      pending.value.delete(habit.id);
    }
  }

  /** Marks or unmarks today. */
  function toggleToday(habit: Habit, note?: string | null) {
    if (pending.value.has(habit.id)) return Promise.resolve(null);
    return logDay(habit, currentDay(), habit.todayLog ? { kind: 'unmark' } : { kind: 'mark', note });
  }

  /** Sets today's total for a measurable habit; 0 clears the day. */
  function setAmount(habit: Habit, amount: number) {
    if (pending.value.has(habit.id) || !habit.target) return Promise.resolve(null);
    return logDay(habit, currentDay(), amount > 0 ? { kind: 'mark', amount } : { kind: 'unmark' });
  }

  /**
   * Sends queued check-ins, then refreshes the list so every streak comes
   * from the server again. Safe to call often: it is a no-op with nothing
   * queued, and concurrent calls share one run.
   */
  async function sync(): Promise<FlushResult | null> {
    const uid = userId();
    if (uid === undefined || !outbox.forUser(uid).length || !navigator.onLine) return null;
    const result = await outbox.flush(uid, sendQueued);
    if (result.sent || result.rejected.length) await load(true);
    return result;
  }

  function reset() {
    habits.value = [];
    loadedFor.value = null;
  }

  return {
    habits, active, archived, dueToday, doneToday, loading, error, pending, unsynced,
    load, create, update, remove, logDay, toggleToday, setAmount, sync, replace, reset,
  };
});
