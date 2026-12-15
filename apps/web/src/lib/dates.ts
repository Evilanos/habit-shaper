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

const WEEKDAYS = ['Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat', 'Sun'] as const;
const MONTHS = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'] as const;

export function weekdayLabel(date: IsoDate): string {
  return WEEKDAYS[weekday(date)] ?? '';
}

/** "12 Jun", or "12 Jun 2025" when the year differs from `reference`'s. */
export function shortDate(date: IsoDate, reference?: IsoDate): string {
  const [y, m, d] = date.split('-').map(Number) as [number, number, number];
  const base = `${d} ${MONTHS[m - 1]}`;
  return reference && reference.slice(0, 4) !== String(y) ? `${base} ${y}` : base;
}

/** "Today", "Yesterday", "3 days ago", or a short date. */
export function relativeDay(date: IsoDate, today: IsoDate): string {
  const diff = daysBetween(date, today);
  if (diff === 0) return 'today';
  if (diff === 1) return 'yesterday';
  if (diff > 1 && diff < 7) return `${diff} days ago`;
  return shortDate(date, today);
}

export function pluralDays(n: number): string {
  return `${n} ${n === 1 ? 'day' : 'days'}`;
}

export function greeting(now: Date = new Date()): string {
  const h = now.getHours();
  if (h < 5) return 'Still up';
  if (h < 12) return 'Good morning';
  if (h < 18) return 'Good afternoon';
  return 'Good evening';
}
