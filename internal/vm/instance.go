package vm

import (
	"sort"
	"strconv"
	"strings"
)

// Instance is a virtual machine or container managed by Incus or TrueNAS.
type Instance struct {
	Name        string            `json:"name"`
	Type        string            `json:"type"`                   // "virtual-machine" or "container"
	Manager     string            `json:"manager"`                // "incus" | "truenas"
	Status      string            `json:"status"`                 // "Running", "Stopped", "Frozen", etc.
	StatusCode  int               `json:"status_code"`            // 103 (Running), 102 (Stopped)
	IsVM        bool              `json:"is_vm"`                  // true for KVM virtual-machine, false for LXC container
	OS          string            `json:"os"`                     // e.g. "Windows 10 (22H2)", "Ubuntu 24.04"
	Kernel      string            `json:"kernel,omitempty"`       // e.g. "6.8.0-139-generic"
	Arch        string            `json:"arch,omitempty"`         // e.g. "x86_64"
	CPUCores    int               `json:"cpu_cores"`              // Configured or detected vCPU count
	CPUPercent  float64           `json:"cpu_percent"`            // Live CPU % calculated between refresh intervals
	MemUsed     int64             `json:"mem_used"`               // Live memory bytes used
	MemTotal    int64             `json:"mem_total"`              // Memory limit or total bytes allocated
	DiskUsed    int64             `json:"disk_used"`              // Root disk zvol bytes used
	DiskTotal   int64             `json:"disk_total"`             // Root disk zvol capacity bytes
	DiskPool    string            `json:"disk_pool"`              // ZFS pool backing root disk (e.g. "fast")
	IPv4        []string          `json:"ipv4"`                   // Guest LAN IPv4 addresses
	MAC         string            `json:"mac,omitempty"`          // Primary network MAC address
	Bridge      string            `json:"bridge,omitempty"`       // Parent network bridge (e.g. "br0")
	StartedAt   string            `json:"started_at,omitempty"`   // RFC3339 timestamp
	AutoStart   bool              `json:"auto_start"`             // Whether instance is configured for auto-start on boot
	Config      map[string]string `json:"config,omitempty"`       // Config details (limits, bootloader, devices)
	DisplayPort int               `json:"display_port,omitempty"` // SPICE/VNC native port (e.g. 5901)
	WebPort     int               `json:"web_port,omitempty"`     // SPICE/VNC web port (e.g. 5902)
	Passthrough []string          `json:"passthrough,omitempty"`  // PCI passthrough devices (e.g. ["NVIDIA GeForce GTX 1050 Ti"])
	// UsageUnreported: running, but the source reports no CPU or memory
	// usage (Incus VMs through the TrueNAS API), so CPUPercent and MemUsed
	// are unknown, not zero.
	UsageUnreported bool `json:"usage_unreported,omitempty"`
}

// Sort orders instances the way every view wants them: KVM VMs before LXC
// containers, then by manager, then by name.
func Sort(instances []Instance) {
	sort.Slice(instances, func(i, j int) bool {
		a, b := instances[i], instances[j]
		if a.IsVM != b.IsVM {
			return a.IsVM
		}
		if a.Manager != b.Manager {
			return a.Manager < b.Manager
		}
		return a.Name < b.Name
	})
}

// ParseCPUCores reads an Incus CPU limit ("4", "0-3", "0,2,4") as a vCPU
// count, or 0 when unset or unparsable.
func ParseCPUCores(val string) int {
	val = strings.TrimSpace(val)
	if val == "" {
		return 0
	}
	if n, err := strconv.Atoi(val); err == nil {
		return n
	}
	if strings.Contains(val, "-") {
		parts := strings.SplitN(val, "-", 2)
		if len(parts) == 2 {
			start, err1 := strconv.Atoi(strings.TrimSpace(parts[0]))
			end, err2 := strconv.Atoi(strings.TrimSpace(parts[1]))
			if err1 == nil && err2 == nil && end >= start {
				return end - start + 1
			}
		}
	}
	if strings.Contains(val, ",") {
		return len(strings.Split(val, ","))
	}
	return 0
}
