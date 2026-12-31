package truenas

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

// containerRows are container.query rows shaped after the TrueNAS 27.0 API
// models (api/v27_0_0/container.py and container_device.py): one pinned and
// limited, one with neither, one suspended, one stopped.
const containerRows = `[
 {"id":15,"uuid":"6a1f0c2e-9d1b-4a7e-8c55-2f4b1e7a9d10","name":"app","description":"",
  "devices":[
   {"id":3,"container":15,"attributes":{"dtype":"FILESYSTEM","source":"/mnt/P2/data","target":"/data"}},
   {"id":4,"container":15,"attributes":{"dtype":"NIC","type":"VIRTIO","nic_attach":"br0","mac":"00:A0:98:11:22:33","trust_guest_rx_filters":false}},
   {"id":5,"container":15,"attributes":{"dtype":"USB","usb":{"vendor_id":"0x1d6b","product_id":"0x0002"},"device":null}}
  ],
  "cpuset":"0,2-3","memory":12288,"autostart":true,"time":"LOCAL","shutdown_timeout":90,
  "dataset":"P2/.truenas_containers/containers/app","init":"/sbin/init","initdir":null,"initenv":{},
  "inituser":null,"initgroup":null,"idmap":{"type":"DEFAULT"},"capabilities_policy":"DEFAULT",
  "capabilities_state":{},"default_network":null,
  "status":{"state":"RUNNING","pid":4242,"domain_state":"RUNNING"}},
 {"id":16,"uuid":"0b7d4c11-5f2a-4f0e-9a3c-77d2c8a1b001","name":"runner","devices":[
   {"id":6,"container":16,"attributes":{"dtype":"NIC","type":"VIRTIO","nic_attach":null,"mac":null}}],
  "cpuset":null,"memory":null,"autostart":false,"dataset":"tank/.truenas_containers/containers/runner",
  "status":{"state":"RUNNING","pid":4300,"domain_state":"RUNNING"}},
 {"id":17,"uuid":"0b7d4c11-5f2a-4f0e-9a3c-77d2c8a1b002","name":"paused","devices":[],
  "cpuset":"4","memory":512,"autostart":false,"dataset":"tank/.truenas_containers/containers/paused",
  "status":{"state":"SUSPENDED","pid":4400,"domain_state":"PAUSED"}},
 {"id":18,"uuid":"0b7d4c11-5f2a-4f0e-9a3c-77d2c8a1b003","name":"stopped","devices":[
   {"id":7,"container":18,"attributes":{"dtype":"NIC","type":"VIRTIO","nic_attach":"truenasbr0","mac":"00:a0:98:44:55:66"}}],
  "cpuset":null,"memory":null,"autostart":false,"dataset":"tank/.truenas_containers/containers/stopped",
  "status":{"state":"STOPPED","pid":null,"domain_state":null}}
]`

// containerEvent is a container.metrics payload: the virt.instance.metrics
// sample shape, keyed by container ID.
const containerEvent = `{
 "15":{"cpu":{"cpu_user_percentage":24,"cpu_system_percentage":6},
  "mem_usage":{"mem_usage_ram_mib":6144,"mem_usage_swap_mib":0},
  "mem_usage_limit":{"mem_usage_limit_available_mib":6144,"mem_usage_limit_used_mib":6144},
  "cpu_limit":{"cpu_limit_used_percentage":0}},
 "16":{"cpu":{"cpu_user_percentage":150,"cpu_system_percentage":50},
  "mem_usage":{"mem_usage_ram_mib":100,"mem_usage_swap_mib":0},
  "mem_usage_limit":{"mem_usage_limit_available_mib":900,"mem_usage_limit_used_mib":100}}}`

const containerARP = `IP address       HW type     Flags       HW address            Mask     Device
192.0.2.140    0x1         0x2         00:a0:98:11:22:33     *        br0
192.0.2.141    0x1         0x0         00:a0:98:11:22:33     *        br0
192.0.2.150    0x1         0x2         00:a0:98:44:55:66     *        br0
`

func useARP(t *testing.T, content string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "arp")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	old := arpPath
	arpPath = path
	t.Cleanup(func() { arpPath = old })
}

