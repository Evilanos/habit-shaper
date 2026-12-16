import { describe, expect, it } from 'vitest';
import { createOutbox, type OutboxStorage, type QueuedOp } from '@/offline/outbox';

function memoryStorage(initial: QueuedOp[] = []): OutboxStorage & { saved: QueuedOp[] } {
  const s = {
    saved: initial,
    load: () => s.saved,
    save: (ops: QueuedOp[]) => {
      s.saved = ops;
    },
  };
  return s;
}

const offline = () => Object.assign(new Error('offline'), { isOffline: true });

describe('outbox', () => {
  it('keeps one operation per habit-day: the latest', () => {
    const box = createOutbox(memoryStorage());
    box.enqueue(1, 10, '2026-12-15', { kind: 'mark' });
    box.enqueue(1, 10, '2026-12-15', { kind: 'unmark' });
    box.enqueue(1, 10, '2026-12-15', { kind: 'mark', amount: 2750 });
    expect(box.forUser(1)).toHaveLength(1);
    expect(box.forUser(1)[0]!.op).toEqual({ kind: 'mark', amount: 2750 });
  });

  it('keeps the day the user acted on, and survives a reload', () => {
    const storage = memoryStorage();
    createOutbox(storage).enqueue(1, 10, '2026-12-15', { kind: 'mark' });
    const reloaded = createOutbox(storage);
    expect(reloaded.forUser(1)[0]!.day).toBe('2026-12-15');
  });

  it('sends in order and stops at the first offline failure', async () => {
    const box = createOutbox(memoryStorage());
    box.enqueue(1, 10, '2026-12-14', { kind: 'mark' });
    box.enqueue(1, 10, '2026-12-15', { kind: 'mark' });
    box.enqueue(1, 11, '2026-12-15', { kind: 'unmark' });

    const sent: string[] = [];
    const result = await box.flush(1, async (op) => {
      if (op.habitId === 11) throw offline();
      sent.push(op.day);
    });
    expect(sent).toEqual(['2026-12-14', '2026-12-15']);
    expect(result).toMatchObject({ sent: 2, stillOffline: true });
    expect(box.forUser(1).map((o) => o.habitId)).toEqual([11]);
  });

  it('drops what the server refuses instead of retrying forever', async () => {
    const box = createOutbox(memoryStorage());
    box.enqueue(1, 10, '2026-12-15', { kind: 'mark' });
    const result = await box.flush(1, async () => {
      throw new Error('Habit not found');
    });
    expect(result.rejected).toHaveLength(1);
    expect(result.rejected[0]!.message).toBe('Habit not found');
    expect(box.forUser(1)).toHaveLength(0);
  });

  it("never sends or shows another account's queue", async () => {
    const box = createOutbox(memoryStorage());
    box.enqueue(1, 10, '2026-12-15', { kind: 'mark' });
    box.enqueue(2, 20, '2026-12-15', { kind: 'mark' });
    const seen: number[] = [];
    await box.flush(2, async (op) => {
      seen.push(op.userId);
    });
    expect(seen).toEqual([2]);
    expect(box.hasPending(1, 10)).toBe(true);
    box.clearUser(1);
    expect(box.ops.value).toHaveLength(0);
  });

  it('keeps a newer action queued while an older one is in flight', async () => {
    const box = createOutbox(memoryStorage());
    box.enqueue(1, 10, '2026-12-15', { kind: 'mark' });
    await box.flush(1, async () => {
      // The user un-checks the day while the request is on the wire.
      box.enqueue(1, 10, '2026-12-15', { kind: 'unmark' });
    });
    expect(box.forUser(1).map((o) => o.op.kind)).toEqual(['unmark']);
  });

  it('shares one run between concurrent flushes', async () => {
    const box = createOutbox(memoryStorage());
    box.enqueue(1, 10, '2026-12-15', { kind: 'mark' });
    let calls = 0;
    const send = async () => {
      calls++;
    };
    await Promise.all([box.flush(1, send), box.flush(1, send)]);
    expect(calls).toBe(1);
  });
});
