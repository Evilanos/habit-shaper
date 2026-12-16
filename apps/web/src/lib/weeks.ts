import type { HabitLog, IsoDate, Schedule } from '@/api/types';
import { daysBetween, shiftDays, startOfWeek, weekday } from './dates';

/**
 * The history grid as a pure function of three dates and a set of logs, kept
 * free of Vue so the awkward cases — future cells, week boundaries, a partial
 * first week — are decidable by reading rather than clicking.
 */

export const DAYS_PER_WEEK = 7;

export interface DayCell {
  date: IsoDate;
  /** Row 0 is Monday. */
  weekday: number;
  /** A log exists: a completed day for build, a relapse for break. */
  marked: boolean;
  /** A measurable habit's day with progress below target. */
  isPartial: boolean;
  amount: number | null;
  note: string | null;
  isFuture: boolean;
  isToday: boolean;
  isBeforeStart: boolean;
  /** Not one of a weekday habit's days. Still loggable, as an extra. */
  isRest: boolean;
}

/** Whether a schedule expects the habit on `date` (weekly habits: any day). */
export function isScheduled(schedule: Schedule | undefined, date: IsoDate): boolean {
  return schedule?.kind !== 'weekdays' || schedule.days.includes(weekday(date));
}

export interface WeekColumn {
  start: IsoDate;
  days: DayCell[];
}

export function buildWeeks(params: {
  today: IsoDate;
  createdOn: IsoDate;
  logs: readonly HabitLog[];
  weeks: number;
  schedule?: Schedule;
}): WeekColumn[] {
  const { today, createdOn, logs, weeks, schedule } = params;
  const marks = new Map(logs.map((l) => [l.date, l] as const));
  const firstMonday = shiftDays(startOfWeek(today), -DAYS_PER_WEEK * (weeks - 1));

  return Array.from({ length: weeks }, (_, w) => {
    const start = shiftDays(firstMonday, w * DAYS_PER_WEEK);
    return {
      start,
      days: Array.from({ length: DAYS_PER_WEEK }, (_unused, weekday) => {
        const date = shiftDays(start, weekday);
        const log = marks.get(date);
        return {
          date,
          weekday,
          marked: log !== undefined && log.status !== 'partial',
          isPartial: log?.status === 'partial',
          amount: log?.amount ?? null,
          note: log?.note ?? null,
          isFuture: daysBetween(today, date) > 0,
          isToday: date === today,
          isBeforeStart: daysBetween(createdOn, date) < 0,
          isRest: !isScheduled(schedule, date),
        };
      }),
    };
  });
}

/** Whether a cell can be toggled: it happened, after the habit existed, within a year. */
export function isEditable(cell: DayCell, today: IsoDate): boolean {
  return !cell.isFuture && !cell.isBeforeStart && daysBetween(cell.date, today) <= 365;
}
