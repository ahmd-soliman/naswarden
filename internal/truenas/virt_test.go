package truenas

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

// subMiddleware answers every "sub" with one "added" event whose fields carry
// the connection number, closes the connection on the method "drop", and
// answers virt.instance.query with virtReply (a result, or an ENOMETHOD error
// when empty). It has no container API.
func subMiddleware(t *testing.T, conns *atomic.Int32, virtReply string) *httptest.Server {
	t.Helper()
	up := websocket.Upgrader{}
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := up.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		n := conns.Add(1)
		for {
			var m ddpMessage
			if err := conn.ReadJSON(&m); err != nil {
				return
			}
			switch {
			case m.Msg == "connect":
				_ = conn.WriteJSON(ddpMessage{Msg: "connected"})
			case m.Msg == "sub":
				_ = conn.WriteJSON(ddpMessage{Msg: "added", Collection: m.Name, Fields: json.RawMessage(fmt.Sprintf(`{"conn":%d}`, n))})
			case m.Method == "drop":
				conn.Close()
				return
			case m.Method == "virt.instance.query" && virtReply == "":
				_ = conn.WriteJSON(ddpMessage{Msg: "error", ID: m.ID, Error: &ddpError{Errname: "ENOMETHOD", Reason: "no such method"}})
			case m.Method == "virt.instance.query":
				_ = conn.WriteJSON(ddpMessage{Msg: "result", ID: m.ID, Result: json.RawMessage(virtReply)})
			case m.Method == "container.query":
				_ = conn.WriteJSON(ddpMessage{Msg: "error", ID: m.ID, Error: &ddpError{Errname: "ENOMETHOD", Reason: "no such method"}})
			default:
				_ = conn.WriteJSON(ddpMessage{Msg: "result", ID: m.ID, Result: json.RawMessage(`true`)})
			}
		}
	}))
}

