<script setup lang="ts">
import { computed } from 'vue'
import type { VM } from '../composables/usePoolSocket'
import { USAGE_UNREPORTED_TITLE } from '../composables/format'

const props = defineProps<{ vm: VM }>()

// A running instance can lack a start time: TrueNAS native VMs and Incus
// instances read through the TrueNAS API do not report one.
function formatStartedAt(iso: string | undefined, running: boolean): string {
  if (!running) return 'Not running'
  if (!iso) return 'N/A'
  return new Date(iso).toLocaleString()
}

function formatBytes(bytes: number): string {
  if (!bytes || bytes <= 0) return '0 B'
  const units = ['B', 'KB', 'MB', 'GB', 'TB']
  let value = bytes
  let unitIndex = 0
  while (value >= 1024 && unitIndex < units.length - 1) {
    value /= 1024
    unitIndex++
  }
  return `${value.toFixed(1)} ${units[unitIndex]}`
}

const isRunning = computed(() => props.vm.status.toLowerCase() === 'running')
const isTrueNAS = computed(() => props.vm.manager === 'truenas')

const statusBadge = computed(() => {
  const s = props.vm.status.toLowerCase()
  if (s === 'running') return { label: 'Running', cls: 'badge--green' }
  if (s === 'stopped') return { label: 'Stopped', cls: 'badge--gray' }
  if (s === 'frozen') return { label: 'Frozen', cls: 'badge--yellow' }
  return { label: props.vm.status, cls: 'badge--red' }
})

const typeBadge = computed(() => {
  if (isTrueNAS.value) {
    return {
      label: 'TrueNAS · KVM',
      cls: 'vm-type-pill--truenas-kvm',
      desc: 'TrueNAS SCALE Virtualization (libvirt/QEMU)',
    }
  }
  if (props.vm.is_vm) {
    return {
      label: 'Incus · KVM',
      cls: 'vm-type-pill--incus-kvm',
      desc: 'Incus Virtual Machine (KVM/QEMU)',
    }
  }
  return {
    label: 'Incus · LXC',
    cls: 'vm-type-pill--incus-lxc',
    desc: 'Incus System Container (LXC)',
  }
})

// Filter config to interesting operational keys, excluding bulky scripts
const filteredConfig = computed(() => {
  if (!props.vm.config) return []
  const entries: { key: string; value: string }[] = []
  for (const [k, v] of Object.entries(props.vm.config)) {
    if (k.includes('user-data') || k.includes('network-config')) continue
    entries.push({ key: k, value: v })
  }
  return entries.sort((a, b) => a.key.localeCompare(b.key))
})
</script>

