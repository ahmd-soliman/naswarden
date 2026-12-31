import { onBeforeUnmount, onMounted, ref } from 'vue'

export interface Scan {
  function: string
  state: string
  errors: number
}

export interface VdevChild {
  disk: string
  status: string
  read_errors: number
  write_errors: number
  checksum_errors: number
  temperature_c?: number | null
  standby?: boolean
}

export interface Vdev {
  name: string
  type: string
  status: string
  children: VdevChild[]
}

export interface Pool {
  name: string
  status: string
  healthy: boolean
  warning: boolean
  size: number
  allocated: number
  free: number
  // Usable space from the pool's root dataset (what files can use). Absent when
  // the backend could not read it; size/allocated above are the zpool's raw figures.
  usable_size?: number
  usable_used?: number
  usable_available?: number
  scan: Scan | null
  fragmentation: string
  vdevs: Vdev[]
}

export interface Dataset {
  name: string
  used: number
  quota: number
  quota_source: 'quota' | 'refquota'
  mountpoint: string
  compression: string
  compress_ratio: string
  recordsize: string
  encrypted: boolean
  used_by_snapshots: number
}

export interface Mount {
  type: string // "bind" | "volume" | "tmpfs"
  source: string
  destination: string
  read_only: boolean
}

export interface NetworkIP {
  name: string
  ip: string
}

export interface Container {
  name: string
  image: string
  state: string // "running", "exited", ...
  status: string // human-readable, e.g. "Up 12 minutes (healthy)"
  cpu_percent: number
  mem_used: number
  mem_limit: number
  started_at: string
  restart_policy: string
  command: string
  mounts: Mount[]
  networks: NetworkIP[]
  ports: string[]
  stack: string // compose project, '' for a loose container
  compose_file: string
  icon: string // optional `naswarden.icon` label override
  exit_code: number // last exit code, meaningful once stopped
  oom_killed?: boolean // true if terminated by kernel OOM killer
  optional?: boolean // true if labeled naswarden.ignore or naswarden.optional
}

export interface Interface {
  name: string
  type: string // "PHYSICAL" | "BRIDGE" | ...
  link_state: string
  speed: string
  speed_mbps: number // 0 if unknown
  addresses: string[]
  rx_kbps?: number // live rate, kilobits/s (last-minute average)
  tx_kbps?: number
}

export interface Disk {
  name: string
  model: string
  serial: string
  size: number
  type: string // "HDD" | "SSD"
  rotation_rate?: number
  bus?: string
  pool: string // '' if not in a pool
  vdev?: string
  status: string // pool member state (ONLINE, DEGRADED, ...), '' for non-members
  temp_c?: number
  standby: boolean
  temp_7d_min?: number
  temp_7d_avg?: number
  temp_7d_max?: number
  read_bytes?: number // ZFS counters since the pool was imported
  write_bytes?: number
  read_bytes_per_sec?: number // rate between the last two refreshes
  write_bytes_per_sec?: number
  read_errors: number
  write_errors: number
  checksum_errors: number
}

export interface ServerInfo {
  hostname: string
  version: string
  uptime_seconds: number
  cpu_percent: number
  mem_used: number
  mem_total: number
  load_percent_1: number
  load_percent_5: number
  load_percent_15: number
  arc_bytes: number
  interfaces: Interface[]
  cpu_model: string
  cores: number
  physical_cores: number
  cpu_temp_c: number
  net_rx_kbps?: number // total over physical interfaces, kilobits/s
  net_tx_kbps?: number
  update?: UpdateInfo // absent until TrueNAS has been asked, or when it cannot reach its update server
}

export interface UpdateInfo {
  available: boolean
  version?: string
  release_notes_url?: string
  apps_with_updates: number // catalog apps only; Docker containers are not counted
  checked_at: number // unix seconds
}

