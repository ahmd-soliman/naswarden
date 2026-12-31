package truenas

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ahmd-soliman/naswarden/internal/vm"
)

// Incus instances through the TrueNAS middleware (virt.instance.query), so
// they need only the Readonly Admin API key (role VIRT_INSTANCE_READ) and no
// Incus client certificate, which on Incus 6.0 cannot be made read-only.
//
// Live CPU and memory come from the virt.instance.metrics subscription. On
// TrueNAS 25.10.7 it reports containers only: VMs show status and limits
// without usage, and no instance reports disk usage. INCUS_URL (the Incus
// API with a certificate) is still the way to get those.
//
// TrueNAS 27 has no virt API; its LXC containers are read in container.go.

type rawVirtInstance struct {
	Name        string         `json:"name"`
	Type        string         `json:"type"`   // "CONTAINER" or "VM"
	Status      string         `json:"status"` // "RUNNING", "STOPPED", "FROZEN", ...
	CPU         *string        `json:"cpu"`    // limits.cpu: "4", "0-3", or null
	Memory      *int64         `json:"memory"` // limit in bytes, or null
	Autostart   bool           `json:"autostart"`
	Aliases     []rawVirtAlias `json:"aliases"`
	Image       rawVirtImage   `json:"image"`
	StoragePool string         `json:"storage_pool"`
}

type rawVirtAlias struct {
	Type    string `json:"type"` // "INET" or "INET6"
	Address string `json:"address"`
}

type rawVirtImage struct {
	Architecture string `json:"architecture"`
	Description  string `json:"description"`
	OS           string `json:"os"`
	Release      string `json:"release"`
}

// virtSample is one instance's figures from a metrics event.
type virtSample struct {
	CPU struct {
		User   float64 `json:"cpu_user_percentage"`
		System float64 `json:"cpu_system_percentage"`
	} `json:"cpu"`
	MemUsage struct {
		RAMMiB float64 `json:"mem_usage_ram_mib"`
	} `json:"mem_usage"`
	MemLimit struct {
		AvailableMiB float64 `json:"mem_usage_limit_available_mib"`
		UsedMiB      float64 `json:"mem_usage_limit_used_mib"`
	} `json:"mem_usage_limit"`
}

// virtMetricsMaxAge is how long a metrics event stays usable. Events arrive
// every couple of seconds; older figures mean the stream stopped.
const virtMetricsMaxAge = 30 * time.Second

// VirtMetrics collects the virt.instance.metrics stream (container.metrics on
// TrueNAS 27) between refreshes.
// Each event is a two-second CPU reading, and container CPU is bursty (200%
// one event, 1% the next), so CPU is the average of every event since the
// last refresh, like the Incus API path's counter delta over the same span.
// Memory is the latest reading.
type VirtMetrics struct {
	mu     sync.Mutex
	latest map[string]virtSample
	cpuSum map[string]float64
	cpuN   map[string]int
	at     time.Time
	now    func() time.Time
}

// virtUsage is one instance's usage over a refresh interval.
type virtUsage struct {
	cpuPerCore float64 // average, 100 = one core busy
	memMiB     float64
	limitMiB   float64 // used + available, for instances without a memory limit
}

// NewVirtMetrics subscribes c to the instance metrics of either API. A release
// has only one of the two events and refuses or never sends the other, which
// the client ignores.
func NewVirtMetrics(c *Client) *VirtMetrics {
	m := newVirtMetrics(time.Now)
	c.Subscribe("virt.instance.metrics", m.update)
	c.Subscribe("container.metrics", m.update)
	return m
}

func newVirtMetrics(now func() time.Time) *VirtMetrics {
	return &VirtMetrics{cpuSum: map[string]float64{}, cpuN: map[string]int{}, now: now}
}

func (m *VirtMetrics) update(fields json.RawMessage) {
	var samples map[string]virtSample
	if json.Unmarshal(fields, &samples) != nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	now := m.now()
	if now.Sub(m.at) > virtMetricsMaxAge {
		// The stream resumed after a gap (TrueNAS restart, say): readings
		// from before it do not belong in this average.
		clear(m.cpuSum)
		clear(m.cpuN)
	}
	m.latest, m.at = samples, now
	for name, s := range samples {
		m.cpuSum[name] += s.CPU.User + s.CPU.System
		m.cpuN[name]++
	}
}

