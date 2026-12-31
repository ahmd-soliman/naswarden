<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import ServerCard from './components/ServerCard.vue'
import PoolCard from './components/PoolCard.vue'
import DatasetCard from './components/DatasetCard.vue'
import VMCard from './components/VMCard.vue'
import ContainerCard from './components/ContainerCard.vue'
import StackCard from './components/StackCard.vue'
import DockerSetup from './components/DockerSetup.vue'
import AppIcon from './components/AppIcon.vue'
import SearchBox from './components/SearchBox.vue'
import DetailDrawer from './components/DetailDrawer.vue'
import ErrorBoundary from './components/ErrorBoundary.vue'
import { useVersion, versionDetail, versionLabel } from './composables/useVersion'
import { isScrollHint, isScrolledDown } from './composables/rail'
import ServerDetails from './components/ServerDetails.vue'
import PoolDetails from './components/PoolDetails.vue'
import DatasetDetails from './components/DatasetDetails.vue'
import VMDetails from './components/VMDetails.vue'
import ContainerDetails from './components/ContainerDetails.vue'
import StackDetails from './components/StackDetails.vue'
import AlertsDetails from './components/AlertsDetails.vue'
import ServicesRow from './components/ServicesRow.vue'
import ServiceDetails from './components/ServiceDetails.vue'
import ProtectionSection from './components/ProtectionSection.vue'
import ProtectionDetails from './components/ProtectionDetails.vue'
import DiskDetails from './components/DiskDetails.vue'
import TempRange from './components/TempRange.vue'
import ListTable from './components/ListTable.vue'
import type { Column } from './components/ListTable.vue'
import ViewToggle from './components/ViewToggle.vue'
import ThemeToggle from './components/ThemeToggle.vue'
import { useTheme } from './composables/useTheme'
import { usePoolSocket } from './composables/usePoolSocket'
import type { Alert, Container, Dataset, Disk, Pool, ProtectionTask, ServerInfo, Service, VM } from './composables/usePoolSocket'
import { buildStacks, containerIconCandidates, iconCandidates, isCleanStop, isStopped, memberBadge, stackBadgeLabel } from './composables/useStacks'
import type { Stack } from './composables/useStacks'
import { vmIconCandidates } from './composables/useVMs'
import { formatBytes, formatCapacity, formatRate } from './composables/format'
import { diskBadge, diskNeedsAttention, diskTypeLabel, totalRates, zfsErrors } from './composables/useDisks'
import { useViewMode } from './composables/useViewMode'
import { useWide } from './composables/useWide'
import { serviceAttention, serviceLabel, sharesOf } from './composables/services'
import { matchesProtection, protectionAttention, protectionSummary, taskKey } from './composables/protection'
import { usePanel } from './composables/usePanel'
import { useCardNav } from './composables/useCardNav'
import { useInputModality } from './composables/useInputModality'
import { matchesContainer, matchesDataset, matchesDisk, matchesPool, matchesStack, matchesVM, normalizeQuery } from './composables/search'

const build = useVersion()
const {
  server,
  pools,
  datasets,
  containers,
  vms,
  disks,
  alerts,
  replications,
  services,
  shares,
  protection,
  connected,
  updatedAt,
  staleSources,
  serverError,
  serverHint,
  docker,
  incusVia,
} = usePoolSocket()

// Data freshness. The backend refreshes every 60s; if it stops getting data
// (TrueNAS unreachable, refresh failing) it broadcasts nothing, so a browser
// that is still connected would keep showing old numbers as "live". Show the
// snapshot's age and call it stale after 2.5 missed refresh intervals.
const REFRESH_SECONDS = 60
const STALE_AFTER_SECONDS = REFRESH_SECONDS * 2.5
const nowMs = ref(Date.now())
let clock: ReturnType<typeof setInterval> | undefined
onMounted(() => (clock = setInterval(() => (nowMs.value = Date.now()), 1000)))
onBeforeUnmount(() => clearInterval(clock))

const ageSeconds = computed(() =>
  updatedAt.value === null ? null : Math.max(0, Math.floor(nowMs.value / 1000 - updatedAt.value)),
)
const isStale = computed(() => connected.value && ageSeconds.value !== null && ageSeconds.value > STALE_AFTER_SECONDS)
// A source that failed its last refresh still shows its previous data (so
// cards don't vanish) -- say so instead of calling everything "live".
const isPartial = computed(() => connected.value && !isStale.value && staleSources.value.length > 0)
const connLabel = computed(() =>
  !connected.value ? 'reconnecting…' : isStale.value ? 'stale' : isPartial.value ? 'partial' : 'live',
)
const ageLabel = computed(() => {
  const s = ageSeconds.value
  if (s === null) return ''
  const age = s < 60 ? `${s}s` : s < 3600 ? `${Math.floor(s / 60)}m` : `${Math.floor(s / 3600)}h`
  const note = staleSources.value.length ? ` · ${staleSources.value.join(', ')} not updating` : ''
  return `updated ${age} ago${note}`
})

// Highest utilization first -- the datasets closest to trouble should be
// the first thing you see, not buried alphabetically.
const sortedDatasets = computed(() =>
  [...datasets.value].sort((a, b) => b.used / b.quota - a.used / a.quota),
)

// Stacks are built from EVERY container, including stopped members (that is
// how a stack can say "2/3 running"); the flat Containers tab lists only the
// ones that are up, since stopped ones are noise there.
const stacks = computed(() => buildStacks(containers.value))
const hasStacks = computed(() => stacks.value.length > 0)
const liveContainers = computed(() => containers.value.filter((c) => !isStopped(c)))

// Running containers first, then alphabetical within each group.
const sortedContainers = computed(() =>
  [...liveContainers.value].sort((a, b) => {
    if (a.state === 'running' && b.state !== 'running') return -1
    if (a.state !== 'running' && b.state === 'running') return 1
    return a.name.localeCompare(b.name)
  }),
)

