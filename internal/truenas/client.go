// Package truenas implements a minimal client for TrueNAS SCALE's
// middleware WebSocket API (/websocket).
//
// Despite this API sometimes being described as "JSON-RPC 2.0," it's
// actually Meteor's DDP protocol: a "connect" handshake must be sent
// before any method call, and method calls/responses are wrapped in a
// {"msg": ...} envelope with string IDs -- not the plain
// {"jsonrpc": "2.0", ...} envelope the name suggests. Confirmed by reading
// the actual (working) implementation in bmanojlovic/terraform-provider-truenas
// after a first attempt using plain JSON-RPC hung silently against a real
// TrueNAS SCALE 25.10.7 box -- the server never responded to a message
// shape it didn't recognize.
package truenas

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
)

// Client is a self-healing connection to the TrueNAS middleware. If the
// websocket drops (TrueNAS reboot, network blip) every in-flight call fails
// immediately and the next Call transparently redials, re-handshakes and
// re-authenticates -- previously the read loop just exited and every later
// call timed out until the whole process was restarted.
type Client struct {
	host, apiKey        string
	useTLS, insecureTLS bool

	nextID atomic.Int64

	connMu sync.Mutex // guards conn and serializes (re)dialing
	conn   *websocket.Conn

	writeMu sync.Mutex // gorilla/websocket allows one concurrent writer

	mu      sync.Mutex // guards pending
	pending map[string]pendingCall

	subsMu sync.Mutex // guards subs
	subs   map[string]func(json.RawMessage)

	resubDelay time.Duration // wait before renewing an ended subscription
}

type pendingCall struct {
	ch   chan ddpMessage
	conn *websocket.Conn // so a dropped conn only fails its own calls
}

// ddpMessage covers every shape this client needs to send or receive:
// {"msg": "connect", ...}, {"msg": "connected", ...},
// {"msg": "method", ...} (outgoing calls), {"msg": "result"|"error", ...}.
type ddpMessage struct {
	Msg     string          `json:"msg"`
	Version string          `json:"version,omitempty"`
	Support []string        `json:"support,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  []any           `json:"params,omitempty"`
	ID      string          `json:"id,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *ddpError       `json:"error,omitempty"`

	// Subscriptions: {"msg": "sub", "name": ...} out, then
	// {"msg": "added"|"changed", "collection": ..., "fields": ...} in.
	Name       string          `json:"name,omitempty"`
	Collection string          `json:"collection,omitempty"`
	Fields     json.RawMessage `json:"fields,omitempty"`
}

// ddpError is the middleware's error object. On the wire "error" is the
// numeric errno and "errname" its name ({"error":32,"errname":"ENOMETHOD",
// "reason":"Method 'x' not found in 'y'"}, seen on TrueNAS 25.10.7). Error is
// kept raw so that either a number or a name decodes: a field typed string
// made every error reply fail to decode, which tore the connection down.
type ddpError struct {
	Error   json.RawMessage `json:"error"`
	Errname string          `json:"errname"`
	Reason  string          `json:"reason"`
	Message string          `json:"message"`
}

// ErrNoMethod matches (errors.Is) a call the middleware rejected because it
// has no such method, e.g. a TrueNAS release without that API.
var ErrNoMethod = errors.New("method not found")

type callError struct {
	msg      string
	noMethod bool
}

func (e *callError) Error() string { return e.msg }
func (e *callError) Is(target error) bool {
	return target == ErrNoMethod && e.noMethod
}

func newCallError(method string, e *ddpError) error {
	return &callError{
		msg:      fmt.Sprintf("%s: %s", method, e.String()),
		noMethod: e.Errname == "ENOMETHOD" || strings.Trim(string(e.Error), `"`) == "ENOMETHOD",
	}
}

func (e *ddpError) String() string {
	if e.Reason != "" {
		return e.Reason
	}
	return e.Message
}

// Connect dials the TrueNAS websocket endpoint, performs the DDP "connect"
// handshake, then authenticates with an API key. host should include the
// port if non-default (e.g. "truenas.local:8443"). insecureTLS skips
// certificate verification, needed for TrueNAS's default self-signed UI
// certificate on a LAN. The returned client redials on its own after a drop.
// ErrKeyRejected is returned when TrueNAS refuses the API key.
var ErrKeyRejected = errors.New("TrueNAS rejected the API key")

