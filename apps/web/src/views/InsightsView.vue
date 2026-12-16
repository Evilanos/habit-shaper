<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { messageOf } from '@/api/client';
import { insightsApi } from '@/api/endpoints';
import type { InsightDay, Insights } from '@/api/types';
import { useToday } from '@/composables/useToday';
import { useFormat } from '@/i18n/useFormat';

const RANGES = [7, 30, 90] as const;

const today = useToday();
const days = ref<(typeof RANGES)[number]>(30);
const data = ref<Insights | null>(null);
const loading = ref(false);
const error = ref<string | null>(null);
/** The bar being inspected; tap-friendly, so it works without hover on phones. */
const focused = ref<InsightDay | null>(null);
const showTable = ref(false);
const { t, days: dayCount, units, date, weekday, percent } = useFormat();

async function load() {
  loading.value = true;
  error.value = null;
  focused.value = null;
  try {
    data.value = await insightsApi.get(today.value, days.value);
  } catch (e) {
    error.value = messageOf(e);
  } finally {
    loading.value = false;
  }
}
watch([days, today], load, { immediate: true });

/** For CSS widths only; displayed numbers go through percent(). */
const pct = (r: number) => `${Math.round(r * 100)}%`;

// Chart geometry: one bar per day, thin with a 2px gap, rounded data-end.
const CHART_H = 120;
const chart = computed(() => {
  const list = data.value?.days ?? [];
  const width = 600;
  const gap = list.length > 60 ? 1 : 2;
  const barW = list.length ? (width - gap * (list.length - 1)) / list.length : 0;
  return {
    width,
    bars: list.map((d, i) => {
      const h = d.tracked ? Math.max(2, d.rate * CHART_H) : 0;
      return { day: d, x: i * (barW + gap), w: barW, h, y: CHART_H - h };
    }),
  };
});

const detail = computed(() => {
  const d = focused.value ?? data.value?.days.at(-1);
  if (!d) return '';
  const when = `${weekday(d.date)} ${date(d.date, today.value)}`;
  return d.tracked
    ? t('insights.dayDetail', { when, done: d.done, tracked: d.tracked, rate: percent(d.rate) })
    : t('insights.dayNoHabits', { when });
});

const sortedHabits = computed(() => [...(data.value?.habits ?? [])].sort((a, b) => b.rate - a.rate));
</script>