const hasContainers = computed(() => liveContainers.value.length > 0)
// No Docker access (or it failed at startup): explain how to turn it on in
// place of the sections, on the All page only and not while searching.
// How Docker is reached, as a quiet footnote: the person who set it up knows,
// but it is still visible that a mounted socket is not read-only.
const DOCKER_NOTES = {
  socket: {
    text: 'socket',
    title:
      'Read through the mounted Docker socket. That access is not read-only: only NasWarden\'s own code keeps it ' +
      'to reading. A socket proxy (DOCKER_PROXY_URL) enforces read-only.',
  },
  proxy: {
    text: 'proxy',
    title: 'Read through a socket proxy (DOCKER_PROXY_URL). With only CONTAINERS=1, it allows listing and inspecting containers.',
  },
  api: {
    text: 'API',
    title:
      'Read over the network (DOCKER_HOST). Whether that access is limited depends on what listens there: a socket ' +
      'proxy limits it, Docker itself does not.',
  },
} as const
const dockerNote = computed(() =>
  docker.value?.state === 'on' && docker.value.access ? DOCKER_NOTES[docker.value.access] : null,
)
const INCUS_NOTES = {
  'truenas-api': {
    text: 'TrueNAS API',
    title:
      'Read through the TrueNAS API with the read-only key. It reports no CPU or memory usage for Incus VMs and no ' +
      'disk usage. The Incus API (INCUS_URL and a client certificate) reports them, but that certificate is not read-only.',
  },
  'incus-api': {
    text: 'Incus API',
    title: 'Read from the Incus API with a client certificate (INCUS_URL). On Incus 6.0 that certificate is not read-only.',
  },
  'truenas-containers': null, // TrueNAS 27: there is no Incus to say anything about
} as const
// Only when there are Incus instances: a NAS without Incus needs no note.
const incusNote = computed(() =>
  incusVia.value && vms.value.some((v) => v.manager === 'incus') ? INCUS_NOTES[incusVia.value] : null,
)
const showDockerSetup = computed(
  () => !!docker.value && docker.value.state !== 'on' && !hasStacks.value && !hasContainers.value,
)
const hasVMs = computed(() => vms.value.length > 0)
const hasDisks = computed(() => disks.value.length > 0)
const hasProtection = computed(() => protection.value.length > 0)

// 'all' shows every section at once (the default, glanceable overview);
// picking a rail item filters down to just that section. Filtering never
// hides data the "All" view wouldn't already show -- it's a convenience,
// not a different data set.
const activeSection = ref<'all' | 'server' | 'pools' | 'disks' | 'datasets' | 'protection' | 'vms' | 'stacks' | 'containers'>('all')

function selectSection(name: typeof activeSection.value) {
  activeSection.value = name
  scrollSection.value = name === 'all' ? scrollSection.value : name
}

// ---- search ------------------------------------------------------------
// One box filters every list at once by name (stacks also by member name,
// containers also by stack and image, VMs also by type/OS/IP). It applies
// within whichever sections the rail currently shows, and hides a section
// that has no match.
const query = ref('')
const q = computed(() => normalizeQuery(query.value))
const filteredPools = computed(() => pools.value.filter((p) => matchesPool(p, q.value)))
const filteredDisks = computed(() => disks.value.filter((d) => matchesDisk(d, q.value)))
const filteredDatasets = computed(() => sortedDatasets.value.filter((d) => matchesDataset(d, q.value)))
const filteredProtection = computed(() => protection.value.filter((t) => matchesProtection(t, q.value)))
const filteredVMs = computed(() => vms.value.filter((v) => matchesVM(v, q.value)))
const filteredStacks = computed(() => stacks.value.filter((s) => matchesStack(s, q.value)))
const filteredContainers = computed(() => sortedContainers.value.filter((c) => matchesContainer(c, q.value)))

type Searchable = 'pools' | 'disks' | 'datasets' | 'protection' | 'vms' | 'stacks' | 'containers'
const matchCount = computed<Record<Searchable, number>>(() => ({
  pools: filteredPools.value.length,
  disks: filteredDisks.value.length,
  datasets: filteredDatasets.value.length,
  protection: filteredProtection.value.length,
  vms: filteredVMs.value.length,
  stacks: filteredStacks.value.length,
  containers: filteredContainers.value.length,
}))

// Would this section be shown if the query matched something in it? Containers
// is normally tab-only (Stacks is the landing view) but is revealed while
// searching so a container is findable without knowing its stack.
function inScope(name: Searchable) {
  if (name === 'containers') return activeSection.value === 'containers' || (activeSection.value === 'all' && !!q.value)
  return activeSection.value === 'all' || activeSection.value === name
}
function sectionVisible(name: Searchable) {
  return inScope(name) && (!q.value || matchCount.value[name] > 0)
}
const resultCount = computed(() =>
  (['pools', 'disks', 'datasets', 'protection', 'vms', 'stacks', 'containers'] as Searchable[])
    .filter(inScope)
    .reduce((sum, name) => sum + matchCount.value[name], 0),
)

// Screen-reader announcement, debounced so it does not chatter per keystroke.
const announcement = ref('')
let announceTimer: ReturnType<typeof setTimeout> | undefined
watch([q, resultCount], () => {
  clearTimeout(announceTimer)
  announceTimer = setTimeout(() => {
    announcement.value = q.value ? `${resultCount.value} ${resultCount.value === 1 ? 'result' : 'results'}` : ''
  }, 300)
})
onBeforeUnmount(() => clearTimeout(announceTimer))

// While in "All" mode, track which section is currently scrolled into
// view and highlight the matching rail item -- without hiding any other
// section. Paused while a specific section is filtered in, since every
// other section is already hidden then.
const scrollSection = ref<'server' | 'pools' | 'disks' | 'datasets' | 'protection' | 'vms' | 'stacks' | 'containers'>('server')
let observer: IntersectionObserver | null = null

function initObserver() {
  observer?.disconnect()
  observer = new IntersectionObserver(
    (entries) => {
      if (activeSection.value !== 'all') return
      for (const entry of entries) {
        if (entry.isIntersecting) {
          scrollSection.value = (entry.target as HTMLElement).dataset.section as typeof scrollSection.value
        }
      }
    },
    { rootMargin: '-35% 0px -55% 0px', threshold: 0 },
  )
  document.querySelectorAll('[data-section]').forEach((el) => observer!.observe(el))
}

// No hint at the top of the page (see composables/rail.ts).
const scrolledDown = ref(false)
function onScroll() {
  scrolledDown.value = isScrolledDown(window.scrollY)
}

onMounted(() => {
  nextTick(initObserver)
  onScroll() // the browser may restore a scrolled position on reload
  window.addEventListener('scroll', onScroll, { passive: true })
})
// Containers/VMs sections only exist in the DOM once telemetry arrives --
// re-observe when that changes so the rail highlight tracks them too.
watch([hasContainers, hasStacks, hasVMs, hasDisks, hasProtection], () => nextTick(initObserver))
onBeforeUnmount(() => {
  observer?.disconnect()
  window.removeEventListener('scroll', onScroll)
})

const serverAttention = computed(() => serviceAttention(services.value, shares.value, pools.value))

// Failed or overdue backup, snapshot, sync and rsync tasks. TrueNAS raises its own
// alert for a failed task, which the alert pill already counts; counting them
// there again would show one problem twice, so the pill is left to TrueNAS.
const protectionAlerts = computed(() => protectionAttention(protection.value))
const protectionHeader = computed(() => protectionSummary(protection.value))

