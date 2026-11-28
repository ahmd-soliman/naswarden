<script setup lang="ts">
import GaugeStat from './GaugeStat.vue'
import { computed } from 'vue'
import type { Container } from '../composables/usePoolSocket'
import { memberBadge } from '../composables/useStacks'

const props = defineProps<{ container: Container; active?: boolean }>()
defineEmits<{ select: [] }>()

const isRunning = computed(() => props.container.state === 'running')
const badge = computed(() => memberBadge(props.container))

const memPercent = computed(() => {
  if (!isRunning.value || props.container.mem_limit === 0) return 0
  return Math.round((props.container.mem_used / props.container.mem_limit) * 100)
})

function formatBytes(bytes: number): string {
  const units = ['B', 'KB', 'MB', 'GB', 'TB']
  let value = bytes
  let unitIndex = 0
  while (value >= 1024 && unitIndex < units.length - 1) {
    value /= 1024
    unitIndex++
  }
  return `${value.toFixed(1)} ${units[unitIndex]}`
}
</script>

<template>
  <div
    class="container-card card--clickable"
    :class="{ 'container-card--stopped': !isRunning, 'card--open': active }"
    tabindex="0"
    role="button"
    :aria-expanded="!!active"
    @click="$emit('select')"
    @keydown.enter.prevent="$emit('select')"
    @keydown.space.prevent="$emit('select')"
  >
    <div class="container-card__header">
      <span class="container-card__name" :title="container.name">{{ container.name }}</span>
      <span class="badge" :class="badge.cls">
        {{ badge.label }}
      </span>
    </div>

    <div class="container-card__image" :title="container.image">{{ container.image }}</div>

    <template v-if="isRunning">
      <div class="container-card__gauges">
        <GaugeStat label="CPU" :percent="container.cpu_percent" :detail="`${container.cpu_percent.toFixed(1)}%`" />
        <GaugeStat label="Memory" :percent="memPercent" :detail="`${formatBytes(container.mem_used)} / ${formatBytes(container.mem_limit)}`" />
      </div>
    </template>
    <div v-else class="container-card__status">{{ container.status }}</div>
  </div>
</template>

<style scoped>
.container-card {
  background: var(--card-bg);
  border: 1px solid var(--border);
  --accent: var(--container);
  border-radius: 10px;
  padding: 0.75rem 1rem;
  display: flex;
  flex-direction: column;
  gap: 0.4rem;
}

/* Muted, not faded: opacity would drag the badge and status text below 4.5:1 */
.container-card--stopped .container-card__name {
  color: var(--text-dim);
}

.container-card__header {
  display: flex;
  flex-wrap: wrap; /* a long badge drops below the name instead of squeezing it mid-word */
  align-items: center;
  justify-content: space-between;
  gap: 0.4rem 0.75rem;
}

.container-card__name {
  font-size: 0.9rem;
  font-weight: 600;
  font-family: ui-monospace, monospace;
  overflow-wrap: anywhere;
  min-width: 0;
}

.container-card__image {
  font-size: 0.8rem;
  color: var(--text-dim);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.badge {
  font-size: 0.8rem;
  font-weight: 600;
  padding: 0.15rem 0.55rem;
  border-radius: 999px;
  flex-shrink: 0;
  text-transform: uppercase;
}

.container-card__stat {
  display: flex;
  justify-content: space-between;
  align-items: center;
  font-size: 0.8rem;
  color: var(--text-dim);
}

.container-card__stat-label {
  display: flex;
  align-items: center;
}

.metric-glyph {
  width: 14px;
  height: 14px;
  color: var(--text-dim);
  flex-shrink: 0;
  margin-right: 0.3rem;
}

.bar {
  height: 6px;
  background: var(--border);
  border-radius: 999px;
  overflow: hidden;
}

.bar__fill {
  height: 100%;
  border-radius: 999px;
  transition: width 0.4s ease;
}

.container-card__status {
  font-size: 0.8rem;
  color: var(--text-dim);
}

@media (prefers-reduced-motion: reduce) {
  .bar__fill {
    transition: none;
  }
}
.container-card__gauges {
  display: flex;
  justify-content: space-around;
  gap: 0.5rem;
  padding: 0.25rem 0;
}
</style>
