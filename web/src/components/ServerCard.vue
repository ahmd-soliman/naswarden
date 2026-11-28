<script setup lang="ts">
import GaugeStat from './GaugeStat.vue'
import { computed } from 'vue'
import type { ServerInfo } from '../composables/usePoolSocket'
import { formatBitrate, tempColor as tempRingColor, tempPercent } from '../composables/format'
import { appsUpdateText, updateBadge } from '../composables/updateInfo'

const props = defineProps<{ server: ServerInfo; active?: boolean }>()
defineEmits<{ select: [] }>()

const memPercent = computed(() => {
  if (props.server.mem_total === 0) return 0
  return Math.round((props.server.mem_used / props.server.mem_total) * 100)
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

function formatUptime(seconds: number): string {
  const days = Math.floor(seconds / 86400)
  const hours = Math.floor((seconds % 86400) / 3600)
  if (days > 0) return `${days}d ${hours}h`
  const minutes = Math.floor((seconds % 3600) / 60)
  return `${hours}h ${minutes}m`
}
</script>

<template>
  <div
    class="server-card card--clickable"
    :class="{ 'card--open': active }"
    tabindex="0"
    role="button"
    :aria-expanded="!!active"
    @click="$emit('select')"
    @keydown.enter.prevent="$emit('select')"
    @keydown.space.prevent="$emit('select')"
  >
    <div class="server-card__row">
      <div class="server-card__info">
        <div class="server-card__stat">
          <span class="server-card__label">Host</span>
          <span class="server-card__value">{{ server.hostname }}</span>
        </div>
        <div class="server-card__stat">
          <span class="server-card__label">Version</span>
          <span class="server-card__value">
            {{ server.version }}
            <span v-if="updateBadge(server.update)" class="update-pill update-pill--new">
              <svg class="update-pill__icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true">
                <circle cx="12" cy="12" r="10" />
                <path d="M12 16V8M8.5 11.5 12 8l3.5 3.5" />
              </svg>
              {{ updateBadge(server.update) }}
            </span>
            <span v-else-if="appsUpdateText(server.update)" class="update-pill update-pill--apps">{{ appsUpdateText(server.update) }}</span>
          </span>
        </div>
        <div class="server-card__stat">
          <span class="server-card__label">Uptime</span>
          <span class="server-card__value">{{ formatUptime(server.uptime_seconds) }}</span>
        </div>
        <div v-if="server.net_rx_kbps !== undefined && server.net_tx_kbps !== undefined" class="server-card__stat">
          <span class="server-card__label">
            <svg class="metric-glyph" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M5 12h14M12 5l7 7-7 7" transform="rotate(0 12 12)"/></svg>
            Network
          </span>
          <span
            class="server-card__value"
            :aria-label="`Network: ${formatBitrate(server.net_rx_kbps)} received, ${formatBitrate(server.net_tx_kbps)} sent`"
          >
            <span class="server-card__net" aria-hidden="true">
              <span>&darr; {{ formatBitrate(server.net_rx_kbps) }}</span>
              <span>&uarr; {{ formatBitrate(server.net_tx_kbps) }}</span>
            </span>
          </span>
        </div>
        <div class="server-card__stat">
          <span class="server-card__label">System pressure (1/5/15m)</span>
          <span class="server-card__value server-card__value--nowrap">
            {{ server.load_percent_1.toFixed(0) }}% / {{ server.load_percent_5.toFixed(0) }}% / {{ server.load_percent_15.toFixed(0) }}%
          </span>
        </div>
      </div>

      <div class="server-card__gauges">
        <GaugeStat label="CPU" :percent="server.cpu_percent" :size="64" />
        <GaugeStat
          label="Temp"
          :percent="tempPercent(server.cpu_temp_c)"
          :color="tempRingColor(server.cpu_temp_c)"
          :center="`${server.cpu_temp_c.toFixed(0)}°`"
          :size="64"
        />
        <GaugeStat label="Memory" :percent="memPercent" :detail="`${formatBytes(server.mem_used)} / ${formatBytes(server.mem_total)}`" :size="64" />
      </div>
    </div>
  </div>
</template>

<style scoped>
.server-card {
  background: var(--card-bg);
  border: 1px solid var(--border);
  border-radius: 10px;
  padding: 1rem 1.25rem;
  display: flex;
  flex-direction: column;
  gap: 1rem;
}

/* Text stats on the left, the three rings on the right; the rings drop below
   when the card gets narrow (the docked panel). */
.server-card__row {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-start;
  justify-content: space-between;
  gap: 1.5rem 2rem;
}

.server-card__info {
  display: flex;
  flex-wrap: wrap;
  gap: 1.25rem 2rem;
  flex: 1 1 24rem;
}

.server-card__gauges {
  display: flex;
  gap: 1.5rem;
  margin-left: auto;
}

.server-card__stat {
  display: flex;
  flex-direction: column;
  gap: 0.2rem;
}

.server-card__label {
  font-size: 0.8rem;
  color: var(--text-dim);
  text-transform: uppercase;
  letter-spacing: 0.04em;
  display: flex;
  align-items: center;
}

/* Same pill as the top bar's alert pill (App.vue .alert-pill), in the info blue:
   an available update is information, not a warning. */
.update-pill {
  display: inline-flex;
  align-items: center;
  gap: 0.4rem;
  margin-left: 0.5rem;
  padding: 0.25rem 0.65rem;
  border-radius: 999px;
  font-family: system-ui, sans-serif; /* the value text is monospace; the alert pill is not */
  font-size: 0.8rem;
  font-weight: 600;
  border: 1px solid transparent;
  vertical-align: middle;
}
.update-pill__icon {
  width: 14px;
  height: 14px;
}
.update-pill--new {
  background: rgb(var(--blue-rgb) / 0.15);
  color: var(--info-t);
  border-color: rgb(var(--blue-rgb) / 0.35);
}
.update-pill--apps {
  background: rgb(var(--tint-rgb) / 0.06);
  color: var(--text-dim);
  border-color: var(--border);
}

.metric-glyph {
  width: 14px;
  height: 14px;
  color: var(--text-dim);
  flex-shrink: 0;
  margin-right: 0.3rem;
}

.server-card__value--nowrap {
  white-space: nowrap;
}

.server-card__value {
  font-size: 0.9rem;
  font-family: ui-monospace, monospace;
}

.temp--green {
  color: var(--ok-t);
}
.temp--yellow {
  color: var(--warn-t);
}
.temp--red {
  color: var(--crit-t);
}




</style>