// instanceAPI answers like a TrueNAS release that has only the methods and
// event sources given. An unknown method is ENOMETHOD; a subscription to an
// unknown event is refused, as the middleware refuses a key without full
// admin rights (with those it answers "ready" and never sends anything).
type instanceAPI struct {
	mu      sync.Mutex
	methods map[string]string // method -> result
	events  map[string]string // event -> fields sent once on "sub"
}

func (a *instanceAPI) server(t *testing.T) *httptest.Server {
	t.Helper()
	up := websocket.Upgrader{}
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := up.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		for {
			var m ddpMessage
			if err := conn.ReadJSON(&m); err != nil {
				return
			}
			a.mu.Lock()
			reply := ddpMessage{Msg: "result", ID: m.ID, Result: json.RawMessage(`true`)}
			switch {
			case m.Msg == "connect":
				reply = ddpMessage{Msg: "connected"}
			case m.Msg == "sub":
				if fields, ok := a.events[m.Name]; ok {
					reply = ddpMessage{Msg: "added", Collection: m.Name, Fields: json.RawMessage(fields)}
				} else {
					reply.Result, reply.Error = nil, &ddpError{Errname: "EACCES", Reason: "Not authorized"}
				}
			case m.Method != "auth.login_with_api_key":
				if result, ok := a.methods[m.Method]; ok {
					reply.Result = json.RawMessage(result)
				} else {
					reply.Msg, reply.Result = "error", nil
					reply.Error = &ddpError{Errname: "ENOMETHOD", Reason: "no such method"}
				}
			}
			a.mu.Unlock()
			_ = conn.WriteJSON(reply)
		}
	}))
}

func TestVirtSourceListsTrueNAS27Containers(t *testing.T) {
	useARP(t, containerARP)
	api := &instanceAPI{
		methods: map[string]string{"container.query": containerRows, "system.info": `{"cores":16}`},
		events:  map[string]string{"container.metrics": containerEvent},
	}
	srv := api.server(t)
	defer srv.Close()
	c := NewClient(hostOf(srv), "key", false, false)
	defer c.Close()
	s := NewVirtSource(c)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	got, err := s.ListInstances(ctx)
	if err != nil || len(got) != 4 {
		t.Fatalf("got %+v, %v", got, err)
	}
	if s.off.Load() || !s.Containers() {
		t.Fatal("the source must stay on, reading the container API")
	}

	box := got[0] // sorted by name: app, paused, runner, stopped
	if box.Name != "app" || box.Type != "container" || box.IsVM || box.Manager != "incus" || !box.AutoStart {
		t.Fatalf("identity: %+v", box)
	}
	if box.Status != "Running" || box.StatusCode != 103 || box.UsageUnreported {
		t.Fatalf("status: %+v", box)
	}
	if box.CPUCores != 3 || box.CPUPercent != 10 { // 30% of one core over 3 CPUs
		t.Fatalf("cpu: cores %d, %v%%", box.CPUCores, box.CPUPercent)
	}
	if box.MemTotal != 12288<<20 || box.MemUsed != 6144<<20 {
		t.Fatalf("memory: %d / %d", box.MemUsed, box.MemTotal)
	}
	if !reflect.DeepEqual(box.IPv4, []string{"192.0.2.140"}) || box.MAC != "00:A0:98:11:22:33" || box.Bridge != "br0" {
		t.Fatalf("network: %v %s %s", box.IPv4, box.MAC, box.Bridge)
	}
	if box.DiskPool != "P2" || box.Config["cpuset"] != "0,2-3" {
		t.Fatalf("pool/config: %+v", box)
	}

	paused := got[1]
	if paused.Status != "Frozen" || paused.StatusCode != 110 || paused.CPUCores != 1 || paused.MemTotal != 512<<20 {
		t.Fatalf("suspended: %+v", paused)
	}

	runner := got[2]
	if runner.CPUCores != 0 || runner.CPUPercent != 12.5 { // 200% of one core over 16 threads
		t.Fatalf("unpinned cpu: cores %d, %v%%", runner.CPUCores, runner.CPUPercent)
	}
	if runner.MemTotal != 1000<<20 || runner.MemUsed != 100<<20 { // no limit: used + available
		t.Fatalf("unlimited memory: %d / %d", runner.MemUsed, runner.MemTotal)
	}

	stopped := got[3]
	if stopped.Status != "Stopped" || stopped.StatusCode != 102 || stopped.UsageUnreported {
		t.Fatalf("stopped: %+v", stopped)
	}
	if stopped.IPv4 == nil || len(stopped.IPv4) != 0 {
		t.Fatalf("a stopped container has no address, and [] not null: %v", stopped.IPv4)
	}
}

