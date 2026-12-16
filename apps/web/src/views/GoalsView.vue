<script setup lang="ts">
import { computed, onMounted, ref } from 'vue';
import { useI18n } from 'vue-i18n';
import { messageOf } from '@/api/client';
import type { Goal, GoalInput } from '@/api/types';
import AppIcon from '@/components/AppIcon.vue';
import BottomSheet from '@/components/BottomSheet.vue';
import GoalCard from '@/components/GoalCard.vue';
import GoalForm from '@/components/GoalForm.vue';
import { useForm } from '@/composables/useForm';
import { useOnline } from '@/composables/useOnline';
import { useToast } from '@/composables/useToast';
import { useToday } from '@/composables/useToday';
import { useGoalsStore } from '@/stores/goals';
import { useHabitsStore } from '@/stores/habits';

type Tab = 'active' | 'achieved' | 'abandoned';

const goals = useGoalsStore();
const habits = useHabitsStore();
const today = useToday();
const online = useOnline();
const toast = useToast();
const form = useForm();
const { t } = useI18n();

const tab = ref<Tab>('active');
const sheet = ref<{ mode: 'create' } | { mode: 'edit'; goal: Goal } | null>(null);
const deleting = ref<Goal | null>(null);

onMounted(() => {
  void goals.load();
  void habits.load();
});

const shown = computed(() => goals.byStatus[tab.value]);
const tabs = computed(() => [
  { id: 'active' as const, label: t('goals.active'), count: goals.byStatus.active.length },
  { id: 'achieved' as const, label: t('goals.achieved'), count: goals.byStatus.achieved.length },
  { id: 'abandoned' as const, label: t('goals.abandoned'), count: goals.byStatus.abandoned.length },
]);

async function submit(input: GoalInput) {
  const current = sheet.value;
  if (!current) return;
  const result = await form.submit(() =>
    current.mode === 'create'
      ? goals.create(input)
      : goals.update(current.goal.id, {
          title: input.title,
          description: input.description,
          targetDays: input.targetDays,
          targetDate: input.targetDate,
        }),
  );
  if (result) {
    sheet.value = null;
    toast.show(current.mode === 'create' ? t('goals.added') : t('goals.saved'), 'success');
    if (result.status === 'achieved') tab.value = 'achieved';
  }
}

async function setStatus(goal: Goal, status: 'active' | 'abandoned') {
  try {
    await goals.update(goal.id, { status });
  } catch (e) {
    toast.show(messageOf(e), 'error');
  }
}

async function confirmDelete() {
  const goal = deleting.value;
  deleting.value = null;
  if (!goal) return;
  try {
    await goals.remove(goal.id);
    toast.show(t('goals.deleted'));
  } catch (e) {
    toast.show(messageOf(e), 'error');
  }
}
</script>

<template>
  <section class="goals">
    <header class="row">
      <div>
        <h1>{{ t('goals.title') }}</h1>
        <p class="muted small">{{ t('goals.subtitle') }}</p>
      </div>
      <span class="spacer" />
      <button type="button" class="btn btn--primary btn--icon" :aria-label="t('goals.newGoal')"
        :disabled="!online || !habits.active.length" @click="sheet = { mode: 'create' }">
        <AppIcon name="plus" />
      </button>
    </header>

    <div class="segmented" role="group" :aria-label="t('goals.filter')">
      <button v-for="t in tabs" :key="t.id" type="button" :aria-pressed="tab === t.id" @click="tab = t.id">
        {{ t.label }}<span v-if="t.count"> · {{ t.count }}</span>
      </button>
    </div>

    <p v-if="goals.error && !goals.goals.length" class="alert" role="alert">{{ goals.error }}</p>
    <div v-if="goals.loading && !goals.goals.length" class="skeleton" />

    <div v-else-if="!shown.length" class="empty card">
      <span aria-hidden="true" class="empty__art">{{ tab === 'achieved' ? '🏆' : '🎯' }}</span>
      <template v-if="tab === 'active'">
        <h2>{{ t('goals.noActive') }}</h2>
        <p v-if="habits.active.length" class="muted">{{ t('goals.noActiveBody') }}</p>
        <p v-else class="muted">{{ t('goals.needHabit') }}</p>
        <button v-if="habits.active.length" type="button" class="btn btn--primary" :disabled="!online" @click="sheet = { mode: 'create' }">
          {{ t('goals.setGoal') }}
        </button>
      </template>
      <p v-else class="muted">{{ tab === 'achieved' ? t('goals.emptyAchieved') : t('goals.emptyAbandoned') }}</p>
    </div>

    <div v-else class="stack">
      <GoalCard v-for="g in shown" :key="g.id" :goal="g" :today="today" :disabled="!online"
        @edit="sheet = { mode: 'edit', goal: $event }"
        @abandon="setStatus($event, 'abandoned')"
        @reopen="setStatus($event, 'active')"
        @remove="deleting = $event" />
    </div>

    <BottomSheet :open="sheet !== null" :title="sheet?.mode === 'edit' ? t('goals.editGoal') : t('goals.newGoal')" @close="sheet = null">
      <GoalForm
        :goal="sheet?.mode === 'edit' ? sheet.goal : undefined"
        :habits="habits.active"
        :busy="form.busy.value"
        :errors="form.fieldErrors.value"
        @submit="submit"
        @cancel="sheet = null"
      />
      <p v-if="form.formError.value" class="alert" role="alert">{{ form.formError.value }}</p>
    </BottomSheet>

    <BottomSheet :open="deleting !== null" :title="t('goals.deleteTitle')" @close="deleting = null">
      <div class="stack">
        <p class="muted">{{ t('goals.deleteBody', { title: deleting?.title ?? '' }) }}</p>
        <div class="row">
          <button type="button" class="btn" @click="deleting = null">{{ t('common.cancel') }}</button>
          <span class="spacer" />
          <button type="button" class="btn btn--danger" @click="confirmDelete">{{ t('common.delete') }}</button>
        </div>
      </div>
    </BottomSheet>
  </section>
</template>

<style scoped>
.goals { display: grid; gap: var(--space-4); }
.empty { display: grid; justify-items: center; gap: var(--space-3); text-align: center; padding: var(--space-6) var(--space-4); }
.empty__art { font-size: 44px; }
</style>
