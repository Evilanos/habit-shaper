import { computed, ref } from 'vue';
import type { IsoDate } from '@/api/types';

/**
 * Check-ins made without a connection, waiting to be sent.
 *
 * Every operation is absolute — "mark this day", "unmark it", "set its total
 * to 2750" — so the server can apply it late, or twice, with the same result.
 * That is what makes queueing safe: replaying never double-counts.
 *
 * Operations are coalesced per habit and day: tapping a day on, off and on
 * again while offline leaves one "mark" to send. The day is the one the user
 * acted on, captured at the time, so a check-in made at 23:50 and synced the
 * next morning still lands on the right day.
 */

export type DayOp =
  | { kind: 'mark'; note?: string | null; amount?: number }
  | { kind: 'unmark' };

export interface QueuedOp {
  /** `${userId}:${habitId}:${day}` — one pending operation per habit-day. */
  key: string;
  userId: number;
  habitId: number;
  day: IsoDate;
  op: DayOp;
  /**
   * Strictly increasing per outbox. Identifies one queued action even when
   * two land in the same millisecond, which a timestamp could not.
   */
  seq: number;
}

export interface OutboxStorage {
  load(): QueuedOp[];
  save(ops: QueuedOp[]): void;
}

const STORAGE_KEY = 'habit-shaper.outbox';

/** localStorage, wrapped so a blocked or full storage degrades to memory. */
export const localStorageOutbox: OutboxStorage = {
  load() {
    try {
      const raw = localStorage.getItem(STORAGE_KEY);
      const parsed: unknown = raw ? JSON.parse(raw) : [];
      return Array.isArray(parsed) ? (parsed as QueuedOp[]) : [];
    } catch {
      return [];
    }
  },
  save(ops) {
    try {
      if (ops.length) localStorage.setItem(STORAGE_KEY, JSON.stringify(ops));
      else localStorage.removeItem(STORAGE_KEY);
    } catch {
      /* the queue lives in memory for this session */
    }
  },
};

/** Sends one queued operation. Must throw an error with `isOffline` set when unreachable. */
export type Sender = (op: QueuedOp) => Promise<void>;

export interface FlushResult {
  sent: number;
  /** Operations the server refused; they are dropped, not retried forever. */
  rejected: { op: QueuedOp; message: string }[];
  /** True when the connection dropped again mid-flush. */
  stillOffline: boolean;
}

export function createOutbox(storage: OutboxStorage) {
  const ops = ref<QueuedOp[]>(storage.load());
  let nextSeq = ops.value.reduce((m, o) => Math.max(m, o.seq ?? 0), 0) + 1;
  let flushing: Promise<FlushResult> | null = null;

  function persist() {
    storage.save(ops.value);
  }

  function enqueue(userId: number, habitId: number, day: IsoDate, op: DayOp) {
    const key = `${userId}:${habitId}:${day}`;
    // The newest action replaces any older one for the same day, and goes to
    // the end so it is sent after everything queued before it.
    ops.value = [...ops.value.filter((o) => o.key !== key), { key, userId, habitId, day, op, seq: nextSeq++ }];
    persist();
  }

  /** Pending operations for one user (another account's queue is never shown or sent). */
  function forUser(userId: number) {
    return ops.value.filter((o) => o.userId === userId);
  }

  function hasPending(userId: number, habitId: number) {
    return ops.value.some((o) => o.userId === userId && o.habitId === habitId);
  }

  function clearUser(userId: number) {
    ops.value = ops.value.filter((o) => o.userId !== userId);
    persist();
  }

  /**
   * Sends this user's queue in order. Stops at the first offline failure,
   * keeping it and everything after; drops what the server refuses.
   * Concurrent calls share one run.
   */
  function flush(userId: number, send: Sender): Promise<FlushResult> {
    if (flushing) return flushing;
    flushing = (async () => {
      const result: FlushResult = { sent: 0, rejected: [], stillOffline: false };
      for (const op of forUser(userId)) {
        try {
          await send(op);
          result.sent++;
        } catch (e) {
          if ((e as { isOffline?: boolean }).isOffline) {
            result.stillOffline = true;
            break;
          }
          result.rejected.push({ op, message: e instanceof Error ? e.message : String(e) });
        }
        // Remove only the entry that was sent: a newer action for the same
        // day may have been queued while this request was in flight.
        ops.value = ops.value.filter((o) => o.seq !== op.seq);
        persist();
      }
      return result;
    })().finally(() => {
      flushing = null;
    });
    return flushing;
  }

  return {
    ops: computed(() => ops.value),
    enqueue,
    forUser,
    hasPending,
    clearUser,
    flush,
  };
}

/** The app's single outbox, persisted in localStorage. */
export const outbox = createOutbox(localStorageOutbox);
