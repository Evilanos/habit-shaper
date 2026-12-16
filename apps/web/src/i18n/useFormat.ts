import { useI18n } from 'vue-i18n';
import type { IsoDate, StreakUnit } from '@/api/types';
import { daysBetween, shortDate, weekdayLabel } from '@/lib/dates';

/**
 * Locale-aware formatting for templates. Date arithmetic stays in lib/dates
 * (pure, locale-free); this layer only decides how a result reads.
 */
export function useFormat() {
  const { t, locale } = useI18n();

  return {
    t,
    /** "3 days" / "3 hari". */
    days: (n: number) => t('common.days', { n }, n),
    /** "3 days" or "3 weeks", by a habit's streak unit. */
    units: (n: number, unit: StreakUnit) => t(unit === 'weeks' ? 'common.weeks' : 'common.days', { n }, n),
    /** "12 Jun" / "12 Jun", with the year when it differs from `reference`. */
    date: (d: IsoDate, reference?: IsoDate) => shortDate(d, reference, locale.value),
    weekday: (d: IsoDate) => weekdayLabel(d, locale.value),
    /** "today", "yesterday", "3 days ago", else a short date. */
    relative: (d: IsoDate, today: IsoDate) => {
      const diff = daysBetween(d, today);
      if (diff === 0) return t('common.today');
      if (diff === 1) return t('common.yesterday');
      if (diff > 1 && diff < 7) return t('common.daysAgo', { n: diff });
      return shortDate(d, today, locale.value);
    },
    percent: (rate: number) =>
      new Intl.NumberFormat(locale.value, { style: 'percent', maximumFractionDigits: 0 }).format(rate),
    greeting: (now: Date = new Date()) => {
      const h = now.getHours();
      if (h < 5) return t('greeting.night');
      if (h < 12) return t('greeting.morning');
      if (h < 18) return t('greeting.afternoon');
      return t('greeting.evening');
    },
  };
}