// Both releases refuse the other one's event; that must not disturb the calls
// or the event the release does have.
func TestVirtSourceIgnoresRefusedSubscription(t *testing.T) {
	for name, api := range map[string]*instanceAPI{
		"25.10": {
			methods: map[string]string{"virt.instance.query": "[" + claudeBox + "]"},
			events:  map[string]string{"virt.instance.metrics": claudeBoxMetrics},
		},
		"27": {
			methods: map[string]string{
				"container.query": `[{"id":15,"name":"app","cpuset":"0","status":{"state":"RUNNING"}}]`,
			},
			events: map[string]string{"container.metrics": containerEvent},
		},
	} {
		t.Run(name, func(t *testing.T) {
			srv := api.server(t)
			defer srv.Close()
			c := NewClient(hostOf(srv), "key", false, false)
			defer c.Close()
			s := NewVirtSource(c)

			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			for range 2 {
				got, err := s.ListInstances(ctx)
				if err != nil || len(got) != 1 || got[0].UsageUnreported || got[0].MemUsed != 6144<<20 {
					t.Fatalf("got %+v, %v", got, err)
				}
			}
		})
	}
}

func TestVirtSourceFollowsAnUpgradeTo27(t *testing.T) {
	api := &instanceAPI{methods: map[string]string{"virt.instance.query": "[" + claudeBox + "]"}}
	srv := api.server(t)
	defer srv.Close()
	c := NewClient(hostOf(srv), "key", false, false)
	defer c.Close()
	s := NewVirtSource(c)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if got, err := s.ListInstances(ctx); err != nil || len(got) != 1 || s.Containers() {
		t.Fatalf("got %+v, %v", got, err)
	}
	api.mu.Lock()
	api.methods = map[string]string{"container.query": `[]`}
	api.mu.Unlock()
	if got, err := s.ListInstances(ctx); err != nil || got == nil || len(got) != 0 || s.off.Load() || !s.Containers() {
		t.Fatalf("after the upgrade: %+v, %v, off=%v", got, err, s.off.Load())
	}
}

// Without the thread count an unpinned container's CPU share would be wrong,
// so the refresh fails and the last good data is kept.
func TestListContainersNeedsHostThreads(t *testing.T) {
	api := &instanceAPI{methods: map[string]string{
		"container.query": `[{"id":1,"name":"a","cpuset":null,"status":{"state":"RUNNING"}}]`,
	}}
	srv := api.server(t)
	defer srv.Close()
	c := NewClient(hostOf(srv), "key", false, false)
	defer c.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := ListContainers(ctx, c, nil); err == nil {
		t.Fatal("want an error")
	}
}

func TestCPUSetSize(t *testing.T) {
	for set, want := range map[string]int{
		"4":       1, // CPU number 4, not four CPUs
		"0":       1,
		"0-3":     4,
		"0,2-3":   3,
		"0, 2, 4": 3,
		"1,1-2":   2,
		"":        0,
		"3-1":     0,
		"a":       0,
		"0,":      0,
		"8191":    1,
		"8192":    0,
		"-1":      0,

		"0-9223372036854775807": 0, // must return at once
	} {
		if got := cpuSetSize(&set); got != want {
			t.Errorf("cpuSetSize(%q) = %d, want %d", set, got, want)
		}
	}
	if got := cpuSetSize(nil); got != 0 {
		t.Errorf("cpuSetSize(nil) = %d, want 0", got)
	}
}