<template>
  <section class="insights">
    <header>
      <h1>{{ t('insights.title') }}</h1>
      <p class="muted small">{{ t('insights.subtitle', { days: dayCount(days) }) }}</p>
    </header>

    <div class="segmented" role="group" :aria-label="t('insights.range')">
      <button v-for="r in RANGES" :key="r" type="button" :aria-pressed="days === r" @click="days = r">{{ t('insights.rangeOption', { n: r }) }}</button>
    </div>

    <p v-if="error && !data" class="alert" role="alert">{{ error }}</p>
    <div v-if="loading && !data" class="skeleton" />

    <template v-else-if="data">
      <div v-if="!data.activeHabits" class="card empty">
        <p class="muted">{{ t('insights.empty') }}</p>
      </div>

      <template v-else>
        <div class="kpis">
          <div class="card kpi">
            <span class="kpi__value">{{ percent(data.overallRate) }}</span>
            <span class="kpi__label">{{ t('insights.onTrack') }}</span>
          </div>
          <div class="card kpi">
            <span class="kpi__value">{{ data.perfectDays }}</span>
            <span class="kpi__label">{{ t('insights.perfect') }}</span>
          </div>
          <div class="card kpi">
            <span class="kpi__value">{{ data.bestStreak }}</span>
            <span class="kpi__label">{{ t('insights.bestRun') }}{{ data.bestStreakFor ? ` · ${data.bestStreakFor}` : '' }}</span>
          </div>
        </div>

        <section class="card stack" aria-labelledby="daily-title">
          <div class="row">
            <h2 id="daily-title">{{ t('insights.daily') }}</h2>
            <span class="spacer" />
            <button type="button" class="btn btn--ghost small" @click="showTable = !showTable">
              {{ showTable ? t('insights.showChart') : t('insights.showTable') }}
            </button>
          </div>
          <p class="small muted" aria-live="polite">{{ detail }}</p>

          <svg v-if="!showTable" class="chart" :viewBox="`0 -4 ${chart.width} ${CHART_H + 8}`" preserveAspectRatio="none"
            role="img" :aria-label="t('insights.chartLabel', { from: date(data.from), to: date(data.to) })">
            <line v-for="g in [0, 0.5, 1]" :key="g" x1="0" :x2="chart.width" :y1="CHART_H - g * CHART_H" :y2="CHART_H - g * CHART_H" class="chart__grid" />
            <g v-for="b in chart.bars" :key="b.day.date">
              <!-- Hit target is the full column, larger than the bar itself. -->
              <rect :x="b.x" y="0" :width="b.w" :height="CHART_H" fill="transparent"
                @mouseenter="focused = b.day" @click="focused = b.day" />
              <rect :x="b.x" :y="b.y" :width="b.w" :height="b.h" :rx="Math.min(4, b.w / 2)"
                class="chart__bar" :class="{ 'is-focused': focused?.date === b.day.date }" pointer-events="none" />
            </g>
          </svg>
          <div v-if="!showTable" class="axis small muted">
            <span>{{ date(data.from, data.to) }}</span><span>{{ t('insights.axisNote') }}</span><span>{{ t('insights.axisToday') }}</span>
          </div>

          <div v-else class="table-wrap">
            <table>
              <thead><tr><th scope="col">{{ t('insights.colDay') }}</th><th scope="col">{{ t('insights.colOnTrack') }}</th><th scope="col">{{ t('insights.colRate') }}</th></tr></thead>
              <tbody>
                <tr v-for="d in [...data.days].reverse()" :key="d.date">
                  <td>{{ weekday(d.date) }} {{ date(d.date, data.to) }}</td>
                  <td>{{ d.done }} / {{ d.tracked }}</td>
                  <td>{{ d.tracked ? percent(d.rate) : '—' }}</td>
                </tr>
              </tbody>
            </table>
          </div>
        </section>

        <section class="card stack" aria-labelledby="per-habit">
          <h2 id="per-habit">{{ t('insights.byHabit') }}</h2>
          <ul class="habits">
            <li v-for="h in sortedHabits" :key="h.habitId">
              <RouterLink :to="{ name: 'habit', params: { id: h.habitId } }" class="habits__row">
                <span class="habits__icon" :style="{ background: `color-mix(in srgb, ${h.color ?? 'var(--brand)'} 18%, transparent)` }" aria-hidden="true">
                  {{ h.icon || (h.type === 'build' ? '🌱' : '✋') }}
                </span>
                <span class="habits__main">
                  <span class="row"><strong>{{ h.name }}</strong><span class="spacer" /><span>{{ percent(h.rate) }}</span></span>
                  <span class="meter"><span class="meter__fill" :style="{ width: pct(h.rate) }" /></span>
                  <span class="small muted">
                    {{ t('insights.habitLine', {
                      done: h.doneDays, days: units(h.trackedDays, h.unit),
                      verb: h.type === 'build' ? t('detail.done') : t('detail.clean'),
                      streak: h.currentStreak, best: h.longestStreak,
                    }) }}
                  </span>
                </span>
              </RouterLink>
            </li>
          </ul>
        </section>
      </template>
    </template>
  </section>
</template>

<style scoped>
.insights { display: grid; gap: var(--space-4); }
.kpis { display: grid; grid-template-columns: repeat(3, 1fr); gap: var(--space-2); }
.kpi { display: grid; gap: 2px; padding: var(--space-3); }
.kpi__value { font-size: var(--text-xl); font-weight: 800; }
.kpi__label { font-size: var(--text-xs); color: var(--text-muted); overflow: hidden; text-overflow: ellipsis; }
.chart { width: 100%; height: 140px; display: block; }
.chart__grid { stroke: var(--border); stroke-width: 1; vector-effect: non-scaling-stroke; }
.chart__bar { fill: var(--brand); opacity: 0.85; }
.chart__bar.is-focused { opacity: 1; fill: var(--text); }
.axis { display: flex; justify-content: space-between; }
.table-wrap { max-height: 320px; overflow: auto; }
table { width: 100%; border-collapse: collapse; font-size: var(--text-sm); }
th, td { text-align: left; padding: var(--space-2); border-bottom: 1px solid var(--border); }
.habits { list-style: none; margin: 0; padding: 0; display: grid; gap: var(--space-3); }
.habits__row { display: flex; gap: var(--space-3); align-items: center; color: inherit; text-decoration: none; }
.habits__icon { flex: none; display: grid; place-items: center; width: 40px; height: 40px; border-radius: 12px; font-size: 20px; }
.habits__main { flex: 1; display: grid; gap: 4px; min-width: 0; }
.empty { text-align: center; padding: var(--space-6); }
</style>