// take returns each instance's usage since the previous take and starts a
// new interval. It returns nil when the stream has stopped.
func (m *VirtMetrics) take() map[string]virtUsage {
	if m == nil {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.now().Sub(m.at) > virtMetricsMaxAge {
		return nil
	}
	usage := make(map[string]virtUsage, len(m.latest))
	for name, s := range m.latest {
		u := virtUsage{
			memMiB:   s.MemUsage.RAMMiB,
			limitMiB: s.MemLimit.UsedMiB + s.MemLimit.AvailableMiB,
		}
		if n := m.cpuN[name]; n > 0 {
			u.cpuPerCore = m.cpuSum[name] / float64(n)
		} else {
			u.cpuPerCore = s.CPU.User + s.CPU.System
		}
		usage[name] = u
	}
	clear(m.cpuSum)
	clear(m.cpuN)
	return usage
}

// ListVirtInstances lists Incus instances through the TrueNAS middleware. A
// TrueNAS release without the virt API fails with an error matching
// ErrNoMethod. metrics may be nil.
func ListVirtInstances(ctx context.Context, c *Client, metrics *VirtMetrics) ([]vm.Instance, error) {
	raw, err := c.Call(ctx, "virt.instance.query", []any{})
	if err != nil {
		return nil, err
	}
	var rows []rawVirtInstance
	if err := json.Unmarshal(raw, &rows); err != nil {
		return nil, fmt.Errorf("virt.instance.query: decode: %w", err)
	}
	usage := metrics.take()
	instances := make([]vm.Instance, 0, len(rows))
	for _, r := range rows {
		instances = append(instances, virtInstance(r, usage))
	}
	vm.Sort(instances)
	return instances, nil
}

func virtInstance(r rawVirtInstance, usage map[string]virtUsage) vm.Instance {
	inst := vm.Instance{
		Name:      r.Name,
		Type:      "container",
		Manager:   "incus", // same backend as INCUS_URL, so metrics and UI do not change
		IsVM:      r.Type == "VM",
		AutoStart: r.Autostart,
		Arch:      r.Image.Architecture,
		DiskPool:  r.StoragePool,
		IPv4:      []string{},
		Config:    map[string]string{},
	}
	if inst.IsVM {
		inst.Type = "virtual-machine"
	}

	// Incus's own status names and codes, as the Incus API reports them.
	switch strings.ToUpper(r.Status) {
	case "RUNNING":
		inst.Status, inst.StatusCode = "Running", 103
	case "STOPPED":
		inst.Status, inst.StatusCode = "Stopped", 102
	case "FROZEN":
		inst.Status, inst.StatusCode = "Frozen", 110
	default:
		inst.Status = titleCase(r.Status)
	}

	if r.CPU != nil {
		inst.CPUCores = vm.ParseCPUCores(*r.CPU)
		inst.Config["limits.cpu"] = *r.CPU
	}
	if r.Memory != nil && *r.Memory > 0 {
		inst.MemTotal = *r.Memory
	}

	switch {
	case r.Image.Description != "":
		inst.OS = r.Image.Description
	case r.Image.OS != "":
		inst.OS = strings.TrimSpace(r.Image.OS + " " + r.Image.Release)
	}

	for _, a := range r.Aliases {
		if a.Type == "INET" && guestIPv4(a.Address) {
			inst.IPv4 = append(inst.IPv4, a.Address)
		}
	}

	if inst.StatusCode == 103 {
		u, ok := usage[r.Name]
		if !ok {
			// VMs are never in the metrics stream; a container is missing
			// only until the stream's first event or while it is down.
			inst.UsageUnreported = true
			return inst
		}
		inst.CPUPercent = virtCPUPercent(u.cpuPerCore, inst.CPUCores)
		inst.MemUsed = int64(u.memMiB * 1024 * 1024)
		if inst.MemTotal == 0 {
			inst.MemTotal = int64(u.limitMiB * 1024 * 1024)
		}
	}
	return inst
}

// virtCPUPercent turns the middleware's per-core percentage (100 = one core
// busy) into a share of the instance's vCPUs, like the Incus API path.
func virtCPUPercent(perCore float64, cores int) float64 {
	if cores > 0 {
		perCore /= float64(cores)
	}
	return math.Round(perCore*10) / 10
}

// guestIPv4 reports whether addr is the guest's own IPv4 address. The
// middleware lists the addresses of every interface without its name, so the
// Incus API path's filter by name (docker*, br-*, cni*, flannel*) cannot be
// used. Instead it drops the ranges such software takes by default: Docker's
// bridge pools 172.17-172.31 (172.16 is left alone, LANs use it) and the
// k3s/flannel pod network 10.42.0.0/16.
func guestIPv4(addr string) bool {
	ip := net.ParseIP(addr).To4()
	switch {
	case ip == nil, ip.IsLoopback(), ip.IsLinkLocalUnicast():
		return false
	case ip[0] == 172 && ip[1] >= 17 && ip[1] <= 31:
		return false
	case ip[0] == 10 && ip[1] == 42:
		return false
	}
	return true
}

// VirtSource lists instances through the middleware for the refresh loop:
// Incus instances where TrueNAS has the virt API, LXC containers where it has
// the container API (TrueNAS 27). With neither it turns itself off and reports
// no instances, instead of a failed source on every refresh.
type VirtSource struct {
	client  *Client
	metrics *VirtMetrics
	off     atomic.Bool

	containers atomic.Bool // the last listing came from the container API
}

// Containers reports whether the last successful listing was of TrueNAS 27
// containers rather than Incus instances.
func (s *VirtSource) Containers() bool { return s.containers.Load() }

// NewVirtSource subscribes to instance metrics and returns the source.
func NewVirtSource(c *Client) *VirtSource {
	return &VirtSource{client: c, metrics: NewVirtMetrics(c)}
}

// ListInstances asks for the virt API first on every call, so an upgrade of
// TrueNAS while NasWarden runs elsewhere needs no restart.
func (s *VirtSource) ListInstances(ctx context.Context) ([]vm.Instance, error) {
	if s.off.Load() {
		return []vm.Instance{}, nil
	}
	instances, err := ListVirtInstances(ctx, s.client, s.metrics)
	if errors.Is(err, ErrNoMethod) {
		instances, err = ListContainers(ctx, s.client, s.metrics)
		if err == nil {
			s.containers.Store(true)
		}
	} else if err == nil {
		s.containers.Store(false)
	}
	if errors.Is(err, ErrNoMethod) {
		s.off.Store(true)
		slog.Info("this TrueNAS has neither the virt nor the container API; instances are not listed (set INCUS_URL to read Incus directly)")
		return []vm.Instance{}, nil
	}
	return instances, err
}
