import { afterEach, describe, expect, it } from 'vitest';
import { mount, RouterLinkStub } from '@vue/test-utils';
import HabitCard from '@/components/HabitCard.vue';
import type { Habit } from '@/api/types';
import { i18n } from '@/i18n';

function habit(over: Partial<Habit> = {}): Habit {
  return {
    id: 1, name: 'Meditate', type: 'build', description: null, color: null, icon: null,
    createdOn: '2026-06-01', reminderTime: null, schedule: { kind: 'daily', days: [0, 1, 2, 3, 4, 5, 6], perWeek: null }, target: null, archivedAt: null, createdAt: '2026-06-01T00:00:00Z', todayLog: null,
    stats: {
      currentStreak: 3, longestStreak: 5, weeklyCompletedDays: 2, weeklyMissedDays: 1,
      weeklyCompletionRate: 0.6667, weeklyWindowDays: 3, lastRelapseDate: null,
      streakUnit: 'days', scheduledToday: true,
    },
    ...over,
  };
}

const mountCard = (h: Habit, disabled = false) =>
  mount(HabitCard, {
    props: { habit: h, today: '2026-06-03', busy: false, disabled },
    global: { plugins: [i18n], stubs: { RouterLink: RouterLinkStub } },
  });

afterEach(() => {
  i18n.global.locale.value = 'en';
});

describe('HabitCard', () => {
  it('renders the weekly window from the payload, never a literal seven', () => {
    const w = mountCard(habit());
    expect(w.text()).toContain('2 of 3 days done');
    expect(w.text()).not.toContain('of 7');
  });

  it('reassures an unchecked day instead of reading as broken', () => {
    expect(mountCard(habit()).text()).toContain('Keep it alive today');
  });

  it('uses clean-day wording for break habits', () => {
    const w = mountCard(habit({ type: 'break', stats: { ...habit().stats, lastRelapseDate: '2026-06-02' } }));
    expect(w.text()).toContain('Last slip yesterday');
    expect(w.find('.sr-only').text()).toBe('days clean');
  });

  it('pluralises one day correctly', () => {
    const w = mountCard(habit({ stats: { ...habit().stats, weeklyCompletedDays: 1, weeklyWindowDays: 1 } }));
    expect(w.text()).toContain('1 of 1 day done');
  });

  it('speaks Indonesian when the locale is id', () => {
    i18n.global.locale.value = 'id';
    const w = mountCard(habit({ type: 'break', stats: { ...habit().stats, lastRelapseDate: '2026-06-02' } }));
    expect(w.text()).toContain('2 dari 3 hari bersih');
    expect(w.text()).toContain('Terakhir kambuh kemarin');
    expect(w.get('button').attributes('aria-label')).toBe('Catat kambuh hari ini untuk Meditate');
  });

  it('shows the reminder time only when one is set', () => {
    expect(mountCard(habit()).find('.habit__reminder').exists()).toBe(false);
    expect(mountCard(habit({ reminderTime: '07:30' })).find('.habit__reminder').text()).toContain('07:30');
  });

  it("words a weekly habit in weeks and this week's tally", () => {
    const w = mountCard(habit({
      schedule: { kind: 'weekly', days: [], perWeek: 3 },
      stats: { ...habit().stats, streakUnit: 'weeks', currentStreak: 2, weeklyCompletedDays: 1, weeklyWindowDays: 3 },
    }));
    expect(w.text()).toContain('1 of 3 this week');
    expect(w.find('.sr-only').text()).toBe('week streak');
  });

  it('shows a calm day off instead of a pending check-in', () => {
    const w = mountCard(habit({
      schedule: { kind: 'weekdays', days: [0, 1, 2, 3, 4], perWeek: null },
      stats: { ...habit().stats, scheduledToday: false },
    }));
    expect(w.text()).toContain('Day off today');
    expect(w.classes()).toContain('is-off');
    // Still tappable: a check-in on a day off is recorded as an extra.
    expect(w.get('button').attributes('disabled')).toBeUndefined();
  });

  it("shows a measurable habit's progress and asks for an amount", async () => {
    const water = habit({
      name: 'Water', target: { amount: 2000, unit: 'ml' },
      todayLog: { id: 1, habitId: 1, date: '2026-06-03', status: 'partial', note: null, amount: 1250 },
    });
    const w = mountCard(water);
    expect(w.text()).toContain('1250 / 2000 ml today');
    // Partial is not done: the button offers + and is not pressed.
    expect(w.get('button').attributes('aria-pressed')).toBe('false');
    expect(w.get('button').classes()).toContain('is-partial');
    await w.get('button').trigger('click');
    expect(w.emitted('amount')).toHaveLength(1);
    expect(w.emitted('toggle')).toBeUndefined();
  });

  it('emits toggle and respects the disabled (offline) state', async () => {
    const w = mountCard(habit());
    await w.get('button').trigger('click');
    expect(w.emitted('toggle')).toHaveLength(1);

    const off = mountCard(habit(), true);
    expect(off.get('button').attributes('disabled')).toBeDefined();
  });
});