const poolAlerts = computed(() => {
  const crit = pools.value.filter((p) => !p.healthy).length
  const warn = pools.value.filter((p) => p.healthy && p.warning).length
  return { count: crit + warn, level: crit > 0 ? 'crit' : 'warn' }
})

const datasetAlerts = computed(() => {
  const crit = datasets.value.filter((d) => d.quota > 0 && d.used / d.quota >= 0.9).length
  const warn = datasets.value.filter((d) => d.quota > 0 && d.used / d.quota >= 0.7 && d.used / d.quota < 0.9).length
  return { count: crit + warn, level: crit > 0 ? 'crit' : 'warn' }
})

const vmAlerts = computed(() => {
  const crit = vms.value.filter((v) => {
    const s = v.status.toLowerCase()
    return s !== 'running' && s !== 'stopped'
  }).length
  return { count: crit, level: 'crit' }
})

const diskAlerts = computed(() => {
  const bad = disks.value.filter(diskNeedsAttention)
  return { count: bad.length, level: bad.some((d) => diskBadge(d).tone === 'crit') ? 'crit' : 'warn' }
})

const stackAlerts = computed(() => {
  const red = stacks.value.filter((s) => s.health === 'red').length
  const yellow = stacks.value.filter((s) => s.health === 'yellow').length
  return { count: red + yellow, level: red > 0 ? 'crit' : 'warn' }
})

const containerAlerts = computed(() => {
  const crit = containers.value.filter((c) => !isCleanStop(c) && c.state !== 'running').length
  return { count: crit, level: 'crit' }
})

function railClass(section: 'server' | 'pools' | 'disks' | 'datasets' | 'protection' | 'vms' | 'stacks' | 'containers') {
  return {
    active: activeSection.value === section,
    'scroll-active': isScrollHint(activeSection.value, scrolledDown.value, scrollSection.value, section),
  }
}

// Click-to-expand detail drawer -- one shared drawer, filled in per
// entity type. Only one card's detail can be open at a time.
type Selected =
  | { kind: 'server'; data: ServerInfo }
  | { kind: 'pool'; data: Pool }
  | { kind: 'dataset'; data: Dataset }
  | { kind: 'vm'; data: VM }
  | { kind: 'stack'; data: Stack }
  // fromStack: opened by drilling down from that stack's drawer, so the
  // drawer offers a way back to it
  | { kind: 'container'; data: Container; fromStack?: string }
  | { kind: 'disk'; data: Disk }
  | { kind: 'alerts'; data: Alert[] }
  | { kind: 'service'; data: Service }
  | { kind: 'protection'; data: ProtectionTask }

type SelectionTarget =
  | { kind: 'server' }
  | { kind: 'pool'; name: string }
  | { kind: 'dataset'; name: string }
  | { kind: 'vm'; name: string }
  | { kind: 'stack'; name: string }
  | { kind: 'container'; name: string; fromStack?: string }
  | { kind: 'disk'; name: string }
  | { kind: 'alerts' }
  | { kind: 'service'; name: string }
  | { kind: 'protection'; name: string } // taskKey: "cloudsync:3"

const selectedTarget = ref<SelectionTarget | null>(null)

type SelectedData = Selected['data']

const targetKey = (t: SelectionTarget) => ('name' in t ? `${t.kind}:${t.name}` : t.kind)

function findLive(t: SelectionTarget): SelectedData | undefined {
  switch (t.kind) {
    case 'server':
      return server.value ?? undefined
    case 'pool':
      return pools.value.find((p) => p.name === t.name)
    case 'dataset':
      return datasets.value.find((d) => d.name === t.name)
    case 'vm':
      return vms.value.find((v) => v.name === t.name)
    case 'stack':
      return stacks.value.find((s) => s.name === t.name)
    case 'container':
      return containers.value.find((c) => c.name === t.name)
    case 'disk':
      return disks.value.find((d) => d.name === t.name)
    case 'alerts':
      return activeAlerts.value
    case 'service':
      return services.value.find((s) => s.name === t.name)
    case 'protection':
      return protection.value.find((p) => taskKey(p) === t.name)
  }
}

// The last live object of the open target, so that if it is briefly missing
// from one refresh the drawer does not flicker or unmount. Kept by a
// watcher rather than inside the computed below, which must stay pure.
let lastLive: { key: string; data: SelectedData } | null = null
watch(
  [selectedTarget, server, pools, datasets, vms, disks, stacks, containers, services, protection],
  () => {
    const t = selectedTarget.value
    if (!t) {
      lastLive = null
      return
    }
    const live = findLive(t)
    if (live) lastLive = { key: targetKey(t), data: live }
    else if (lastLive?.key !== targetKey(t)) lastLive = null
  },
  { flush: 'sync' },
)

// Live-updating selected view: resolves against the latest reactive
// websocket telemetry so the open drawer updates in real time.
const selected = computed<Selected | null>(() => {
  const t = selectedTarget.value
  if (!t) return null
  const data = findLive(t) ?? (lastLive?.key === targetKey(t) ? lastLive.data : undefined)
  if (!data) return null
  return { kind: t.kind, data, fromStack: t.kind === 'container' ? t.fromStack : undefined } as Selected
})

const drawerTitle = computed(() => {
  if (!selected.value) return ''
  if (selected.value.kind === 'server') return selected.value.data.hostname
  if (selected.value.kind === 'alerts') return 'System Alerts'
  if (selected.value.kind === 'service') return serviceLabel(selected.value.data.name)
  if (selected.value.kind === 'protection') return selected.value.data.name
  return selected.value.data.name
})
const drawerBack = computed(() =>
  selectedTarget.value?.kind === 'container' ? selectedTarget.value.fromStack : undefined,
)

// On a wide screen the detail panel sits beside the content instead of
// covering it, so a row can be compared against its neighbours.
const wide = useWide(1200)
const { toggle, select } = usePanel(selectedTarget, wide)
useCardNav()
useInputModality()
const isOpen = (t: SelectionTarget) => selectedTarget.value !== null && targetKey(selectedTarget.value) === targetKey(t)
function toggleStack(name: string) {
  toggle({ kind: 'stack', name }, stackActive(name))
}
function toggleContainer(name: string) {
  toggle({ kind: 'container', name }, isOpen({ kind: 'container', name }))
}

function openStack(name: string) {
  select({ kind: 'stack', name })
}
function openContainer(name: string, fromStack?: string) {
  select({ kind: 'container', name, fromStack })
}
function toggleAlerts() {
  toggle({ kind: 'alerts' }, selectedTarget.value?.kind === 'alerts')
}
// The stack card stays highlighted while one of its containers is open in the drawer.
function stackActive(name: string) {
  const t = selectedTarget.value
  return (t?.kind === 'stack' && t.name === name) || (t?.kind === 'container' && t.fromStack === name)
}