<template>
  <div class="drawer__section">
    <h3>Overview</h3>
    <div class="drawer__kv">
      <span>Platform</span>
      <span class="vm-details-badge-wrap">
        <span class="vm-type-pill" :class="typeBadge.cls">
          {{ typeBadge.label }}
        </span>
        <span class="drawer__dim-note">{{ typeBadge.desc }}</span>
      </span>
    </div>
    <div class="drawer__kv">
      <span>Status</span>
      <span class="badge" :class="statusBadge.cls">{{ statusBadge.label }}</span>
    </div>
    <div class="drawer__kv"><span>Operating System</span><span>{{ vm.os || 'Linux' }}</span></div>
    <div v-if="vm.kernel" class="drawer__kv"><span>Kernel</span><span>{{ vm.kernel }}</span></div>
    <div v-if="vm.arch" class="drawer__kv"><span>Architecture</span><span>{{ vm.arch }}</span></div>
    <div v-if="vm.display_port" class="drawer__kv">
      <span>Display / SPICE</span>
      <span class="drawer__mono">
        Port {{ vm.display_port }}<template v-if="vm.web_port"> (Web: :{{ vm.web_port }})</template>
      </span>
    </div>
    <div class="drawer__kv"><span>Start time</span><span>{{ formatStartedAt(vm.started_at, isRunning) }}</span></div>
    <div class="drawer__kv"><span>Auto-start on boot</span><span>{{ vm.auto_start ? 'Yes' : 'No' }}</span></div>
  </div>

  <div class="drawer__section">
    <h3>Resources</h3>
    <div class="drawer__kv">
      <span>vCPU Allocation</span>
      <span>{{ vm.cpu_cores > 0 ? `${vm.cpu_cores} vCPUs` : 'Shared' }}</span>
    </div>
    <div v-if="isRunning" class="drawer__kv">
      <span>Live CPU Usage</span>
      <span v-if="vm.usage_unreported" :title="USAGE_UNREPORTED_TITLE">N/A</span>
      <span v-else>{{ vm.cpu_percent.toFixed(1) }}%</span>
    </div>
    <div class="drawer__kv">
      <span>Memory</span>
      <span v-if="isRunning && vm.usage_unreported" :title="USAGE_UNREPORTED_TITLE">
        N/A<template v-if="vm.mem_total"> / {{ formatBytes(vm.mem_total) }}</template>
      </span>
      <span v-else-if="isRunning">{{ formatBytes(vm.mem_used) }} / {{ formatBytes(vm.mem_total) }}</span>
      <span v-else-if="vm.mem_total">{{ formatBytes(vm.mem_total) }} allocated</span>
      <span v-else>No limit</span>
    </div>
    <div v-if="vm.disk_total > 0" class="drawer__kv">
      <span>Root Storage zvol</span>
      <span>{{ formatBytes(vm.disk_used) }} / {{ formatBytes(vm.disk_total) }} (pool: {{ vm.disk_pool || 'unknown' }})</span>
    </div>
  </div>

  <div v-if="vm.passthrough && vm.passthrough.length > 0" class="drawer__section">
    <h3>Hardware Passthrough</h3>
    <div v-for="(dev, idx) in vm.passthrough" :key="idx" class="drawer__kv">
      <span>Device {{ idx + 1 }}</span>
      <span class="drawer__mono-val">{{ dev }}</span>
    </div>
  </div>

  <div class="drawer__section">
    <h3>Networking</h3>
    <div v-if="vm.bridge" class="drawer__kv">
      <span>Bridge</span>
      <span>{{ vm.bridge }}</span>
    </div>
    <div v-if="vm.mac" class="drawer__kv">
      <span>MAC Address</span>
      <span class="drawer__mono">{{ vm.mac }}</span>
    </div>
    <div class="drawer__kv">
      <span>Guest IPv4</span>
      <span v-if="vm.ipv4.length === 0" class="drawer__empty-inline">
        {{ isRunning ? 'None detected' : 'Offline' }}
      </span>
      <span v-else class="drawer__mono">{{ vm.ipv4.join(', ') }}</span>
    </div>
  </div>

  <div v-if="filteredConfig.length > 0" class="drawer__section">
    <h3>Configuration</h3>
    <div v-for="cfg in filteredConfig" :key="cfg.key" class="drawer__kv">
      <span class="drawer__mono-key">{{ cfg.key }}</span>
      <span class="drawer__mono">{{ cfg.value }}</span>
    </div>
  </div>
</template>

<style scoped>
.vm-details-badge-wrap {
  display: flex;
  align-items: center;
  gap: 0.5rem;
}

.vm-type-pill {
  font-size: 0.8rem;
  font-weight: 700;
  letter-spacing: 0.03em;
  padding: 0.15rem 0.6rem;
  border-radius: 999px;
  text-transform: uppercase;
  border: 0;
  white-space: nowrap;
}

.vm-type-pill--truenas-kvm {
  background: rgb(var(--purple-rgb) / 0.12);
  color: var(--tone-purple-t);
}

.vm-type-pill--incus-kvm {
  background: rgb(var(--cyan-rgb) / 0.12);
  color: var(--tone-cyan-t);
}

.vm-type-pill--incus-lxc {
  background: rgb(var(--muted-rgb) / 0.12);
  color: var(--tone-silver-t);
}

.drawer__dim-note {
  font-size: 0.8rem;
  color: var(--text-dim);
}

.drawer__mono {
  font-family: ui-monospace, monospace;
  font-size: 0.85rem;
}

.drawer__mono-val {
  font-family: ui-monospace, monospace;
  font-size: 0.8rem;
  color: var(--tone-silver-t);
}

.drawer__mono-key {
  font-family: ui-monospace, monospace;
  font-size: 0.8rem;
  color: var(--text-dim);
}

.drawer__empty-inline {
  color: var(--text-dim);
  font-style: italic;
}
</style>