export interface VM {
  name: string
  type: string // "virtual-machine" | "container"
  manager: 'incus' | 'truenas'
  status: string // "Running" | "Stopped" | ...
  status_code: number
  is_vm: boolean
  os: string
  kernel?: string
  arch?: string
  cpu_cores: number
  cpu_percent: number
  mem_used: number
  mem_total: number
  disk_used: number
  disk_total: number
  disk_pool: string
  ipv4: string[]
  mac?: string
  bridge?: string
  started_at?: string
  auto_start: boolean
  config?: Record<string, string>
  display_port?: number
  web_port?: number
  passthrough?: string[]
  // Running, but the source reports no CPU or memory usage (Incus VMs read
  // through the TrueNAS API): cpu_percent and mem_used are unknown, not 0.
  usage_unreported?: boolean
}

// How Incus instances are read: through the TrueNAS API with the read-only
// key, or straight from the Incus API with a client certificate.
// 'truenas-containers' is TrueNAS 27, whose containers are not Incus.
export type IncusVia = 'truenas-api' | 'incus-api' | 'truenas-containers'

export interface Alert {
  id: string
  uuid?: string
  level: string // "CRITICAL" | "ERROR" | "WARNING" | "INFO"
  source: string
  klass: string
  formatted: string
  text?: string
  datetime: number // Unix seconds
  dismissed: boolean
}

export interface ReplicationTask {
  id: number
  name: string
  direction: string
  transport: string
  source_datasets: string[]
  target_dataset: string
  target_pool: string
  source_pools: string[]
  state: string
  job_state?: string
  progress_percent?: number
  progress_description?: string
  last_snapshot?: string
  time_started?: number
  time_finished?: number
  duration_seconds?: number
  enabled: boolean
}

// A periodic snapshot, Cloud Sync, Rsync or TrueCloud backup task. The backend
// computes `state`; names, paths and remotes are shown here but never exported
// as metrics.
export interface ProtectionTask {
  kind: 'snapshot' | 'cloudsync' | 'rsync' | 'cloud_backup'
  id: number
  name: string
  source: string // dataset or local path covered
  remote?: string
  direction?: string // "PUSH" | "PULL"
  schedule?: string // cron fields "m h dom mon dow"
  window?: string // snapshot tasks: "08:00-18:00", when not all day
  retention?: string // snapshot: "2 WEEK"; backup: "last 7"
  recursive?: boolean
  exclude: string[]
  enabled: boolean
  state: 'OK' | 'RUNNING' | 'FAILED' | 'NEVER' | 'DISABLED' | 'UNKNOWN'
  overdue: boolean // last run fine, but a scheduled run since then is missing
  progress_percent?: number
  progress_description?: string
  error?: string
  last_snapshot?: string
  time_started?: number
  time_finished?: number
  duration_seconds?: number
}

// A TrueNAS service that is enabled or running (the backend drops the rest).
export interface Service {
  name: string // middleware name: "cifs", "nfs", "ssh", ...
  state: string // "RUNNING" | "STOPPED"
  enable: boolean // start on boot
  problem: boolean // enabled but not running
}

export interface Share {
  service: string // the Service.name it belongs to: "cifs" | "nfs"
  name: string
  path: string // '' when TrueNAS gave none
  enabled: boolean
  read_only: boolean
  locked?: boolean // its dataset is locked, so it cannot be served
}

// Whether and how NasWarden reads Docker, fixed at backend startup:
// - off: nothing configured or mounted (the "Docker not connected" card)
// - on: access says how (shown in the footer) -- socket (full access),
//   proxy (DOCKER_PROXY_URL), api (DOCKER_HOST over the network)
// - error: configured but unusable; error says why (e.g. a missing group)
export interface DockerStatus {
  state: 'off' | 'on' | 'error'
  access?: 'socket' | 'proxy' | 'api'
  error?: string
}

interface ErrorMessage {
  type: 'error'
  message: string // why the core TrueNAS data could not be refreshed
  hint?: string // the likely fix, when the backend recognises the error
}