// ---- desktop: card/table lists and the docked detail panel ---------------
const theme = useTheme()
const stackView = useViewMode('stacks', 'cards')
const containerView = useViewMode('containers', 'table')
const HEALTH_ORDER: Record<string, number> = { red: 0, yellow: 1, green: 2, gray: 3 }
const pct = (n: number) => `${n.toFixed(1)}%`

const stackColumns: Column<Stack>[] = [
  { key: 'name', label: 'Stack', value: (s) => s.name },
  { key: 'status', label: 'Status', value: (s) => HEALTH_ORDER[s.health] },
  { key: 'running', label: 'Running', value: (s) => s.running / Math.max(1, s.total), align: 'right' },
  { key: 'cpu', label: 'CPU', value: (s) => s.cpu, align: 'right' },
  { key: 'mem', label: 'Memory', value: (s) => s.mem, align: 'right' },
  { key: 'members', label: 'Containers', value: (s) => s.members.length, align: 'right' },
]
const containerColumns: Column<Container>[] = [
  { key: 'name', label: 'Container', value: (c) => c.name },
  { key: 'stack', label: 'Stack', value: (c) => c.stack || '—' },
  { key: 'state', label: 'State', value: (c) => memberBadge(c).label },
  { key: 'cpu', label: 'CPU', value: (c) => c.cpu_percent, align: 'right' },
  { key: 'mem', label: 'Memory', value: (c) => c.mem_used, align: 'right' },
  { key: 'image', label: 'Image', value: (c) => c.image },
]
const dockedOpen = computed(() => wide.value && selected.value !== null)
const TONE_ORDER: Record<string, number> = { crit: 0, warn: 1, ok: 2, gray: 3 }
// Model, Type and ZFS errors give way when the detail panel is docked, so the
// columns that matter (temperature, rates, status) stay on screen without
// scrolling. Errors are not lost: the status reads e.g. "3 errors", the summary above
// totals them and the panel lists them.
const diskColumns = computed<Column<Disk>[]>(() => {
  const cols: Column<Disk>[] = [
    { key: 'name', label: 'Disk', value: (d) => d.name },
    { key: 'model', label: 'Model', value: (d) => d.model },
    { key: 'size', label: 'Size', value: (d) => d.size, align: 'right' },
    { key: 'type', label: 'Type', value: (d) => diskTypeLabel(d) },
    { key: 'pool', label: 'Pool', value: (d) => d.pool || '—' },
    { key: 'temp', label: 'Temp · 7 d', value: (d) => d.temp_c ?? -1 },
    { key: 'read', label: 'Read', value: (d) => d.read_bytes_per_sec ?? -1, align: 'right' },
    { key: 'write', label: 'Write', value: (d) => d.write_bytes_per_sec ?? -1, align: 'right' },
    { key: 'errors', label: 'ZFS errors', value: (d) => zfsErrors(d), align: 'right' },
    { key: 'status', label: 'Status', value: (d) => TONE_ORDER[diskBadge(d).tone] },
  ]
  return dockedOpen.value ? cols.filter((c) => !['model', 'type', 'errors'].includes(c.key)) : cols
})
const diskActive = (d: Disk) => selectedTarget.value?.kind === 'disk' && selectedTarget.value.name === d.name
const hottestDisk = computed(() => Math.max(-Infinity, ...disks.value.map((d) => d.temp_c ?? -Infinity)))
const diskErrorTotal = computed(() => disks.value.reduce((n, d) => n + zfsErrors(d), 0))
const diskThroughput = computed(() => totalRates(disks.value))
const diskCapacity = computed(() => disks.value.reduce((n, d) => n + d.size, 0))

const containerActive = (c: Container) => selectedTarget.value?.kind === 'container' && selectedTarget.value.name === c.name

const activeAlerts = computed(() => alerts.value.filter((a) => !a.dismissed))
const topAlertLevel = computed<'critical' | 'warning' | 'info' | null>(() => {
  if (activeAlerts.value.some((a) => a.level === 'CRITICAL' || a.level === 'ERROR')) return 'critical'
  if (activeAlerts.value.some((a) => a.level === 'WARNING')) return 'warning'
  if (activeAlerts.value.length > 0) return 'info'
  return null
})
const alertPillLabel = computed(() => {
  const count = activeAlerts.value.length
  if (count === 0) return ''
  const critCount = activeAlerts.value.filter((a) => a.level === 'CRITICAL' || a.level === 'ERROR').length
  if (critCount > 0) return `${critCount} critical`
  const warnCount = activeAlerts.value.filter((a) => a.level === 'WARNING').length
  if (warnCount > 0) return `${warnCount} ${warnCount === 1 ? 'warning' : 'warnings'}`
  return `${count} ${count === 1 ? 'notice' : 'notices'}`
})
</script>

<template>
  <div class="app" :class="{ 'app--docked-open': wide && selected !== null }">
    <header class="app__topbar">
      <div class="app__brand">
        <img src="/favicon.svg" alt="" class="app__logo" />
        <h1 class="app__title">NasWarden</h1>
      </div>
      <SearchBox v-model="query" class="app__search" />
      <div class="topbar-actions">
        <button
          v-if="activeAlerts.length > 0"
          class="alert-pill"
          :class="`alert-pill--${topAlertLevel}`"
          type="button"
          aria-label="View system alerts"
          :aria-expanded="selectedTarget?.kind === 'alerts'"
          @click="toggleAlerts"
        >
          <svg class="alert-pill__icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
            <template v-if="topAlertLevel === 'critical' || topAlertLevel === 'warning'">
              <path d="m21.73 18-8-14a2 2 0 0 0-3.48 0l-8 14A2 2 0 0 0 4 21h16a2 2 0 0 0 1.73-3Z" />
              <path d="M12 9v4M12 17h.01" />
            </template>
            <template v-else>
              <circle cx="12" cy="12" r="10" />
              <path d="M12 16v-4M12 8h.01" />
            </template>
          </svg>
          <span>{{ alertPillLabel }}</span>
        </button>

        <div class="conn-group">
          <span class="conn__age">{{ ageLabel }}</span>
          <!-- only the state is announced to screen readers, not the ticking age -->
          <span class="conn" :class="{ 'conn--live': connected && !isStale && !isPartial, 'conn--stale': isStale || isPartial }" role="status">
            {{ connLabel }}
          </span>
        </div>
        <ThemeToggle v-model="theme" />
      </div>
    </header>

    <div class="app__layout">
      <nav class="rail" aria-label="Sections">
        <button
          class="rail__item"
          :class="{ active: activeSection === 'all' }"
          :aria-current="activeSection === 'all' ? 'true' : undefined"
          @click="selectSection('all')"
        >
          All
        </button>
        <button
          v-if="server"
          class="rail__item rail__item--server"
          :class="railClass('server')"
          :aria-current="activeSection === 'server' ? 'true' : undefined"
          @click="selectSection('server')"
        >
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><rect x="2" y="2" width="20" height="8" rx="2"/><rect x="2" y="14" width="20" height="8" rx="2"/><path d="M6 6h.01M6 18h.01"/></svg>
          Server
          <span v-if="serverAttention.count > 0" class="rail__badge" :class="`rail__badge--${serverAttention.level}`" :title="`${serverAttention.count} service or share problem(s)`">
            {{ serverAttention.count }}
          </span>
        </button>
        <button
