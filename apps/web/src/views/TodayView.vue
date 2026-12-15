<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue';
import type { Habit, HabitInput } from '@/api/types';
import { messageOf } from '@/api/client';
import AppIcon from '@/components/AppIcon.vue';
import BottomSheet from '@/components/BottomSheet.vue';
import HabitCard from '@/components/HabitCard.vue';
import HabitForm from '@/components/HabitForm.vue';
import ProgressRing from '@/components/ProgressRing.vue';
import FormField from '@/components/FormField.vue';
import { useForm } from '@/composables/useForm';
import { useOnline } from '@/composables/useOnline';
import { useToast } from '@/composables/useToast';
import { useToday } from '@/composables/useToday';
import { greeting, shortDate, weekdayLabel } from '@/lib/dates';
import { useAuthStore } from '@/stores/auth';
import { useHabitsStore } from '@/stores/habits';

const auth = useAuthStore();
const store = useHabitsStore();
const today = useToday();
const online = useOnline();
const toast = useToast();
const form = useForm();

const creating = ref(false);
const slipFor = ref<Habit | null>(null);
const slipNote = ref('');

onMounted(() => void store.load());
// The day rolled over while the app sat in the background: rescore everything.
watch(today, () => void store.load(true));
watch(online, (isOnline) => isOnline && void store.load(true));

const building = computed(() => store.active.filter((h) => h.type === 'build'));
const breaking = computed(() => store.active.filter((h) => h.type === 'break'));
const progress = computed(() => (store.active.length ? store.doneToday / store.active.length : 0));
const allDone = computed(() => store.active.length > 0 && store.doneToday === store.active.length);

async function toggle(habit: Habit) {
  // Logging a slip deserves a beat of intent and an optional note; undoing
  // one, or checking off a build habit, is a single tap.
  if (habit.type === 'break' && !habit.todayLog) {
    slipNote.value = '';
    slipFor.value = habit;
    return;
  }
  await runToggle(habit);
}

async function runToggle(habit: Habit, note?: string): Promise<boolean> {
  const wasMarked = habit.todayLog !== null;
  try {
    await store.toggleToday(habit, note);
    if (habit.type === 'build' && !wasMarked) {
      const current = store.habits.find((h) => h.id === habit.id);
      toast.show(`${habit.name} done — ${current?.stats.currentStreak ?? 1} day streak`, 'success', {
        label: 'Undo',
        run: () => void store.toggleToday(current ?? habit),
      });
    }
    return true;
  } catch (e) {
    toast.show(messageOf(e), 'error');
    return false;
  }
}

async function confirmSlip() {
  const habit = slipFor.value;
  if (!habit) return;
  slipFor.value = null;
  if (await runToggle(habit, slipNote.value.trim() || undefined)) {
    toast.show('Logged. Streaks restart — the habit doesn’t.', 'info');
  }
}

async function createHabit(input: HabitInput) {
  const created = await form.submit(() => store.create(input));
  if (created) {
    creating.value = false;
    toast.show(`${created.name} added`, 'success');
  }
}
</script>

<template>
  <section class="today">
    <header class="today__header">
      <div>
        <p class="muted small">{{ weekdayLabel(today) }}, {{ shortDate(today) }}</p>
        <h1>{{ greeting() }}{{ auth.name ? `, ${auth.name}` : '' }}</h1>
      </div>
      <button type="button" class="btn btn--primary btn--icon" aria-label="New habit" :disabled="!online" @click="creating = true">
        <AppIcon name="plus" />
      </button>
    </header>

    <div v-if="store.active.length" class="summary card">
      <ProgressRing :value="progress" :label="`${store.doneToday} of ${store.active.length} on track today`">
        <strong>{{ store.doneToday }}/{{ store.active.length }}</strong>
      </ProgressRing>
      <div>
        <h2>{{ allDone ? 'Every habit on track' : 'On track today' }}</h2>
        <p class="muted small">
          {{ allDone ? 'That is a perfect day. See you tomorrow.' : 'Build habits count once checked; break habits count while you stay clean.' }}
        </p>
      </div>
    </div>

    <p v-if="store.error && !store.habits.length" class="alert" role="alert">{{ store.error }}</p>

    <div v-if="store.loading && !store.habits.length" class="stack">
      <div class="skeleton" /><div class="skeleton" />
    </div>

    <div v-else-if="!store.active.length" class="empty card">
      <span class="empty__art" aria-hidden="true">🌱</span>
      <h2>Start with one small habit</h2>
      <p class="muted">Something to build — or something to break. You can add more any time.</p>
      <button type="button" class="btn btn--primary" :disabled="!online" @click="creating = true">
        <AppIcon name="plus" /> Add your first habit
      </button>
    </div>

    <template v-else>
      <section v-if="building.length" class="group" aria-labelledby="g-build">
        <h2 id="g-build" class="group__title"><span class="chip chip--build">Building</span></h2>
        <HabitCard v-for="h in building" :key="h.id" :habit="h" :today="today"
          :busy="store.pending.has(h.id)" :disabled="!online" @toggle="toggle" />
      </section>
      <section v-if="breaking.length" class="group" aria-labelledby="g-break">
        <h2 id="g-break" class="group__title"><span class="chip chip--break">Breaking</span></h2>
        <HabitCard v-for="h in breaking" :key="h.id" :habit="h" :today="today"
          :busy="store.pending.has(h.id)" :disabled="!online" @toggle="toggle" />
      </section>
    </template>

    <BottomSheet :open="creating" title="New habit" @close="creating = false">
      <HabitForm :busy="form.busy.value" :errors="form.fieldErrors.value" @submit="createHabit" @cancel="creating = false" />
      <p v-if="form.formError.value" class="alert" role="alert">{{ form.formError.value }}</p>
    </BottomSheet>

    <BottomSheet :open="slipFor !== null" title="Log a slip" @close="slipFor = null">
      <form class="stack" @submit.prevent="confirmSlip">
        <p class="muted">
          This resets the clean streak for <strong>{{ slipFor?.name }}</strong>. Your best run stays on record.
        </p>
        <FormField id="slip-note" label="What happened? (optional)" hint="Spotting triggers is how slips get rarer.">
          <textarea id="slip-note" v-model="slipNote" class="textarea" maxlength="300" />
        </FormField>
        <div class="row">
          <button type="button" class="btn" @click="slipFor = null">Cancel</button>
          <span class="spacer" />
          <button type="submit" class="btn btn--danger">Log slip</button>
        </div>
      </form>
    </BottomSheet>
  </section>
</template>

<style scoped>
.today { display: grid; gap: var(--space-5); }
.today__header { display: flex; align-items: flex-end; justify-content: space-between; gap: var(--space-3); }
.summary { display: flex; align-items: center; gap: var(--space-4); }
.group { display: grid; gap: var(--space-3); }
.group__title { font-size: var(--text-sm); }
.empty { display: grid; justify-items: center; gap: var(--space-3); text-align: center; padding: var(--space-6) var(--space-4); }
.empty__art { font-size: 48px; }
</style>