func Connect(ctx context.Context, host, apiKey string, useTLS, insecureTLS bool) (*Client, error) {
	c := NewClient(host, apiKey, useTLS, insecureTLS)
	if _, err := c.current(ctx); err != nil {
		return nil, err
	}
	return c, nil
}

// NewClient returns a client that has not dialed yet: the first Call connects,
// authenticates and, like after any drop, retries on every later Call until it
// succeeds. Use it when the process should start (and report why it cannot
// reach TrueNAS) even if TrueNAS is not ready yet, e.g. right after a boot.
func NewClient(host, apiKey string, useTLS, insecureTLS bool) *Client {
	return &Client{
		host: host, apiKey: apiKey, useTLS: useTLS, insecureTLS: insecureTLS,
		pending: make(map[string]pendingCall),
		subs:    make(map[string]func(json.RawMessage)),

		resubDelay: 10 * time.Second,
	}
}

// current returns the live connection, dialing a fresh one if there is none.
func (c *Client) current(ctx context.Context) (*websocket.Conn, error) {
	c.connMu.Lock()
	defer c.connMu.Unlock()
	if c.conn != nil {
		return c.conn, nil
	}
	conn, err := c.dial(ctx)
	if err != nil {
		return nil, err
	}
	c.conn = conn
	return conn, nil
}

func (c *Client) dial(ctx context.Context) (*websocket.Conn, error) {
	scheme := "ws"
	if c.useTLS {
		scheme = "wss"
	}
	url := fmt.Sprintf("%s://%s/websocket", scheme, c.host)

	dialer := websocket.Dialer{HandshakeTimeout: 10 * time.Second}
	if c.useTLS && c.insecureTLS {
		dialer.TLSClientConfig = &tls.Config{InsecureSkipVerify: true} //nolint:gosec // opt-in for self-signed LAN certs
	}
	conn, _, err := dialer.DialContext(ctx, url, nil) //nolint:bodyclose // gorilla hands the upgraded conn over; no body to close
	if err != nil {
		return nil, fmt.Errorf("dial %s: %w", url, err)
	}

	connected := make(chan struct{})
	go c.readLoop(conn, connected)

	if err := c.write(conn, ddpMessage{Msg: "connect", Version: "1", Support: []string{"1"}}); err != nil {
		conn.Close()
		return nil, fmt.Errorf("send connect handshake: %w", err)
	}
	select {
	case <-connected:
	case <-ctx.Done():
		conn.Close()
		return nil, fmt.Errorf("waiting for DDP \"connected\" ack: %w", ctx.Err())
	}

	res, err := c.callOn(ctx, conn, "auth.login_with_api_key", []any{c.apiKey})
	if err != nil {
		conn.Close()
		return nil, fmt.Errorf("authenticate: %w", err)
	}
	// A rejected key is not an error reply: TrueNAS answers `false`.
	var accepted bool
	if json.Unmarshal(res, &accepted) == nil && !accepted {
		conn.Close()
		return nil, fmt.Errorf("authenticate: %w", ErrKeyRejected)
	}
	// Every connection starts with no subscriptions, so a redial renews them.
	c.subsMu.Lock()
	names := make([]string, 0, len(c.subs))
	for name := range c.subs {
		names = append(names, name)
	}
	c.subsMu.Unlock()
	for _, name := range names {
		if err := c.sendSub(conn, name); err != nil {
			conn.Close()
			return nil, err
		}
	}
	return conn, nil
}

// Subscribe asks the middleware to stream the named event collection (for
// example "virt.instance.metrics") and calls fn with the fields of every
// "added" or "changed" message, from the read loop: fn must not block. It
// lasts for the life of the client: the subscription is sent again on every
// reconnect, and on the next connection if there is none yet.
func (c *Client) Subscribe(name string, fn func(fields json.RawMessage)) {
	c.subsMu.Lock()
	c.subs[name] = fn
	c.subsMu.Unlock()

	c.connMu.Lock()
	conn := c.conn
	c.connMu.Unlock()
	if conn != nil {
		if err := c.sendSub(conn, name); err != nil {
			c.drop(conn) // the redial subscribes again
		}
	}
}