interface StateMessage {
  type: 'state'
  updated_at?: number // unix seconds the backend took this snapshot
  stale_sources?: string[] // sources whose data is the previous snapshot (refresh failed)
  server: ServerInfo | null
  pools: Pool[] | null
  datasets: Dataset[] | null
  containers: Container[] | null
  vms: VM[] | null
  disks?: Disk[] | null
  alerts?: Alert[] | null
  replications?: ReplicationTask[] | null
  services?: Service[] | null // absent from backends older than the services source
  shares?: Share[] | null
  protection?: ProtectionTask[] | null // absent from backends older than data protection
  docker?: DockerStatus // absent from backends older than 1.1.0
  incus_via?: IncusVia // absent from backends older than the TrueNAS API path
}

// Connects to naswarden's /ws endpoint and keeps `pools`/`datasets`
// reactive and up to date. Reconnects with backoff on disconnect -- the
// backend pushes on its own schedule and replays the last known state to
// new/reconnecting clients, so a dropped connection is recoverable
// without losing state for long.
export function usePoolSocket() {
  const server = ref<ServerInfo | null>(null)
  const pools = ref<Pool[]>([])
  const datasets = ref<Dataset[]>([])
  const containers = ref<Container[]>([])
  const vms = ref<VM[]>([])
  const disks = ref<Disk[]>([])
  const alerts = ref<Alert[]>([])
  const replications = ref<ReplicationTask[]>([])
  const services = ref<Service[]>([])
  const shares = ref<Share[]>([])
  const protection = ref<ProtectionTask[]>([])
  const connected = ref(false)
  const updatedAt = ref<number | null>(null)
  const serverError = ref<string | null>(null)
  const serverHint = ref<string | null>(null)
  const docker = ref<DockerStatus | null>(null)
  const incusVia = ref<IncusVia | null>(null)
  const staleSources = ref<string[]>([])

  let socket: WebSocket | null = null
  let retryDelayMs = 1000

  function apply(msg: StateMessage | ErrorMessage) {
    if (msg.type === 'error') {
      serverError.value = msg.message
      serverHint.value = msg.hint || null
    } else if (msg.type === 'state') {
      serverError.value = null
      serverHint.value = null
      docker.value = msg.docker ?? null
      incusVia.value = msg.incus_via ?? null
      server.value = msg.server
      // ?? []: an older backend sent null for an empty list, which blanked
      // the page (datasets on a TrueNAS without quotas).
      pools.value = msg.pools ?? []
      datasets.value = msg.datasets ?? []
      containers.value = msg.containers ?? []
      vms.value = msg.vms ?? []
      disks.value = msg.disks ?? []
      alerts.value = msg.alerts ?? []
      replications.value = msg.replications ?? []
      services.value = msg.services ?? []
      shares.value = msg.shares ?? []
      protection.value = msg.protection ?? []
      updatedAt.value = msg.updated_at ?? null
      staleSources.value = msg.stale_sources ?? []
    }
  }

  // Static live demo (npm run build:demo): play the made-up state in the
  // browser instead of connecting to a backend. Dead code in normal builds.
  let demoTimer: ReturnType<typeof setInterval> | undefined
  async function startDemo() {
    const { demoState } = await import('../../scripts/demo-state.mjs')
    const push = () => apply(demoState() as StateMessage)
    connected.value = true
    push()
    demoTimer = setInterval(push, 2000)
  }

  function connect() {
    const protocol = window.location.protocol === 'https:' ? 'wss:' : 'ws:'
    socket = new WebSocket(`${protocol}//${window.location.host}/ws`)

    socket.onopen = () => {
      connected.value = true
      retryDelayMs = 1000
    }

    socket.onmessage = (event) => apply(JSON.parse(event.data) as StateMessage | ErrorMessage)

    socket.onclose = () => {
      connected.value = false
      setTimeout(connect, retryDelayMs)
      retryDelayMs = Math.min(retryDelayMs * 2, 30_000)
    }

    socket.onerror = () => {
      socket?.close()
    }
  }

  onMounted(import.meta.env.VITE_DEMO ? startDemo : connect)
  onBeforeUnmount(() => {
    socket?.close()
    clearInterval(demoTimer)
  })

  return {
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
  }
}
