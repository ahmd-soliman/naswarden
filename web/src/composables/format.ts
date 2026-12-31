export function formatBytes(bytes: number): string {
  const units = ['B', 'KB', 'MB', 'GB', 'TB']
  let value = bytes
  let unitIndex = 0
  while (value >= 1024 && unitIndex < units.length - 1) {
    value /= 1024
    unitIndex++
  }
  return `${value.toFixed(1)} ${units[unitIndex]}`
}

// Disk throughput, e.g. 1.8 MB/s (bytes per second, binary units like the rest of the UI).
export function formatRate(bytesPerSec: number): string {
  if (bytesPerSec < 1024) return `${Math.round(bytesPerSec)} B/s`
  return `${formatBytes(bytesPerSec)}/s`
}

// Network rate. netdata reports kilobits per second; show bits with SI prefixes.
export function formatBitrate(kbps: number): string {
  if (kbps >= 1_000_000) return `${(kbps / 1_000_000).toFixed(1)} Gb/s`
  if (kbps >= 1000) return `${(kbps / 1000).toFixed(1)} Mb/s`
  return `${kbps.toFixed(0)} kb/s`
}

// Drive capacity the way it is printed on the label (decimal: 24.0 TB, not 21.8 TiB).
export function formatCapacity(bytes: number): string {
  const units = ['B', 'KB', 'MB', 'GB', 'TB', 'PB']
  let value = bytes
  let unitIndex = 0
  while (value >= 1000 && unitIndex < units.length - 1) {
    value /= 1000
    unitIndex++
  }
  return `${value.toFixed(unitIndex === 0 ? 0 : 1)} ${units[unitIndex]}`
}

// A dataset or path split at its last "/": the part you recognise (leaf) and the
// path above it (parent, with its trailing slash, so parent + leaf is the name).
export function splitPath(name: string): { parent: string; leaf: string } {
  const i = name.lastIndexOf('/')
  if (i < 0 || i === name.length - 1) return { parent: '', leaf: name }
  return { parent: name.slice(0, i + 1), leaf: name.slice(i + 1) }
}

// Smooth green -> red for a temperature: hue 130 (green) at `lo` down to 0 (red) at `hi`.
export function tempColor(c: number, lo = 30, hi = 85): string {
  const t = Math.max(0, Math.min(1, (c - lo) / (hi - lo)))
  return `hsl(${Math.round(130 * (1 - t))} 75% 50%)`
}
export const tempPercent = (c: number, lo = 20, hi = 100) => Math.max(0, Math.min(100, ((c - lo) / (hi - lo)) * 100))

// Status tone for a usage percentage (memory, disk, CPU).
export const usageTone = (p: number): 'green' | 'yellow' | 'red' => (p >= 90 ? 'red' : p >= 70 ? 'yellow' : 'green')

// Tooltip for CPU and memory of a running instance whose source reports no
// usage: Incus VMs read through the TrueNAS API, or a container the metrics
// stream has not covered yet.
export const USAGE_UNREPORTED_TITLE =
  'No usage from the TrueNAS API. It reports none for Incus VMs (for those, set INCUS_URL and a client certificate); ' +
  'for containers it appears once the metrics stream delivers.'
