<script setup lang="ts">
import { computed } from 'vue'
import type { Disk } from '../composables/usePoolSocket'
import RingGauge from './RingGauge.vue'
import { tempColor, tempPercent } from '../composables/format'
import { tempRangeLabel } from '../composables/useDisks'

const props = defineProps<{ disk: Disk }>()

const label = computed(() => tempRangeLabel(props.disk))
const hasRange = computed(() => props.disk.temp_7d_min !== undefined && props.disk.temp_7d_max !== undefined)
</script>

<template>
  <span class="temp" role="img" :aria-label="label" :title="label">
    <template v-if="disk.temp_c !== undefined">
      <RingGauge :percent="tempPercent(disk.temp_c)" :color="tempColor(disk.temp_c)" :size="40" :stroke="4" label="Temperature" aria-hidden="true">{{ Math.round(disk.temp_c) }}&deg;</RingGauge>
      <template v-if="hasRange">
        <span class="temp__range" aria-hidden="true">{{ Math.round(disk.temp_7d_min!) }}&ndash;{{ Math.round(disk.temp_7d_max!) }}&deg;</span>
      </template>
    </template>
    <span v-else class="temp__none" aria-hidden="true">&mdash; {{ disk.standby ? 'standby' : '' }}</span>
  </span>
</template>

<style scoped>
.temp {
  display: inline-flex;
  align-items: center;
  gap: 0.5rem;
}
.temp__range,
.temp__none {
  color: var(--text-dim);
  font-variant-numeric: tabular-nums;
}
</style>
