<script setup lang="ts">
import RingGauge from './RingGauge.vue'
import { usageTone } from '../composables/format'

// A ring with a caption and a detail line underneath; the unit of the
// CPU / memory / disk rows on the VM and container cards.
const props = withDefaults(
  defineProps<{ percent: number; label: string; detail?: string; size?: number; color?: string; center?: string }>(),
  { size: 60, detail: undefined, color: undefined, center: undefined },
)
const p = () => Math.max(0, Math.min(100, props.percent))
</script>

<template>
  <div class="gs">
    <RingGauge :percent="p()" :tone="usageTone(p())" :color="color" :size="size" :stroke="size < 56 ? 5 : 6" :label="label">
      <template v-if="center">{{ center }}</template>
    </RingGauge>
    <span class="gs__label">{{ label }}</span>
    <span v-if="detail" class="gs__detail">{{ detail }}</span>
  </div>
</template>

<style scoped>
.gs {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 0.15rem;
  min-width: 0;
  text-align: center;
}
.gs__label {
  font-size: 0.7rem;
  text-transform: uppercase;
  letter-spacing: 0.05em;
  color: var(--text-dim);
}
.gs__detail {
  font-size: 0.72rem;
  color: var(--text-dim);
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
}
</style>
