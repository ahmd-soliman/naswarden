<script setup lang="ts">
import { computed } from 'vue'
import type { Interface, ServerInfo } from '../composables/usePoolSocket'
import RingGauge from './RingGauge.vue'
import { formatBitrate, usageTone } from '../composables/format'
import { appsUpdateText, safeLink, updateBadge } from '../composables/updateInfo'

const props = defineProps<{ server: ServerInfo }>()

// mem_used includes ARC (ZFS's disk cache) -- split it out since ARC is
// reclaimable cache, not memory actually held by applications, and this
// is the single biggest reason "used" memory looks alarming on a NAS.
const appUsed = computed(() => Math.max(props.server.mem_used - props.server.arc_bytes, 0))
const free = computed(() => Math.max(props.server.mem_total - props.server.mem_used, 0))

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

// Link utilisation for a physical interface: the busier direction against the
// link speed. Bridges report the speed of a virtual link, so no ring for them.
function utilisation(iface: Interface): number | null {
  if (iface.type !== 'PHYSICAL' || !iface.speed_mbps || iface.rx_kbps === undefined || iface.tx_kbps === undefined) return null
  return (Math.max(iface.rx_kbps, iface.tx_kbps) / (iface.speed_mbps * 1000)) * 100
}
</script>

<template>
  <div v-if="server.update" class="drawer__section">
    <h3>Updates</h3>
    <div class="drawer__kv">
      <span>TrueNAS</span>
      <span>
        {{ updateBadge(server.update) ?? 'Up to date' }}
        <a v-if="safeLink(server.update.release_notes_url)" :href="safeLink(server.update.release_notes_url)!" target="_blank" rel="noopener noreferrer">release notes</a>
      </span>
    </div>
    <div class="drawer__kv"><span>Catalog apps</span><span>{{ appsUpdateText(server.update) ?? 'All up to date' }}</span></div>
    <div class="drawer__kv"><span>Checked</span><span>{{ new Date(server.update.checked_at * 1000).toLocaleString() }}</span></div>
  </div>

  <div class="drawer__section">
    <h3>Processor</h3>
    <div class="drawer__kv"><span>Model</span><span>{{ server.cpu_model }}</span></div>
    <div class="drawer__kv"><span>Physical cores</span><span>{{ server.physical_cores }}</span></div>
    <div class="drawer__kv"><span>Logical cores (threads)</span><span>{{ server.cores }}</span></div>
  </div>

  <div class="drawer__section">
    <h3>Memory breakdown</h3>
    <div class="drawer__kv"><span>ZFS ARC cache</span><span>{{ formatBytes(server.arc_bytes) }}</span></div>
    <div class="drawer__kv"><span>Used</span><span>{{ formatBytes(appUsed) }}</span></div>
    <div class="drawer__kv"><span>Free</span><span>{{ formatBytes(free) }}</span></div>
  </div>

  <div class="drawer__section">
    <h3>Network interfaces</h3>
    <div v-if="server.interfaces.length === 0" class="drawer__empty">No active interfaces.</div>
    <div v-for="iface in server.interfaces" :key="iface.name" class="iface">
      <div class="iface__head">
        <strong>{{ iface.name }}</strong>
        <span class="badge badge--green">up &middot; {{ iface.speed || iface.type.toLowerCase() }}</span>
      </div>
      <div v-if="iface.rx_kbps !== undefined && iface.tx_kbps !== undefined" class="iface__rates">
        <div><small>Received</small>{{ formatBitrate(iface.rx_kbps) }}</div>
        <div><small>Sent</small>{{ formatBitrate(iface.tx_kbps) }}</div>
      </div>
      <div v-if="utilisation(iface) !== null" class="iface__link">
        <RingGauge
          :percent="utilisation(iface)!"
          :tone="usageTone(utilisation(iface)!)"
          :size="52"
          :stroke="6"
          :label="`${iface.name} link utilisation`"
        />
        <span class="iface__addr">{{ utilisation(iface)!.toFixed(1) }}% of link speed</span>
      </div>
      <div v-for="addr in iface.addresses" :key="addr" class="iface__addr">{{ addr }}</div>
    </div>
  </div>
</template>

<style scoped>
.iface {
  padding: 0.7rem 0;
  border-bottom: 1px solid var(--border);
}
.iface:last-child {
  border-bottom: 0;
}
.iface__head {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 0.45rem;
}
.iface__rates {
  display: flex;
  gap: 1.6rem;
  font-variant-numeric: tabular-nums;
}
.iface__rates small {
  display: block;
  color: var(--text-dim);
  font-size: 0.8rem;
  text-transform: uppercase;
}
.iface__link {
  display: flex;
  align-items: center;
  gap: 0.75rem;
  margin: 0.5rem 0 0.35rem;
}
.iface__addr {
  color: var(--text-dim);
  font-family: ui-monospace, monospace;
  font-size: 0.85rem;
}
</style>