func TestSubscribeIsRenewedAfterRedial(t *testing.T) {
	var conns atomic.Int32
	srv := subMiddleware(t, &conns, "[]")
	defer srv.Close()
	c := NewClient(hostOf(srv), "key", false, false)
	defer c.Close()

	got := make(chan int, 4)
	c.Subscribe("virt.instance.metrics", func(f json.RawMessage) {
		var v struct{ Conn int }
		_ = json.Unmarshal(f, &v)
		got <- v.Conn
	})
	wait := func(want int) {
		t.Helper()
		select {
		case n := <-got:
			if n != want {
				t.Fatalf("event from connection %d, want %d", n, want)
			}
		case <-time.After(3 * time.Second):
			t.Fatalf("no event on connection %d", want)
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := c.Call(ctx, "system.info", nil); err != nil {
		t.Fatal(err)
	}
	wait(1) // subscribed before the first dial: sent with it

	_, _ = c.Call(ctx, "drop", nil)
	if _, err := c.Call(ctx, "system.info", nil); err != nil {
		t.Fatal(err)
	}
	wait(2) // the redial subscribes again
}

// claudeBox is a virt.instance.query row as TrueNAS 25.10.7 returns it.
const claudeBox = `{"name":"claude-box","type":"CONTAINER","status":"RUNNING","cpu":"6",
 "memory":12884901888,"autostart":true,
 "aliases":[{"type":"INET","address":"172.17.0.1","netmask":16},
  {"type":"INET","address":"192.168.8.131","netmask":24},
  {"type":"INET6","address":"fdc6::1","netmask":64}],
 "image":{"architecture":"amd64","description":"Ubuntu noble amd64 (20260607_07:42)","os":"Ubuntu","release":"noble"},
 "storage_pool":"P2"}`

const claudeBoxMetrics = `{"claude-box":{"cpu":{"cpu_user_percentage":2.4,"cpu_system_percentage":0.6},
 "mem_usage":{"mem_usage_ram_mib":6144,"mem_usage_swap_mib":0},
 "mem_usage_limit":{"mem_usage_limit_available_mib":6144,"mem_usage_limit_used_mib":6144}}}`

func TestVirtInstanceFromTrueNAS(t *testing.T) {
	var r rawVirtInstance
	if err := json.Unmarshal([]byte(claudeBox), &r); err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1000, 0)
	m := newVirtMetrics(func() time.Time { return now })
	m.update(json.RawMessage(claudeBoxMetrics))

	got := virtInstance(r, m.take())
	if got.Name != "claude-box" || got.Type != "container" || got.IsVM || got.Manager != "incus" {
		t.Fatalf("identity: %+v", got)
	}
	if got.Status != "Running" || got.StatusCode != 103 || !got.AutoStart {
		t.Fatalf("status: %+v", got)
	}
	if got.UsageUnreported {
		t.Fatal("a container in the metrics stream has usage")
	}
	if got.CPUCores != 6 || got.CPUPercent != 0.5 { // 3% of one core over 6 vCPUs
		t.Fatalf("cpu: cores %d, %v%%", got.CPUCores, got.CPUPercent)
	}
	if got.MemTotal != 12884901888 || got.MemUsed != 6144<<20 {
		t.Fatalf("memory: %d / %d", got.MemUsed, got.MemTotal)
	}
	if !reflect.DeepEqual(got.IPv4, []string{"192.168.8.131"}) {
		t.Fatalf("ipv4 %v: want the LAN address only, not docker0 or IPv6", got.IPv4)
	}
	if got.OS != "Ubuntu noble amd64 (20260607_07:42)" || got.Arch != "amd64" || got.DiskPool != "P2" {
		t.Fatalf("image/pool: %+v", got)
	}

	// Figures from a stream that stopped are not shown as live.
	now = now.Add(virtMetricsMaxAge + time.Second)
	if got := virtInstance(r, m.take()); got.CPUPercent != 0 || got.MemUsed != 0 || !got.UsageUnreported {
		t.Fatalf("stale metrics must read as unreported, not as zero: %+v", got)
	}
}

func TestVirtMetricsAveragesCPUBetweenRefreshes(t *testing.T) {
	m := newVirtMetrics(time.Now)
	ev := func(user float64) json.RawMessage {
		return json.RawMessage(fmt.Sprintf(`{"c":{"cpu":{"cpu_user_percentage":%v,"cpu_system_percentage":0}}}`, user))
	}
	// A burst then quiet, as a busy container really reports it.
	for _, v := range []float64{200, 10, 0, 0} {
		m.update(ev(v))
	}
	if got := m.take()["c"].cpuPerCore; got != 52.5 {
		t.Fatalf("average over the interval: got %v, want 52.5", got)
	}
	m.update(ev(4))
	if got := m.take()["c"].cpuPerCore; got != 4 {
		t.Fatalf("a new interval starts after take: got %v, want 4", got)
	}
	if got := m.take()["c"].cpuPerCore; got != 4 {
		t.Fatalf("no event since the last take keeps the latest: got %v", got)
	}
}

func TestVirtInstanceStoppedVMHasNoUsage(t *testing.T) {
	r := rawVirtInstance{Name: "k8s-cp-0", Type: "VM", Status: "STOPPED"}
	got := virtInstance(r, nil)
	if !got.IsVM || got.Type != "virtual-machine" || got.Status != "Stopped" || got.StatusCode != 102 {
		t.Fatalf("%+v", got)
	}
	if got.IPv4 == nil {
		t.Fatal("ipv4 must be [], not null, in the UI message")
	}
	if got.UsageUnreported {
		t.Fatal("a stopped VM has no usage to report: not flagged")
	}
	r.Status = "RUNNING"
	if got := virtInstance(r, nil); !got.UsageUnreported {
		t.Fatal("a running VM (never in the metrics stream) must be flagged")
	}
}

func TestVirtSourceTurnsOffWithoutEitherAPI(t *testing.T) {
	var conns atomic.Int32
	srv := subMiddleware(t, &conns, "") // virt.instance.query: ENOMETHOD
	defer srv.Close()
	c := NewClient(hostOf(srv), "key", false, false)
	defer c.Close()
	s := NewVirtSource(c)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for range 2 {
		got, err := s.ListInstances(ctx)
		if err != nil || got == nil || len(got) != 0 {
			t.Fatalf("want an empty list and no error, got %v, %v", got, err)
		}
	}
	if !s.off.Load() {
		t.Fatal("source should have turned itself off")
	}
}

func TestVirtSourceLists(t *testing.T) {
	var conns atomic.Int32
	srv := subMiddleware(t, &conns, "["+claudeBox+"]")
	defer srv.Close()
	c := NewClient(hostOf(srv), "key", false, false)
	defer c.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	got, err := NewVirtSource(c).ListInstances(ctx)
	if err != nil || len(got) != 1 || got[0].Name != "claude-box" {
		t.Fatalf("got %v, %v", got, err)
	}
}

func TestGuestIPv4(t *testing.T) {
	for addr, want := range map[string]bool{
		"192.168.8.131": true,
		"172.16.5.10":   true, // a LAN, not Docker
		"10.0.0.5":      true,
		"172.17.0.1":    false, // docker0
		"172.18.0.1":    false, // a compose network
		"10.42.0.1":     false, // flannel
		"127.0.0.1":     false,
		"169.254.1.1":   false,
		"fdc6::1":       false,
	} {
		if got := guestIPv4(addr); got != want {
			t.Errorf("guestIPv4(%s) = %v, want %v", addr, got, want)
		}
	}
}

// The middleware ends a subscription with "nosub" when its event source fails;
// the client must ask again on the same connection.
func TestSubscribeIsRenewedAfterNosub(t *testing.T) {
	var subs atomic.Int32
	up := websocket.Upgrader{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := up.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		for {
			var m ddpMessage
			if err := conn.ReadJSON(&m); err != nil {
				return
			}
			switch {
			case m.Msg == "connect":
				_ = conn.WriteJSON(ddpMessage{Msg: "connected"})
			case m.Msg == "sub" && subs.Add(1) == 1:
				_ = conn.WriteJSON(ddpMessage{Msg: "nosub", Collection: m.Name, Error: &ddpError{Errname: "EFAULT", Reason: "netdata is down"}})
			case m.Msg == "sub":
				_ = conn.WriteJSON(ddpMessage{Msg: "added", Collection: m.Name, Fields: json.RawMessage(`{}`)})
			default:
				_ = conn.WriteJSON(ddpMessage{Msg: "result", ID: m.ID, Result: json.RawMessage(`true`)})
			}
		}
	}))
	defer srv.Close()
	c := NewClient(hostOf(srv), "key", false, false)
	c.resubDelay = 10 * time.Millisecond
	defer c.Close()

	got := make(chan struct{}, 1)
	c.Subscribe("container.metrics", func(json.RawMessage) { got <- struct{}{} })
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := c.Call(ctx, "system.info", nil); err != nil {
		t.Fatal(err)
	}
	select {
	case <-got:
	case <-time.After(3 * time.Second):
		t.Fatalf("no event after nosub; %d subscriptions seen", subs.Load())
	}
}

func TestVirtMetricsDropsReadingsFromBeforeAGap(t *testing.T) {
	now := time.Unix(1000, 0)
	m := newVirtMetrics(func() time.Time { return now })
	m.update(json.RawMessage(`{"c":{"cpu":{"cpu_user_percentage":200}}}`))
	now = now.Add(virtMetricsMaxAge + time.Second)
	m.update(json.RawMessage(`{"c":{"cpu":{"cpu_user_percentage":10}}}`))
	if got := m.take()["c"].cpuPerCore; got != 10 {
		t.Fatalf("got %v, want 10: the reading before the gap is not part of this interval", got)
	}
}