class="rail__item rail__item--pool" :class="railClass('pools')" :aria-current="activeSection === 'pools' ? 'true' : undefined"
          @click="selectSection('pools')">
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><ellipse cx="12" cy="5" rx="8" ry="3"/><path d="M4 5v14c0 1.7 3.6 3 8 3s8-1.3 8-3V5"/><path d="M4 12c0 1.7 3.6 3 8 3s8-1.3 8-3"/></svg>
          Pools
          <span v-if="poolAlerts.count > 0" class="rail__badge" :class="`rail__badge--${poolAlerts.level}`" :title="`${poolAlerts.count} pool attention needed`">
            {{ poolAlerts.count }}
          </span>
        </button>
        <button
          v-if="hasDisks"
          class="rail__item rail__item--disk"
          :class="railClass('disks')"
          :aria-current="activeSection === 'disks' ? 'true' : undefined"
          @click="selectSection('disks')"
        >
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="12" cy="12" r="9"/><circle cx="12" cy="12" r="2.5"/><path d="M12 3v4"/></svg>
          Disks
          <span v-if="diskAlerts.count > 0" class="rail__badge" :class="`rail__badge--${diskAlerts.level}`" :title="`${diskAlerts.count} disks need attention`">
            {{ diskAlerts.count }}
          </span>
        </button>
        <button
          class="rail__item rail__item--dataset"
          :class="railClass('datasets')"
          :aria-current="activeSection === 'datasets' ? 'true' : undefined"
          @click="selectSection('datasets')"
        >
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v9a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V7z"/></svg>
          Datasets
          <span v-if="datasetAlerts.count > 0" class="rail__badge" :class="`rail__badge--${datasetAlerts.level}`" :title="`${datasetAlerts.count} dataset quota warnings`">
            {{ datasetAlerts.count }}
          </span>
        </button>
        <button
          v-if="hasProtection"
          class="rail__item rail__item--protection"
          :class="railClass('protection')"
          :aria-current="activeSection === 'protection' ? 'true' : undefined"
          @click="selectSection('protection')"
        >
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M12 3l8 3v6c0 4.5-3.2 8-8 9-4.8-1-8-4.5-8-9V6l8-3z"/><path d="m9 12 2 2 4-4"/></svg>
          Data protection
          <span v-if="protectionAlerts.count > 0" class="rail__badge" :class="`rail__badge--${protectionAlerts.level}`" :title="`${protectionAlerts.count} backup, snapshot or sync task(s) failed or overdue`">
            {{ protectionAlerts.count }}
          </span>
        </button>
        <button
          v-if="hasVMs"
          class="rail__item rail__item--vm"
          :class="railClass('vms')"
          :aria-current="activeSection === 'vms' ? 'true' : undefined"
          @click="selectSection('vms')"
        >
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><rect x="2" y="3" width="20" height="14" rx="2"/><path d="M8 21h8"/><path d="M12 17v4"/></svg>
          VMs
          <span v-if="vmAlerts.count > 0" class="rail__badge" :class="`rail__badge--${vmAlerts.level}`" :title="`${vmAlerts.count} VMs in error or non-standard state`">
            {{ vmAlerts.count }}
          </span>
        </button>
        <button
          v-if="hasStacks"
          class="rail__item rail__item--stack"
          :class="railClass('stacks')"
          :aria-current="activeSection === 'stacks' ? 'true' : undefined"
          @click="selectSection('stacks')"
        >
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polygon points="12 2 2 7 12 12 22 7 12 2"/><polyline points="2 17 12 22 22 17"/><polyline points="2 12 12 17 22 12"/></svg>
          Stacks
          <span v-if="stackAlerts.count > 0" class="rail__badge" :class="`rail__badge--${stackAlerts.level}`" :title="`${stackAlerts.count} stacks with issues`">
            {{ stackAlerts.count }}
          </span>
        </button>
        <button
          v-if="hasContainers"
          class="rail__item rail__item--container"
          :class="railClass('containers')"
          :aria-current="activeSection === 'containers' ? 'true' : undefined"
          @click="selectSection('containers')"
        >
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M21 8l-9-5-9 5 9 5 9-5z"/><path d="M3 8v8l9 5 9-5V8"/><path d="M12 13v8"/></svg>
          Containers
          <span v-if="containerAlerts.count > 0" class="rail__badge" :class="`rail__badge--${containerAlerts.level}`" :title="`${containerAlerts.count} crashed/failed containers`">
            {{ containerAlerts.count }}
          </span>
        </button>
      </nav>

      <main class="app__content" :class="{ 'app__content--overview': activeSection === 'all' }">
        <p v-if="q && resultCount === 0" class="empty">No matches for “{{ query.trim() }}”.</p>
        <p class="sr-only" role="status" aria-live="polite">{{ announcement }}</p>

        <!-- Why there is no (fresh) data: wrong host or API key, TrueNAS still booting, ... -->
        <div v-if="serverError" class="banner" role="alert">
          <strong>Can't get data from TrueNAS.</strong>
          <span>{{ serverError }}</span>
          <span class="banner__hint">
            {{ serverHint || 'Check the TrueNAS address and port, the API key and the TLS settings.' }} NasWarden keeps
            retrying.
          </span>
        </div>

        <section v-if="server" v-show="activeSection === 'all' || activeSection === 'server'" data-section="server">
          <h2>Server</h2>
          <ErrorBoundary label="the server" :reset-key="updatedAt">
            <ServerCard
              :server="server"
              :active="selectedTarget?.kind === 'server'"
              @select="toggle({ kind: 'server' }, selectedTarget?.kind === 'server')"
            />
          </ErrorBoundary>
          <ErrorBoundary v-if="services.length > 0" label="the services" :reset-key="updatedAt">
            <ServicesRow
              :services="services"
              :active="selectedTarget?.kind === 'service' ? selectedTarget.name : undefined"
              @select="(name: string) => toggle({ kind: 'service', name }, isOpen({ kind: 'service', name }))"
            />
          </ErrorBoundary>
        </section>

        <section v-show="sectionVisible('pools')" data-section="pools">
          <h2>Pools</h2>
          <ErrorBoundary label="pools" :reset-key="updatedAt">
            <div class="grid">
              <PoolCard
                v-for="pool in filteredPools"
                :key="pool.name"
                :pool="pool"
                :replications="replications"
                :active="selectedTarget?.kind === 'pool' && selectedTarget.name === pool.name"
                @select="toggle({ kind: 'pool', name: pool.name }, selectedTarget?.kind === 'pool' && selectedTarget.name === pool.name)"
              />
              <p v-if="pools.length === 0" class="empty">Waiting for data…</p>
            </div>
          </ErrorBoundary>
        </section>

        <section v-if="hasDisks" v-show="sectionVisible('disks')" data-section="disks" class="section--disk">
          <h2>Disks</h2>
          <ErrorBoundary label="disks" :reset-key="updatedAt">
            <div class="chips">
              <div class="chip"><span class="chip__label">Hottest</span><b :class="hottestDisk >= 55 ? 't-warn' : 't-ok'">{{ Number.isFinite(hottestDisk) ? Math.round(hottestDisk) + ' °C' : '--' }}</b></div>
              <div class="chip"><span class="chip__label">ZFS errors</span><b :class="diskErrorTotal > 0 ? 't-warn' : 't-ok'">{{ diskErrorTotal }}</b></div>
              <div v-if="diskThroughput.known" class="chip">
                <span class="chip__label">Throughput now</span>
                <b>{{ formatRate(diskThroughput.read) }} <span class="chip__unit">read</span> · {{ formatRate(diskThroughput.write) }} <span class="chip__unit">write</span></b>
              </div>
              <div class="chip"><span class="chip__label">Total</span><b>{{ formatCapacity(diskCapacity) }}</b></div>
            </div>
            <ListTable
              caption="Disks"
              :rows="filteredDisks"
              :columns="diskColumns"
              :row-key="(d: Disk) => d.name"
              :is-active="diskActive"
              @select="(d: Disk) => toggle({ kind: 'disk', name: d.name }, diskActive(d))"
            >
              <template #cell-size="{ row }">{{ formatCapacity(row.size) }}</template>
              <template #cell-temp="{ row }"><TempRange :disk="row" /></template>
              <template #cell-read="{ row }">{{ row.read_bytes_per_sec !== undefined ? formatRate(row.read_bytes_per_sec) : '—' }}</template>
              <template #cell-write="{ row }">{{ row.write_bytes_per_sec !== undefined ? formatRate(row.write_bytes_per_sec) : '—' }}</template>
              <template #cell-status="{ row }">
                <span class="badge" :class="diskBadge(row).cls">{{ diskBadge(row).label }}</span>
              </template>
            </ListTable>
          </ErrorBoundary>
        </section>

        <section v-show="sectionVisible('datasets')" data-section="datasets">
          <h2>Dataset quotas</h2>
          <ErrorBoundary label="dataset quotas" :reset-key="updatedAt">
            <div class="grid grid--datasets">
              <DatasetCard
                v-for="dataset in filteredDatasets"
                :key="dataset.name"
                :dataset="dataset"
                :active="selectedTarget?.kind === 'dataset' && selectedTarget.name === dataset.name"
                @select="toggle({ kind: 'dataset', name: dataset.name }, selectedTarget?.kind === 'dataset' && selectedTarget.name === dataset.name)"
              />
              <p v-if="datasets.length === 0" class="empty">No datasets with a quota configured.</p>
            </div>
          </ErrorBoundary>
        </section>

        <section v-if="hasProtection" v-show="sectionVisible('protection')" data-section="protection" class="section--protection">
          <div class="section__head">
            <h2>Data protection</h2>
            <span class="section__count" :class="`section__count--${protectionHeader.tone}`">{{ protectionHeader.text }}</span>
          </div>
          <ErrorBoundary label="data protection" :reset-key="updatedAt">
            <ProtectionSection
              :tasks="filteredProtection"
              :active="selectedTarget?.kind === 'protection' ? selectedTarget.name : undefined"
              :now-sec="Math.floor(nowMs / 1000)"
              @select="(t: ProtectionTask) => toggle({ kind: 'protection', name: taskKey(t) }, isOpen({ kind: 'protection', name: taskKey(t) }))"
            />
          </ErrorBoundary>
        </section>

        <section v-if="hasVMs" v-show="sectionVisible('vms')" data-section="vms">
          <h2>Virtual Machines & Containers</h2>
          <ErrorBoundary label="virtual machines" :reset-key="updatedAt">
            <div class="grid grid--vms">
              <VMCard
                v-for="vm in filteredVMs"
                :key="vm.name"
                :vm="vm"
                :active="selectedTarget?.kind === 'vm' && selectedTarget.name === vm.name"
                @select="toggle({ kind: 'vm', name: vm.name }, selectedTarget?.kind === 'vm' && selectedTarget.name === vm.name)"
              />
            </div>
          </ErrorBoundary>
        </section>

        <section v-if="showDockerSetup && docker" v-show="activeSection === 'all' && !q" class="section--stack">
          <h2>Stacks &amp; Containers</h2>
          <DockerSetup :status="docker" />
        </section>

        <section v-if="hasStacks" v-show="sectionVisible('stacks')" data-section="stacks" class="section--stack">
          <div class="section__head">
            <h2>Stacks</h2>
            <ViewToggle v-model="stackView" label="Stacks view" />
          </div>
          <ErrorBoundary label="stacks" :reset-key="updatedAt">
            <div v-if="stackView === 'cards'" class="grid">
              <StackCard
                v-for="stack in filteredStacks"
                :key="stack.name"
                :stack="stack"
                :active="stackActive(stack.name)"
                @select="toggleStack(stack.name)"
              />
            </div>
            <ListTable
              v-else
              caption="Stacks"
              :rows="filteredStacks"
              :columns="stackColumns"
              :row-key="(s: Stack) => s.name"
              :is-active="(s: Stack) => stackActive(s.name)"
              :default-sort="{ key: 'status', dir: 'asc' }"
              @select="(s: Stack) => toggleStack(s.name)"
            >
              <template #cell-name="{ row }">
                <AppIcon :candidates="iconCandidates(row)" :size="18" />
                {{ row.name }}
              </template>
              <template #cell-status="{ row }">
                <span class="badge" :class="`badge--${row.health}`">{{ stackBadgeLabel(row) }}</span>
              </template>
              <template #cell-running="{ row }">{{ row.running }}/{{ row.total }}</template>
              <template #cell-cpu="{ row }">{{ row.running ? pct(row.cpu) : '—' }}</template>
              <template #cell-mem="{ row }">{{ row.running ? formatBytes(row.mem) : '—' }}</template>
            </ListTable>
          </ErrorBoundary>
        </section>

        <!-- Stacks is the default landing view, so the flat list lives on its own tab -->
        <section v-if="hasContainers" v-show="sectionVisible('containers')" data-section="containers" class="section--container">
          <div class="section__head">
            <h2>Containers</h2>
            <ViewToggle v-model="containerView" label="Containers view" />
          </div>
          <ErrorBoundary label="containers" :reset-key="updatedAt">
            <div v-if="containerView === 'cards'" class="grid grid--datasets">
              <ContainerCard
                v-for="container in filteredContainers"
                :key="container.name"
                :container="container"
                :active="containerActive(container)"
                @select="toggleContainer(container.name)"
              />
            </div>
            <ListTable
              v-else
              caption="Containers"
              :rows="filteredContainers"
              :columns="containerColumns"
              :row-key="(c: Container) => c.name"
              :is-active="containerActive"
              :default-sort="{ key: 'name', dir: 'asc' }"
              @select="(c: Container) => toggleContainer(c.name)"
            >
              <template #cell-state="{ row }">
                <span class="badge" :class="memberBadge(row).cls">{{ memberBadge(row).label }}</span>
              </template>
              <template #cell-cpu="{ row }">{{ row.state === 'running' ? pct(row.cpu_percent) : '—' }}</template>
              <template #cell-mem="{ row }">{{ row.state === 'running' ? formatBytes(row.mem_used) : '—' }}</template>
            </ListTable>
          </ErrorBoundary>
        </section>
      </main>
    </div>

    <footer v-if="build" class="app__footer">
      <span :title="versionDetail(build)">NasWarden {{ versionLabel(build.version) }}</span>
      <span v-if="dockerNote" class="app__footer-docker" :title="dockerNote.title">&middot; Docker: {{ dockerNote.text }}</span>
      <span v-if="incusNote" class="app__footer-docker" :title="incusNote.title">&middot; Incus: {{ incusNote.text }}</span>
    </footer>

    <DetailDrawer
      :open="selected !== null"
      :docked="wide"
      :title="drawerTitle"
      :back="drawerBack"
      @close="select(null)"
      @back="drawerBack && openStack(drawerBack)"
    >
      <template v-if="selected?.kind === 'stack'" #title-icon>
        <AppIcon :candidates="iconCandidates(selected.data)" :size="22" />
      </template>
      <template v-else-if="selected?.kind === 'vm'" #title-icon>
        <AppIcon :candidates="vmIconCandidates(selected.data)" :size="22" />
      </template>
      <template v-else-if="selected?.kind === 'container'" #title-icon>
        <AppIcon :candidates="containerIconCandidates(selected.data)" :size="22" />
      </template>
      <ErrorBoundary label="the details" :reset-key="`${updatedAt}:${drawerTitle}`">
        <ServerDetails v-if="selected?.kind === 'server'" :server="selected.data" />
        <PoolDetails v-else-if="selected?.kind === 'pool'" :pool="selected.data" :replications="replications" />
        <DatasetDetails v-else-if="selected?.kind === 'dataset'" :dataset="selected.data" />
        <VMDetails v-else-if="selected?.kind === 'vm'" :vm="selected.data" />
        <DiskDetails v-else-if="selected?.kind === 'disk'" :disk="selected.data" />
        <StackDetails
          v-else-if="selected?.kind === 'stack'"
          :stack="selected.data"
          @open-container="(name: string) => openContainer(name, selected?.kind === 'stack' ? selected.data.name : undefined)"
        />
        <ContainerDetails
          v-else-if="selected?.kind === 'container'"
          :container="selected.data"
          @open-stack="openStack"
        />
        <AlertsDetails
          v-else-if="selected?.kind === 'alerts'"
          :alerts="selected.data"
        />
        <ProtectionDetails v-else-if="selected?.kind === 'protection'" :task="selected.data" />
        <ServiceDetails
          v-else-if="selected?.kind === 'service'"
          :service="selected.data"
          :shares="sharesOf(shares, selected.data.name)"
          :pools="pools"
        />
      </ErrorBoundary>
    </DetailDrawer>
  </div>
