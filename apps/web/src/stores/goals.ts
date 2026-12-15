import { defineStore } from 'pinia';
import { computed, ref } from 'vue';
import { goalsApi } from '@/api/endpoints';
import type { Goal, GoalInput, GoalPatch } from '@/api/types';
import { currentDay } from '@/composables/useToday';

export const useGoalsStore = defineStore('goals', () => {
  const goals = ref<Goal[]>([]);
  const loading = ref(false);
  const error = ref<string | null>(null);

  const byStatus = computed(() => ({
    active: goals.value.filter((g) => g.status === 'active'),
    achieved: goals.value.filter((g) => g.status === 'achieved'),
    abandoned: goals.value.filter((g) => g.status === 'abandoned'),
  }));

  /** Progress is derived from live streaks, so goals are always refetched rather than patched locally. */
  async function load() {
    loading.value = true;
    error.value = null;
    try {
      goals.value = await goalsApi.list(currentDay());
    } catch (e) {
      error.value = e instanceof Error ? e.message : String(e);
    } finally {
      loading.value = false;
    }
  }

  async function create(input: GoalInput) {
    const goal = await goalsApi.create(input, currentDay());
    goals.value.unshift(goal);
    return goal;
  }

  async function update(id: number, patch: GoalPatch) {
    const goal = await goalsApi.update(id, patch, currentDay());
    const i = goals.value.findIndex((g) => g.id === id);
    if (i >= 0) goals.value[i] = goal;
    return goal;
  }

  async function remove(id: number) {
    await goalsApi.remove(id);
    goals.value = goals.value.filter((g) => g.id !== id);
  }

  function reset() {
    goals.value = [];
  }

  return { goals, byStatus, loading, error, load, create, update, remove, reset };
});
