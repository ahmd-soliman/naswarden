<script setup lang="ts">
import { computed } from 'vue'

// Circular usage gauge. `tone` picks a status colour (same palette as the old
// bars); `color` overrides it with any CSS colour (used for temperatures).
const props = withDefaults(
  defineProps<{
    percent: number
    tone?: 'green' | 'yellow' | 'red'
    color?: string
    size?: number
    stroke?: number
    label?: string
  }>(),
  { tone: 'green', color: undefined, label: undefined, size: 66, stroke: 7 },
)

const r = computed(() => (props.size - props.stroke) / 2)
const circ = computed(() => 2 * Math.PI * r.value)
const clamped = computed(() => Math.max(0, Math.min(100, props.percent || 0)))
const offset = computed(() => circ.value * (1 - clamped.value / 100))
// "100%" is one glyph wider than the rest; shrink it so it clears the stroke.
const fontSize = computed(() => Math.max(10, props.size * (Math.round(clamped.value) >= 100 ? 0.2 : 0.26)))
const color_ = computed(() => props.color ?? `var(--${{ green: 'ok', yellow: 'warn', red: 'crit' }[props.tone]})`)
</script>

<template>
  <span class="ring" :style="{ width: size + 'px', height: size + 'px' }" role="img" :aria-label="`${label ?? 'Usage'} ${Math.round(clamped)}%`">
    <svg :viewBox="`0 0 ${size} ${size}`" aria-hidden="true">
      <circle class="ring__track" :cx="size / 2" :cy="size / 2" :r="r" :stroke-width="stroke" fill="none" />
      <circle
        class="ring__fill"
        :cx="size / 2"
        :cy="size / 2"
        :r="r"
        :stroke-width="stroke"
        :stroke="color_"
        fill="none"
        stroke-linecap="round"
        :stroke-dasharray="circ"
        :stroke-dashoffset="offset"
        :transform="`rotate(-90 ${size / 2} ${size / 2})`"
      />
    </svg>
    <span class="ring__text" :style="{ fontSize: fontSize + 'px' }" aria-hidden="true"><slot>{{ Math.round(clamped) }}%</slot></span>
  </span>
</template>

<style scoped>
.ring {
  position: relative;
  display: inline-flex;
  flex-shrink: 0;
  align-items: center;
  justify-content: center;
}
.ring svg {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
}
.ring__track {
  stroke: rgb(var(--tint-rgb) / 0.12);
}
.ring__fill {
  transition: stroke-dashoffset 0.4s ease, stroke 0.4s ease;
}
.ring__text {
  position: relative;
  font-weight: 700;
  font-variant-numeric: tabular-nums;
}
@media (prefers-reduced-motion: reduce) {
  .ring__fill {
    transition: none;
  }
}
</style>
