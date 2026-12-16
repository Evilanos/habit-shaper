import { habitsApi } from '@/api/endpoints';
import type { HabitLog, HabitStats, IsoDate } from '@/api/types';
import { currentDay } from '@/composables/useToday';
import type { DayOp, QueuedOp } from './outbox';

/**
 * Performs one day operation against the API. `today` is when the stats in
 * the answer are computed for — the moment of sending, not of queueing — so a
 * check-in synced the next morning returns this morning's streak.
 */
export async function sendDayOp(
  habitId: number,
  day: IsoDate,
  op: DayOp,
  today: IsoDate = currentDay(),
): Promise<{ log: HabitLog | null; stats: HabitStats }> {
  if (op.kind === 'unmark') {
    const { stats } = await habitsApi.unmark(habitId, day, today);
    return { log: null, stats };
  }
  return habitsApi.mark(habitId, day, today, { note: op.note, amount: op.amount });
}

/** Adapter for outbox.flush. */
export const sendQueued = (q: QueuedOp) => sendDayOp(q.habitId, q.day, q.op).then(() => undefined);