</template>

<style scoped>
.app {
  /* Full width: a fixed 1400px column left ~260px of dead space each side on a
     1920 screen and made the page read like a phone app. */
  padding: 1.25rem clamp(1rem, 2vw, 2.5rem);
  transition: padding-right 0.25s ease;
}
/* Where view transitions exist, select() animates the cards instead; a
   padding transition on top would reflow the grids on every frame. */
@supports (view-transition-name: none) {
  .app {
    transition: none;
  }
}

/* The detail panel is docked beside the content on wide screens */
.app--docked-open {
  padding-right: calc(420px + 1.5rem);
}

@media (prefers-reduced-motion: reduce) {
  .app {
    transition: none;
  }
}

.app__topbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding-bottom: 0.9rem;
  margin-bottom: 1.1rem;
  border-bottom: 1px solid var(--border);
}

.app__brand {
  display: flex;
  align-items: center;
  gap: 0.6rem;
}

.app__logo {
  width: 28px;
  height: 28px;
}

.app__topbar h1 {
  font-size: 1.5rem;
  font-family: ui-monospace, monospace;
  margin: 0;
}

.app__search {
  margin: 0 1rem;
}

.topbar-actions {
  display: flex;
  align-items: center;
  gap: 1rem;
}

.alert-pill {
  display: inline-flex;
  align-items: center;
  gap: 0.4rem;
  padding: 0.25rem 0.65rem;
  border-radius: 999px;
  font-size: 0.8rem;
  font-weight: 600;
  cursor: pointer;
  transition: all 0.15s ease;
  font-family: inherit;
  border: 1px solid transparent;
}

