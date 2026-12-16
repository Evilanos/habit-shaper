import { describe, expect, it } from 'vitest';
import type { Habit, HabitLog } from '@/api/types';
import { isDone, isOnTrack, quickSteps } from '@/lib/habit';

const log = (status: HabitLog['status']): HabitLog => ({ id: 1, habitId: 1, date: '2026-06-03', status, note: null, amount: null });

describe('done days', () => {
  it('counts completed, never partial', () => {
    expect(isDone(log('completed'))).toBe(true);
    expect(isDone(log('partial'))).toBe(false);
    expect(isDone(null)).toBe(false);
  });

  it('puts a break habit on track while nothing is logged', () => {
    const brk = { type: 'break', todayLog: null } as Habit;
    expect(isOnTrack(brk)).toBe(true);
    expect(isOnTrack({ ...brk, todayLog: log('relapsed') })).toBe(false);
    expect(isOnTrack({ type: 'build', todayLog: log('partial') } as Habit)).toBe(false);
  });
});

describe('quickSteps', () => {
  it('offers friendly quarter and half steps', () => {
    expect(quickSteps(2000)).toEqual([500, 1000]);
    expect(quickSteps(20)).toEqual([5, 10]);
    expect(quickSteps(1)).toEqual([1]);
  });
});
