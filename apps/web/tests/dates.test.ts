import { describe, expect, it } from 'vitest';
import { daysBetween, localToday, shiftDays, shortDate, startOfWeek, weekday, weekdayLabel } from '@/lib/dates';
import { buildWeeks, isEditable, isScheduled } from '@/lib/weeks';

describe('dates', () => {
  it('reads today in the device timezone, not UTC', () => {
    // 23:30 local on 1 Jan is still 1 Jan, whatever UTC says.
    expect(localToday(new Date(2026, 0, 1, 23, 30))).toBe('2026-01-01');
  });

  it('shifts across month, year and leap-day boundaries', () => {
    expect(shiftDays('2026-03-01', -1)).toBe('2026-02-28');
    expect(shiftDays('2028-03-01', -1)).toBe('2028-02-29');
    expect(shiftDays('2026-12-31', 1)).toBe('2027-01-01');
  });

  it('counts whole days', () => {
    expect(daysBetween('2026-03-28', '2026-03-30')).toBe(2);
    expect(daysBetween('2026-03-30', '2026-03-28')).toBe(-2);
  });

  it('treats Monday as the first weekday', () => {
    expect(weekday('2026-12-14')).toBe(0);
    expect(weekday('2026-12-20')).toBe(6);
    expect(startOfWeek('2026-12-17')).toBe('2026-12-14');
  });

  it('formats short dates and weekdays in the requested language', () => {
    expect(shortDate('2025-12-01', '2026-06-10')).toBe('1 Dec 2025');
    expect(shortDate('2026-12-01', '2026-06-10')).toBe('1 Dec');
    expect(shortDate('2026-12-01', undefined, 'id')).toBe('1 Des');
    expect(weekdayLabel('2026-12-14')).toBe('Mon');
    expect(weekdayLabel('2026-12-14', 'id')).toBe('Sen');
  });
});

describe('schedules in the grid', () => {
  const monFri = { kind: 'weekdays' as const, days: [0, 1, 2, 3, 4], perWeek: null };

  it("marks a weekday habit's days off as rest days", () => {
    const cells = buildWeeks({ today: '2026-12-16', createdOn: '2026-12-01', logs: [], weeks: 1, schedule: monFri })[0]!.days;
    expect(cells.map((c) => c.isRest)).toEqual([false, false, false, false, false, true, true]);
  });

  it('treats daily and weekly habits as expected any day', () => {
    expect(isScheduled(undefined, '2026-12-13')).toBe(true);
    expect(isScheduled({ kind: 'weekly', days: [], perWeek: 3 }, '2026-12-13')).toBe(true);
    expect(isScheduled(monFri, '2026-12-13')).toBe(false);
  });
});

describe('history grid', () => {
  const today = '2026-06-10'; // a Wednesday
  const weeks = buildWeeks({
    today,
    createdOn: '2026-06-02',
    logs: [{ id: 1, habitId: 1, date: '2026-06-09', status: 'completed', note: null, amount: null }],
    weeks: 2,
  });

  it('is rectangular, Monday-aligned and ends with the current week', () => {
    expect(weeks).toHaveLength(2);
    expect(weeks.every((w) => w.days.length === 7)).toBe(true);
    expect(weeks[0]!.start).toBe('2026-06-01');
    expect(weeks[1]!.start).toBe('2026-06-08');
  });

  it('flags marked, future, today and pre-creation cells', () => {
    const cell = (date: string) => weeks.flatMap((w) => w.days).find((d) => d.date === date)!;
    expect(cell('2026-06-09').marked).toBe(true);
    expect(cell('2026-06-10').isToday).toBe(true);
    expect(cell('2026-06-11').isFuture).toBe(true);
    expect(cell('2026-06-01').isBeforeStart).toBe(true);
    expect(isEditable(cell('2026-06-11'), today)).toBe(false);
    expect(isEditable(cell('2026-06-01'), today)).toBe(false);
    expect(isEditable(cell('2026-06-02'), today)).toBe(true);
  });
});