.alert-pill__icon {
  width: 14px;
  height: 14px;
}

.alert-pill--critical {
  background: rgb(var(--red-rgb) / 0.15);
  color: var(--crit-t);
  border-color: rgb(var(--red-rgb) / 0.35);
}

.alert-pill--critical:hover {
  background: rgb(var(--red-rgb) / 0.25);
}

.alert-pill--warning {
  background: rgb(var(--yellow-rgb) / 0.15);
  color: var(--warn-t);
  border-color: rgb(var(--yellow-rgb) / 0.35);
}

.alert-pill--warning:hover {
  background: rgb(var(--yellow-rgb) / 0.25);
}

.alert-pill--info {
  background: rgb(var(--blue-rgb) / 0.15);
  color: var(--info-t);
  border-color: rgb(var(--blue-rgb) / 0.35);
}

.alert-pill--info:hover {
  background: rgb(var(--blue-rgb) / 0.25);
}

.conn-group {
  display: flex;
  align-items: baseline;
  gap: 0.75rem;
}

.conn__age {
  font-size: 0.8rem;
  color: var(--text-dim);
  font-variant-numeric: tabular-nums;
}

.conn.conn--stale {
  color: var(--warn-t);
}

.conn {
  font-size: 0.8rem;
  color: var(--text-dim);
}

