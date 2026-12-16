import type { IsoDate } from '@/api/types';

/**
 * Calendar-day arithmetic on `YYYY-MM-DD` strings.
 *
 * Days are parsed at UTC midnight so subtracting two of them always yields a
 * whole number — no daylight-saving hour can make a 23-hour day look like a
 * broken streak. Only `localToday` reads the device clock, and it reads it in
 * the device's own timezone, because that is the user's day.
 */

const MS_PER_DAY = 86_400_000;

const pad = (n: number) => String(n).padStart(2, '0');

export function localToday(now: Date = new Date()): IsoDate {
  return `${now.getFullYear()}-${pad(now.getMonth() + 1)}-${pad(now.getDate())}`;
}

function toUtc(date: IsoDate): number {
  const [y, m, d] = date.split('-').map(Number) as [number, number, number];
  return Date.UTC(y, m - 1, d);
}

function fromUtc(ms: number): IsoDate {
  return new Date(ms).toISOString().slice(0, 10);
}

export function shiftDays(date: IsoDate, delta: number): IsoDate {
  return fromUtc(toUtc(date) + delta * MS_PER_DAY);
}

/** Whole days from `from` to `to`; negative when `to` is earlier. */
export function daysBetween(from: IsoDate, to: IsoDate): number {
  return Math.round((toUtc(to) - toUtc(from)) / MS_PER_DAY);
}

/** Monday = 0 … Sunday = 6. */
export function weekday(date: IsoDate): number {
  return (new Date(toUtc(date)).getUTCDay() + 6) % 7;
}

/** The Monday on or before `date`. */
export function startOfWeek(date: IsoDate): IsoDate {
  return shiftDays(date, -weekday(date));
}

/**
 * Formatting goes through Intl so names follow the active language ("Mon" /
 * "Sen", "Dec" / "Des"). Dates are formatted in UTC because they were
 * parsed at UTC midnight; the device timezone must not shift the day.
 */
function fmt(date: IsoDate, locale: string, options: Intl.DateTimeFormatOptions): string {
  return new Intl.DateTimeFormat(locale, { timeZone: 'UTC', ...options }).format(new Date(toUtc(date)));
}

export function weekdayLabel(date: IsoDate, locale = 'en-GB'): string {
  return fmt(date, locale, { weekday: 'short' });
}

/** "12 Jun", or "12 Jun 2025" when the year differs from `reference`'s. */
export function shortDate(date: IsoDate, reference?: IsoDate, locale = 'en-GB'): string {
  const withYear = reference !== undefined && reference.slice(0, 4) !== date.slice(0, 4);
  return fmt(date, locale, { day: 'numeric', month: 'short', ...(withYear ? { year: 'numeric' } : {}) });
}
