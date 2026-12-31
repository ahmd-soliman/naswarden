package truenas

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/ahmd-soliman/naswarden/internal/vm"
)

// LXC containers of TrueNAS 27 (container.query), which replace the Incus
// instances of the virt API. The Readonly Admin role includes CONTAINER_READ.
//
// Live CPU and memory come from the container.metrics subscription. Its
// samples have the same shape as virt.instance.metrics, keyed by the numeric
// container ID instead of the name. The API reports no guest address, OS or
// disk usage.

type rawContainer struct {
	ID        int                  `json:"id"`
	Name      string               `json:"name"`
	CPUSet    *string              `json:"cpuset"` // host CPU numbers ("4", "0,2-3"), or null
	Memory    *int64               `json:"memory"` // limit in MiB, or null
	Autostart bool                 `json:"autostart"`
	Dataset   string               `json:"dataset"` // root filesystem, "<pool>/..."
	Status    rawContainerStatus   `json:"status"`
	Devices   []rawContainerDevice `json:"devices"`
}

type rawContainerStatus struct {
	State string `json:"state"` // "RUNNING", "STOPPED", "SUSPENDED"
}

type rawContainerDevice struct {
	Attributes struct {
		Dtype     string `json:"dtype"` // "NIC", "FILESYSTEM", "GPU", "USB"
		MAC       string `json:"mac"`
		NICAttach string `json:"nic_attach"`
	} `json:"attributes"`
}

// ListContainers lists TrueNAS 27 LXC containers. A TrueNAS release without
// the container API fails with an error matching ErrNoMethod. metrics may be
// nil.
func ListContainers(ctx context.Context, c *Client, metrics *VirtMetrics) ([]vm.Instance, error) {
	raw, err := c.Call(ctx, "container.query", []any{})
	if err != nil {
		return nil, err
	}
	var rows []rawContainer
	if err := json.Unmarshal(raw, &rows); err != nil {
		return nil, fmt.Errorf("container.query: decode: %w", err)
	}

	// A container that is not pinned can use every host thread, so its CPU
	// share needs their number.
	hostThreads := 0
	for _, r := range rows {
		if r.Status.State == "RUNNING" && cpuSetSize(r.CPUSet) == 0 {
			if hostThreads, err = hostCPUThreads(ctx, c); err != nil {
				return nil, err
			}
			break
		}
	}

	usage := metrics.take()
	arp := readARP(arpPath)
	instances := make([]vm.Instance, 0, len(rows))
	for _, r := range rows {
		instances = append(instances, containerInstance(r, usage, arp, hostThreads))
	}
	vm.Sort(instances)
	return instances, nil
}

func hostCPUThreads(ctx context.Context, c *Client) (int, error) {
	raw, err := c.Call(ctx, "system.info", []any{})
	if err != nil {
		return 0, fmt.Errorf("system.info: %w", err)
	}
	var info systemInfoResponse
	if err := json.Unmarshal(raw, &info); err != nil {
		return 0, fmt.Errorf("system.info: decode: %w", err)
	}
	return int(info.Cores), nil
}

func containerInstance(r rawContainer, usage map[string]virtUsage, arp map[string][]string, hostThreads int) vm.Instance {
	inst := vm.Instance{
		Name:      r.Name,
		Type:      "container",
		Manager:   "incus", // as before TrueNAS 27, so metrics labels and UI do not change
		AutoStart: r.Autostart,
		CPUCores:  cpuSetSize(r.CPUSet),
		IPv4:      []string{},
		Config:    map[string]string{},
	}
	inst.DiskPool, _, _ = strings.Cut(r.Dataset, "/")
	if r.CPUSet != nil && *r.CPUSet != "" {
		inst.Config["cpuset"] = *r.CPUSet
	}
	if r.Memory != nil {
		inst.MemTotal = *r.Memory * 1024 * 1024
	}

	switch r.Status.State {
	case "RUNNING":
		inst.Status, inst.StatusCode = "Running", 103
	case "STOPPED":
		inst.Status, inst.StatusCode = "Stopped", 102
	case "SUSPENDED":
		inst.Status, inst.StatusCode = "Frozen", 110
	default:
		inst.Status = titleCase(r.Status.State)
	}

	var macs []string
	for _, d := range r.Devices {
		a := d.Attributes
		if a.Dtype != "NIC" {
			continue
		}
		if a.MAC != "" {
			macs = append(macs, a.MAC)
			if inst.MAC == "" {
				inst.MAC = a.MAC
			}
		}
		if inst.Bridge == "" {
			inst.Bridge = a.NICAttach
		}
	}

	if inst.StatusCode != 103 {
		return inst
	}
	inst.IPv4 = arpAddresses(arp, macs)

	u, ok := usage[strconv.Itoa(r.ID)]
	if !ok {
		inst.UsageUnreported = true
		return inst
	}
	cores := inst.CPUCores
	if cores == 0 {
		cores = hostThreads
	}
	inst.CPUPercent = virtCPUPercent(u.cpuPerCore, cores)
	inst.MemUsed = int64(u.memMiB * 1024 * 1024)
	if inst.MemTotal == 0 {
		inst.MemTotal = int64(u.limitMiB * 1024 * 1024)
	}
	return inst
}

// maxCPUs is the most CPUs the Linux kernel supports (NR_CPUS on x86-64). It
// bounds the ranges cpuSetSize walks.
const maxCPUs = 8192

// cpuSetSize counts the CPUs in a cpuset list: "4" is CPU number 4, so one
// CPU, and "0,2-3" is three. It is not an Incus limits.cpu value, where "4"
// means four CPUs (vm.ParseCPUCores). Returns 0 when unset or unparsable.
func cpuSetSize(set *string) int {
	if set == nil {
		return 0
	}
	cpus := map[int]bool{}
	for _, part := range strings.Split(*set, ",") {
		from, to, isRange := strings.Cut(part, "-")
		first, err := strconv.Atoi(strings.TrimSpace(from))
		if err != nil || first < 0 {
			return 0
		}
		last := first
		if isRange {
			if last, err = strconv.Atoi(strings.TrimSpace(to)); err != nil || last < first {
				return 0
			}
		}
		if last >= maxCPUs {
			return 0
		}
		for n := first; n <= last; n++ {
			cpus[n] = true
		}
	}
	return len(cpus)
}
