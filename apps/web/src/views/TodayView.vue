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
import { useFormat } from '@/i18n/useFormat';
import { quickSteps } from '@/lib/habit';
import { useAuthStore } from '@/stores/auth';
import { useHabitsStore } from '@/stores/habits';

const auth = useAuthStore();
const store = useHabitsStore();
const today = useToday();
const online = useOnline();
const toast = useToast();
const form = useForm();
const { t, date, weekday, greeting } = useFormat();

const creating = ref(false);
const slipFor = ref<Habit | null>(null);
const slipNote = ref('');
const amountFor = ref<Habit | null>(null);
const amountValue = ref(0);

function openAmount(habit: Habit) {
  amountValue.value = habit.todayLog?.amount ?? 0;
  amountFor.value = habit;
}

/** Saves the day's total; the API takes the total, so a retry cannot double-count. */
async function saveAmount(total: number) {
  const habit = amountFor.value;
  if (!habit) return;
  amountFor.value = null;
  try {
    const result = await store.setAmount(habit, Math.max(0, Math.round(total)));
    if (result?.queued) toast.show(t('today.savedOffline'), 'info');
  } catch (e) {
    toast.show(messageOf(e), 'error');
  }
}

onMounted(() => void store.load());
// The day rolled over while the app sat in the background: rescore everything.
watch(today, () => void store.load(true));
watch(online, (isOnline) => isOnline && void store.load(true));

