import { describe, expect, it } from 'vitest';
import { mount, RouterLinkStub } from '@vue/test-utils';
import HabitCard from '@/components/HabitCard.vue';
import type { Habit } from '@/api/types';

function habit(over: Partial<Habit> = {}): Habit {
  return {
    id: 1, name: 'Meditate', type: 'build', description: null, color: null, icon: null,
    createdOn: '2026-06-01', archivedAt: null, createdAt: '2026-06-01T00:00:00Z', todayLog: null,
    stats: {
      currentStreak: 3, longestStreak: 5, weeklyCompletedDays: 2, weeklyMissedDays: 1,
      weeklyCompletionRate: 0.6667, weeklyWindowDays: 3, lastRelapseDate: null,
    },
    ...over,
  };
}

const mountCard = (h: Habit, disabled = false) =>
  mount(HabitCard, {
    props: { habit: h, today: '2026-06-03', busy: false, disabled },
    global: { stubs: { RouterLink: RouterLinkStub } },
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
    expect(w.text()).toContain('days clean');
    expect(w.text()).toContain('Last slip yesterday');
  });

  it('emits toggle and respects the disabled (offline) state', async () => {
    const w = mountCard(habit());
    await w.get('button').trigger('click');
    expect(w.emitted('toggle')).toHaveLength(1);

    const off = mountCard(habit(), true);
    expect(off.get('button').attributes('disabled')).toBeDefined();
  });
});
