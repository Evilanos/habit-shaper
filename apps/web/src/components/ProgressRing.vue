<script setup lang="ts">
import { computed } from 'vue';

const props = withDefaults(defineProps<{ value: number; size?: number; stroke?: number; label: string }>(), {
  size: 76,
  stroke: 8,
});

const r = computed(() => (props.size - props.stroke) / 2);
const circumference = computed(() => 2 * Math.PI * r.value);
const offset = computed(() => circumference.value * (1 - Math.max(0, Math.min(1, props.value))));
</script>

<template>
  <div class="ring" role="img" :aria-label="label" :style="{ width: `${size}px`, height: `${size}px` }">
    <svg :width="size" :height="size" :viewBox="`0 0 ${size} ${size}`">
      <circle :cx="size / 2" :cy="size / 2" :r="r" fill="none" stroke="var(--surface-muted)" :stroke-width="stroke" />
      <circle
        :cx="size / 2" :cy="size / 2" :r="r" fill="none" stroke="var(--brand)" :stroke-width="stroke"
        stroke-linecap="round" :stroke-dasharray="circumference" :stroke-dashoffset="offset"
        :transform="`rotate(-90 ${size / 2} ${size / 2})`" class="ring__value"
      />
    </svg>
    <div class="ring__center"><slot /></div>
  </div>
</template>

<style scoped>
.ring { position: relative; flex: none; }
.ring__value { transition: stroke-dashoffset 0.5s ease; }
.ring__center { position: absolute; inset: 0; display: grid; place-items: center; text-align: center; }
</style>