const building = computed(() => store.active.filter((h) => h.type === 'build'));
const breaking = computed(() => store.active.filter((h) => h.type === 'break'));
// Only habits due today count: a weekday habit's day off or a weekly
// target already met is neither done nor missed today.
const due = computed(() => store.dueToday.length);
const progress = computed(() => (due.value ? store.doneToday / due.value : 1));
const allDone = computed(() => due.value > 0 && store.doneToday === due.value);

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
    const result = await store.toggleToday(habit, note);
    if (result?.queued) {
      toast.show(t('today.savedOffline'), 'info');
    } else if (habit.type === 'build' && !wasMarked) {
      const current = store.habits.find((h) => h.id === habit.id);
      toast.show(t('today.doneToast', { name: habit.name, n: current?.stats.currentStreak ?? 1 }), 'success', {
        label: t('today.undo'),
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
    toast.show(t('today.slipToast'), 'info');
  }
}

async function createHabit(input: HabitInput) {
  const created = await form.submit(() => store.create(input));
  if (created) {
    creating.value = false;
    toast.show(t('today.added', { name: created.name }), 'success');
  }
}
</script>

<template>
  <section class="today">
    <header class="today__header">
      <div>
        <p class="muted small">{{ weekday(today) }}, {{ date(today) }}</p>
        <h1>{{ greeting() }}{{ auth.name ? `, ${auth.name}` : '' }}</h1>
      </div>
      <button type="button" class="btn btn--primary btn--icon" :aria-label="t('today.newHabit')" :disabled="!online" @click="creating = true">
        <AppIcon name="plus" />
      </button>
    </header>

    <div v-if="store.active.length" class="summary card">
      <ProgressRing :value="progress" :label="t('today.onTrackLabel', { done: store.doneToday, total: due })">
        <strong>{{ store.doneToday }}/{{ due }}</strong>
      </ProgressRing>
      <div>
        <h2>{{ !due ? t('today.restTitle') : allDone ? t('today.allDoneTitle') : t('today.onTrackTitle') }}</h2>
        <p class="muted small">
          {{ !due ? t('today.restBody') : allDone ? t('today.allDoneBody') : t('today.explainer') }}
        </p>
      </div>
    </div>

    <p v-if="store.error && !store.habits.length" class="alert" role="alert">{{ store.error }}</p>

    <div v-if="store.loading && !store.habits.length" class="stack">
      <div class="skeleton" /><div class="skeleton" />
    </div>

    <div v-else-if="!store.active.length" class="empty card">
      <span class="empty__art" aria-hidden="true">🌱</span>
      <h2>{{ t('today.emptyTitle') }}</h2>
      <p class="muted">{{ t('today.emptyBody') }}</p>
      <button type="button" class="btn btn--primary" :disabled="!online" @click="creating = true">
        <AppIcon name="plus" /> {{ t('today.addFirst') }}
      </button>
    </div>

    <template v-else>
      <section v-if="building.length" class="group" aria-labelledby="g-build">
        <h2 id="g-build" class="group__title"><span class="chip chip--build">{{ t('common.building') }}</span></h2>
        <HabitCard v-for="h in building" :key="h.id" :habit="h" :today="today"
          :busy="store.pending.has(h.id)" :unsynced="store.unsynced.has(h.id)" @toggle="toggle" @amount="openAmount" />
      </section>
      <section v-if="breaking.length" class="group" aria-labelledby="g-break">
        <h2 id="g-break" class="group__title"><span class="chip chip--break">{{ t('common.breaking') }}</span></h2>
        <HabitCard v-for="h in breaking" :key="h.id" :habit="h" :today="today"
          :busy="store.pending.has(h.id)" :unsynced="store.unsynced.has(h.id)" @toggle="toggle" @amount="openAmount" />
      </section>
    </template>

    <BottomSheet :open="creating" :title="t('today.newHabit')" @close="creating = false">
      <HabitForm :busy="form.busy.value" :errors="form.fieldErrors.value" @submit="createHabit" @cancel="creating = false" />
      <p v-if="form.formError.value" class="alert" role="alert">{{ form.formError.value }}</p>
    </BottomSheet>

    <BottomSheet :open="amountFor !== null" :title="amountFor?.name ?? ''" @close="amountFor = null">
      <form v-if="amountFor?.target" class="stack" @submit.prevent="saveAmount(amountValue)">
        <p class="muted">{{ t('today.amountGoal', { target: amountFor.target.amount, unit: amountFor.target.unit }) }}</p>
        <FormField id="amount-total" :label="t('today.amountTotal', { unit: amountFor.target.unit })">
          <input id="amount-total" v-model.number="amountValue" class="input" type="number" inputmode="numeric" min="0" step="1" />
        </FormField>
        <div class="row quick">
          <button v-for="s in quickSteps(amountFor.target.amount)" :key="s" type="button" class="chip" @click="amountValue += s">+{{ s }}</button>
          <button type="button" class="chip chip--build" @click="amountValue = Math.max(amountValue, amountFor.target.amount)">{{ t('today.amountFill') }}</button>
        </div>
        <div class="meter" role="img" :aria-label="t('habit.amountToday', { done: amountValue, target: amountFor.target.amount, unit: amountFor.target.unit })">
          <span class="meter__fill" :style="{ width: Math.min(100, (amountValue / amountFor.target.amount) * 100) + '%' }" />
        </div>
        <div class="row">
          <button v-if="amountFor.todayLog" type="button" class="btn btn--ghost" @click="saveAmount(0)">{{ t('today.amountClear') }}</button>
          <span class="spacer" />
          <button type="submit" class="btn btn--primary">{{ t('common.save') }}</button>
        </div>
      </form>
    </BottomSheet>

    <BottomSheet :open="slipFor !== null" :title="t('today.slipTitle')" @close="slipFor = null">
      <form class="stack" @submit.prevent="confirmSlip">
        <p class="muted">
          {{ t('today.slipBody', { name: slipFor?.name ?? '' }) }}
        </p>
        <FormField id="slip-note" :label="t('today.slipNote')" :hint="t('today.slipHint')">
          <textarea id="slip-note" v-model="slipNote" class="textarea" maxlength="300" />
        </FormField>
        <div class="row">
          <button type="button" class="btn" @click="slipFor = null">{{ t('common.cancel') }}</button>
          <span class="spacer" />
          <button type="submit" class="btn btn--danger">{{ t('today.slipConfirm') }}</button>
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
.quick { flex-wrap: wrap; }
.quick .chip { border: 0; cursor: pointer; padding: 6px var(--space-3); font-size: var(--text-sm); }
</style>
