import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { createPinia, setActivePinia } from 'pinia';
import type { Habit } from '@/api/types';
import { outbox } from '@/offline/outbox';
import { useAuthStore } from '@/stores/auth';
import { useHabitsStore } from '@/stores/habits';

const TODAY = '2026-06-03';
vi.mock('@/composables/useToday', () => ({ currentDay: () => TODAY, useToday: () => ({ value: TODAY }) }));

function habit(over: Partial<Habit> = {}): Habit {
  return {
    id: 7, name: 'Meditate', type: 'build', description: null, color: null, icon: null, createdOn: '2026-06-01',
    reminderTime: null, schedule: { kind: 'daily', days: [0, 1, 2, 3, 4, 5, 6], perWeek: null }, target: null,
    archivedAt: null, createdAt: '2026-06-01T00:00:00Z', todayLog: null,
    stats: {
      currentStreak: 2, longestStreak: 2, weeklyCompletedDays: 2, weeklyMissedDays: 1, weeklyCompletionRate: 0.6667,
      weeklyWindowDays: 3, lastRelapseDate: null, streakUnit: 'days', scheduledToday: true,
    },
    ...over,
  };
}

const json = (body: unknown, status = 200) => new Response(JSON.stringify(body), { status });

let online = true;

beforeEach(() => {
  setActivePinia(createPinia());
  online = true;
  vi.stubGlobal('navigator', { get onLine() { return online; } });
  const auth = useAuthStore();
  auth.user = { id: 1, email: 'a@example.com', displayName: null, timezone: 'UTC', locale: 'en', createdAt: '' };
  outbox.clearUser(1);
});

afterEach(() => {
  vi.unstubAllGlobals();
  outbox.clearUser(1);
});

describe('offline check-ins', () => {
  it('queues while offline, shows the check-in, and sends it to its own day later', async () => {
    const store = useHabitsStore();
    store.habits = [habit()];

    online = false;
    const fetchMock = vi.fn();
    vi.stubGlobal('fetch', fetchMock);

    const result = await store.toggleToday(store.habits[0]!);
    expect(result?.queued).toBe(true);
    expect(fetchMock).not.toHaveBeenCalled();
    expect(store.habits[0]!.todayLog?.status).toBe('completed'); // shown at once
    expect(store.unsynced.has(7)).toBe(true);

    // Back online: one PUT for the queued day, then the list is refreshed.
    online = true;
    const calls: string[] = [];
    fetchMock.mockImplementation(async (url: URL, init: RequestInit) => {
      calls.push(`${init.method} ${url.pathname}`);
      if (init.method === 'PUT') return json({ log: { id: 1, habitId: 7, date: TODAY, status: 'completed', note: null, amount: null }, stats: habit().stats });
      return json({ habits: [habit({ todayLog: { id: 1, habitId: 7, date: TODAY, status: 'completed', note: null, amount: null } })] });
    });
    const synced = await store.sync();
    expect(synced?.sent).toBe(1);
    expect(calls).toEqual([`PUT /api/habits/7/logs/${TODAY}`, 'GET /api/habits']);
    expect(store.unsynced.has(7)).toBe(false);
  });

  it('queues when the request fails for lack of network, rather than rolling back', async () => {
    const store = useHabitsStore();
    store.habits = [habit()];
    vi.stubGlobal('fetch', vi.fn().mockRejectedValue(new TypeError('Failed to fetch')));

    const result = await store.toggleToday(store.habits[0]!);
    expect(result?.queued).toBe(true);
    expect(store.habits[0]!.todayLog).not.toBeNull();
  });

  it('rolls back when the server refuses the check-in', async () => {
    const store = useHabitsStore();
    store.habits = [habit()];
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(
      json({ error: { code: 'CONFLICT', message: 'This habit is archived' } }, 409),
    ));

    await expect(store.toggleToday(store.habits[0]!)).rejects.toThrow('This habit is archived');
    expect(store.habits[0]!.todayLog).toBeNull();
    expect(store.unsynced.size).toBe(0);
  });

  it('keeps later check-ins behind queued ones, so nothing overtakes', async () => {
    const store = useHabitsStore();
    store.habits = [habit()];
    online = false;
    vi.stubGlobal('fetch', vi.fn());
    await store.toggleToday(store.habits[0]!);

    // Online again, but the habit still has a queued check-in: the next
    // action joins the queue instead of racing ahead of it.
    online = true;
    const fetchMock = vi.fn();
    vi.stubGlobal('fetch', fetchMock);
    const result = await store.logDay(store.habits[0]!, '2026-06-02', { kind: 'mark' });
    expect(result.queued).toBe(true);
    expect(fetchMock).not.toHaveBeenCalled();
    expect(outbox.forUser(1).map((o) => o.day)).toEqual([TODAY, '2026-06-02']);
  });

  it('predicts partial vs completed for an amount logged offline', async () => {
    const store = useHabitsStore();
    store.habits = [habit({ target: { amount: 2000, unit: 'ml' } })];
    online = false;
    vi.stubGlobal('fetch', vi.fn());

    await store.setAmount(store.habits[0]!, 1250);
    expect(store.habits[0]!.todayLog).toMatchObject({ status: 'partial', amount: 1250 });
    await store.setAmount(store.habits[0]!, 2000);
    expect(store.habits[0]!.todayLog).toMatchObject({ status: 'completed', amount: 2000 });
    expect(outbox.forUser(1)).toHaveLength(1); // coalesced: the latest total wins
  });
});