.conn--live::before {
  content: '●';
  color: var(--ok);
  margin-right: 0.4rem;
}

.conn:not(.conn--live)::before {
  content: '●';
  color: var(--warn);
  margin-right: 0.4rem;
}

.app__footer-docker {
  margin-left: 0.4em;
}
.app__footer {
  margin-top: 2rem;
  padding-top: 1rem;
  border-top: 1px solid var(--border);
  font-size: 0.75rem;
  color: var(--text-dim);
  text-align: center;
}

.app__layout {
  display: flex;
  gap: 2rem;
  align-items: flex-start;
}

.rail {
  flex: 0 0 150px;
  display: flex;
  flex-direction: column;
  gap: 0.35rem;
  position: sticky;
  top: 1.5rem;
}

.rail__item {
  display: flex;
  align-items: center;
  gap: 0.6rem;
  background: transparent;
  border: 1px solid transparent;
  color: var(--text-dim);
  padding: 0.55rem 0.75rem;
  border-radius: 8px;
  font-size: 0.85rem;
  cursor: pointer;
  text-align: left;
  width: 100%;
  font-family: inherit;
}

.rail__item svg {
  width: 16px;
  height: 16px;
  flex-shrink: 0;
}

.rail__badge {
  margin-left: auto;
  font-size: 0.7rem;
  font-weight: 700;
  line-height: 1;
  padding: 0.15rem 0.45rem;
  border-radius: 999px;
  font-variant-numeric: tabular-nums;
  flex-shrink: 0;
}

.rail__badge--warn {
  background: var(--warn-bright);
  color: #111;
}

.rail__badge--crit {
  background: var(--crit);
  color: #fff;
}

.rail__item.active {
  background: var(--card-bg);
  border-color: var(--border);
  color: var(--text);
}

/* The scroll hint must not look like a selection: no fill, just a tinted icon
   and a thin marker in the section's colour. */
.rail__item.scroll-active {
  color: var(--text);
  box-shadow: inset 2px 0 0 var(--rail-accent, var(--border));
}
/* The selected item is neutral; it no longer takes the section's type colour. */
.rail__item { --rail-accent: var(--text); }

.app__content {
  flex: 1;
  min-width: 0;
}

section {
  margin-bottom: 1.5rem;
}

.banner {
  display: flex;
  flex-direction: column;
  gap: 0.25rem;
  margin: 0 0 1rem;
  padding: 0.75rem 1rem;
  border: 1px solid color-mix(in srgb, var(--crit-t) 45%, transparent);
  border-left-width: 4px;
  border-radius: 8px;
  background: color-mix(in srgb, var(--crit-t) 10%, var(--card-bg));
  font-size: 0.9rem;
  overflow-wrap: anywhere;
}
.banner strong {
  color: var(--crit-t);
}
.banner__hint {
  color: var(--text-dim);
}

.section__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 1rem;
  margin: 0 0 0.75rem;
}
.section__head h2 {
  margin: 0;
}
.section--stack {
  --accent: var(--stack);
}
.section--container {
  --accent: var(--container);
}
.section--disk,
.section--protection {
  --accent: var(--pool);
}
.section__count {
  font-size: 0.8rem;
  color: var(--text-dim);
}
.section__count--crit {
  color: var(--crit-t);
  font-weight: 600;
}
.section__count--warn {
  color: var(--warn-t);
  font-weight: 600;
}
.section__count--ok {
  color: var(--ok-t);
}

.chips {
  display: flex;
  flex-wrap: wrap;
  gap: 0.6rem;
  margin-bottom: 0.8rem;
}
.chip {
  background: var(--card-bg);
  border: 1px solid var(--border);
  border-radius: 10px;
  padding: 0.5rem 0.8rem;
  font-size: 0.8rem;
  color: var(--text-dim);
}
.chip__label {
  display: block;
}
.chip b {
  display: block;
  color: var(--text);
  font-size: 1.15rem;
  font-variant-numeric: tabular-nums;
}
.chip b.t-ok {
  color: var(--ok-t);
}
.chip b.t-warn {
  color: var(--warn-t);
}
.chip__unit {
  color: var(--text-dim);
  font-size: 0.8rem;
  font-weight: 400;
}

section h2 {
  font-size: 0.95rem;
  font-weight: 600;
  color: var(--text-dim);
  text-transform: uppercase;
  letter-spacing: 0.04em;
  margin: 0 0 0.75rem;
}

.grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(250px, 1fr));
  gap: 0.75rem;
}

.grid--datasets {
  grid-template-columns: repeat(auto-fill, minmax(210px, 1fr));
}

/* Pool cards differ a lot in content (replication lines): keep their own height */
[data-section='pools'] .grid {
  align-items: start;
}

/* Overview (All): the server and the pools share one row on a wide screen,
   so the health of the whole box fits in the first screenful. */
@media (min-width: 1500px) {
  .app__content--overview {
    display: grid;
    grid-template-columns: minmax(0, 5fr) minmax(0, 7fr);
    column-gap: 1.5rem;
    align-items: start;
  }
  .app__content--overview > section {
    grid-column: 1 / -1;
  }
  .app__content--overview > section[data-section='server'] {
    grid-column: 1;
    grid-row: 1;
  }
  .app__content--overview > section[data-section='pools'] {
    grid-column: 2;
    grid-row: 1;
  }
}

/* VM cards carry OS + hardware pills + port on one line: give them room */
.grid--vms {
  grid-template-columns: repeat(auto-fill, minmax(300px, 1fr));
}

.empty {
  color: var(--text-dim);
  font-size: 0.9rem;
}

@media (max-width: 700px) {
  .app__topbar {
    flex-wrap: wrap;
    row-gap: 0.75rem;
  }
  .topbar-actions {
    flex-wrap: wrap; /* alert pill, age, live and theme switch no longer overflow a 320px screen */
    row-gap: 0.5rem;
    max-width: 100%;
  }
  .app__search {
    order: 3;
    flex-basis: 100%;
    max-width: none;
    margin: 0;
  }
  .app__layout {
    flex-direction: column;
    align-items: stretch; /* otherwise a wide table stretches the whole page */
  }
  .rail {
    flex: none;
    flex-direction: row;
    position: static;
    width: 100%;
    overflow-x: auto;
    padding-bottom: 0.25rem;
  }
  .rail__item {
    flex: 0 0 auto;
    width: auto;
    white-space: nowrap;
  }
  .rail__item.scroll-active {
    box-shadow: inset 0 -2px 0 var(--rail-accent, var(--border)); /* the rail is a row of tabs here */
  }
}
</style>
