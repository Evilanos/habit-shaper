import type { Habit, HabitLog } from '@/api/types';

/**
 * Whether a day's log is a done day: completed for a build habit. A measurable
 * habit's partial day is progress, not done — the same rule the server uses
 * for every streak and count.
 */
export function isDone(log: HabitLog | null): boolean {
  return log !== null && log.status === 'completed';
}

/** On track today: a build habit done, a break habit with no relapse logged. */
export function isOnTrack(habit: Habit): boolean {
  return habit.type === 'build' ? isDone(habit.todayLog) : habit.todayLog === null;
}

/**
 * Quick-add steps for a measurable habit: a quarter and a half of the target,
 * rounded to a friendly number (500 and 1000 for 2000 ml, 5 and 10 for 20 pages).
 */
export function quickSteps(target: number): number[] {
  const friendly = (n: number) => {
    if (n <= 1) return 1;
    const magnitude = 10 ** Math.floor(Math.log10(n));
    const step = magnitude >= 10 ? magnitude / 2 : magnitude;
    return Math.max(1, Math.round(n / step) * step);
  };
  return [...new Set([friendly(target / 4), friendly(target / 2)])];
}