func (c *Client) sendSub(conn *websocket.Conn, name string) error {
	id := fmt.Sprintf("sub-%d", c.nextID.Add(1))
	if err := c.write(conn, ddpMessage{Msg: "sub", ID: id, Name: name}); err != nil {
		return fmt.Errorf("subscribe %s: %w", name, err)
	}
	return nil
}

// resubscribeLater renews a subscription the middleware ended ("nosub"), which
// it does when the event source fails, e.g. while its metrics backend
// restarts. Without this the events stay gone for as long as conn lives. A
// later connection subscribes by itself.
func (c *Client) resubscribeLater(conn *websocket.Conn, name string) {
	c.subsMu.Lock()
	_, wanted := c.subs[name]
	c.subsMu.Unlock()
	if !wanted {
		return
	}
	time.AfterFunc(c.resubDelay, func() {
		c.connMu.Lock()
		current := c.conn == conn
		c.connMu.Unlock()
		if current && c.sendSub(conn, name) != nil {
			c.drop(conn)
		}
	})
}

// Call invokes a method and waits for its response, correlated by ID. It
// reconnects first if the previous connection was lost.
func (c *Client) Call(ctx context.Context, method string, params []any) (json.RawMessage, error) {
	conn, err := c.current(ctx)
	if err != nil {
		return nil, err // dial/auth errors already say what failed
	}
	return c.callOn(ctx, conn, method, params)
}

func (c *Client) write(conn *websocket.Conn, msg ddpMessage) error {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
	return conn.WriteJSON(msg)
}

func (c *Client) callOn(ctx context.Context, conn *websocket.Conn, method string, params []any) (json.RawMessage, error) {
	id := fmt.Sprintf("%d", c.nextID.Add(1))
	respCh := make(chan ddpMessage, 1)

	c.mu.Lock()
	c.pending[id] = pendingCall{ch: respCh, conn: conn}
	c.mu.Unlock()
	defer func() {
		c.mu.Lock()
		delete(c.pending, id)
		c.mu.Unlock()
	}()

	req := ddpMessage{Msg: "method", Method: method, Params: params, ID: id}
	if err := c.write(conn, req); err != nil {
		c.drop(conn)
		return nil, fmt.Errorf("write %s: %w", method, err)
	}

	select {
	case resp := <-respCh:
		if resp.Error != nil {
			return nil, newCallError(method, resp.Error)
		}
		return resp.Result, nil
	case <-ctx.Done():
		return nil, fmt.Errorf("%s: %w", method, ctx.Err())
	}
}

// drop discards a dead connection so the next Call redials, and fails every
// call still waiting on it instead of letting each sit out its timeout.
func (c *Client) drop(conn *websocket.Conn) {
	conn.Close()

	c.connMu.Lock()
	if c.conn == conn {
		c.conn = nil
	}
	c.connMu.Unlock()

	c.mu.Lock()
	defer c.mu.Unlock()
	for _, p := range c.pending {
		if p.conn == conn {
			select {
			case p.ch <- ddpMessage{Msg: "error", Error: &ddpError{Reason: "connection lost"}}:
			default:
			}
		}
	}
}

func (c *Client) readLoop(conn *websocket.Conn, connected chan struct{}) {
	defer c.drop(conn)
	acked := false
	for {
		var msg ddpMessage
		if err := conn.ReadJSON(&msg); err != nil {
			return
		}

		switch msg.Msg {
		case "connected":
			if !acked {
				acked = true
				close(connected)
			}
		case "result", "error":
			c.mu.Lock()
			p, ok := c.pending[msg.ID]
			c.mu.Unlock()
			if ok {
				select {
				case p.ch <- msg:
				default:
				}
			}
		case "added", "changed":
			c.subsMu.Lock()
			fn := c.subs[msg.Collection]
			c.subsMu.Unlock()
			if fn != nil {
				fn(msg.Fields)
			}
		case "nosub":
			c.resubscribeLater(conn, msg.Collection)
		}
	}
}

func (c *Client) Close() error {
	c.connMu.Lock()
	conn := c.conn
	c.conn = nil
	c.connMu.Unlock()
	if conn == nil {
		return nil
	}
	return conn.Close()
}
