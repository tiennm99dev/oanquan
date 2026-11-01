package main

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
	"google.golang.org/protobuf/proto"

	pb "github.com/tiennm99dev/oanquan/server/gen/oanquan/v1"
	"github.com/tiennm99dev/oanquan/server/internal/wsapi"
)

// TestWebSocketOutlivesTheHTTPDeadlines: those deadlines bound plain requests, and a
// game runs far past them on a connection net/http has handed over.
func TestWebSocketOutlivesTheHTTPDeadlines(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	api := wsapi.NewServer(t.Context(), wsapi.Config{TurnLimit: time.Second, GraceFor: time.Second})
	t.Cleanup(api.Shutdown)

	const deadline = 150 * time.Millisecond
	srv := newHTTPServer(ln.Addr().String(), api)
	srv.ReadTimeout, srv.WriteTimeout = deadline, deadline
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() { _ = srv.Close() })

	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	conn := dialWhenUp(t, ctx, ln.Addr().String())
	defer func() { _ = conn.CloseNow() }()

	write := func(m *pb.ClientMessage) {
		t.Helper()
		raw, err := proto.Marshal(m)
		if err != nil {
			t.Fatal(err)
		}
		if err := conn.Write(ctx, websocket.MessageBinary, raw); err != nil {
			t.Fatalf("write: %v", err)
		}
	}
	write(&pb.ClientMessage{Payload: &pb.ClientMessage_Hello{Hello: &pb.Hello{
		ProtocolVersion: wsapi.ProtocolVersion,
		Nickname:        "Người chơi",
	}}})
	if _, _, err := conn.Read(ctx); err != nil {
		t.Fatalf("read the welcome: %v", err)
	}

	time.Sleep(3 * deadline)

	write(&pb.ClientMessage{Payload: &pb.ClientMessage_Ping{Ping: &pb.Ping{ClientTimeMs: 1}}})
	if _, _, err := conn.Read(ctx); err != nil {
		t.Errorf("the socket did not survive past the HTTP deadlines: %v", err)
	}
}

// TestPlainHTTPIsBounded: without these a client that stops reading holds a goroutine
// and a file descriptor for as long as it likes.
func TestPlainHTTPIsBounded(t *testing.T) {
	for name, srv := range map[string]*http.Server{
		"public": newHTTPServer(":0", http.NotFoundHandler()),
		"debug":  newDebugServer(":0"),
	} {
		if srv.IdleTimeout != idleTimeout {
			t.Errorf("%s: IdleTimeout = %v, want %v", name, srv.IdleTimeout, idleTimeout)
		}
		if srv.ReadTimeout <= 0 || srv.WriteTimeout <= 0 {
			t.Errorf("%s: read timeout %v, write timeout %v, want both set", name, srv.ReadTimeout, srv.WriteTimeout)
		}
		if srv.MaxHeaderBytes != maxHeaderBytes {
			t.Errorf("%s: header limit = %d, want %d", name, srv.MaxHeaderBytes, maxHeaderBytes)
		}
	}
}

// The deploy path: a signal must start the drain while the game is still alive, keep
// waiting for it up to the drain timeout, tell the player the server is restarting,
// and only then let the process exit.
func TestServeDrainsLiveGamesBeforeShuttingDown(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()

	const drain = 1500 * time.Millisecond
	cfg := config{
		addr:         addr,
		turnLimit:    30 * time.Second,
		grace:        30 * time.Second,
		drainTimeout: drain,
		flushWait:    100 * time.Millisecond,
	}

	// The context stands in for the signal context.
	sig, signal := context.WithCancel(context.Background())
	defer signal()
	released := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		done <- serve(sig, func() { close(released) }, cfg, ln)
	}()

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	conn := dialWhenUp(t, ctx, addr)
	defer func() { _ = conn.CloseNow() }()

	write := func(m *pb.ClientMessage) {
		t.Helper()
		raw, err := proto.Marshal(m)
		if err != nil {
			t.Fatal(err)
		}
		if err := conn.Write(ctx, websocket.MessageBinary, raw); err != nil {
			t.Fatalf("write: %v", err)
		}
	}
	await := func(match func(*pb.ServerMessage) bool) *pb.ServerMessage {
		t.Helper()
		for range 20 {
			_, raw, err := conn.Read(ctx)
			if err != nil {
				t.Fatalf("read before the expected message: %v", err)
			}
			var m pb.ServerMessage
			if err := proto.Unmarshal(raw, &m); err != nil {
				t.Fatalf("decode: %v", err)
			}
			if match(&m) {
				return &m
			}
		}
		t.Fatal("expected message never arrived")
		return nil
	}

	write(&pb.ClientMessage{Payload: &pb.ClientMessage_Hello{Hello: &pb.Hello{
		ProtocolVersion: wsapi.ProtocolVersion, Nickname: "Người thử",
	}}})
	await(func(m *pb.ServerMessage) bool { return m.GetWelcome() != nil })
	write(&pb.ClientMessage{Payload: &pb.ClientMessage_StartLocalGame{StartLocalGame: &pb.StartLocalGame{}}})
	await(func(m *pb.ServerMessage) bool { return m.GetGameStarted() != nil })

	begin := time.Now()
	signal()

	select {
	case <-released:
	case <-time.After(5 * time.Second):
		t.Fatal("the signal context was never released for a second signal to act on")
	}

	// Draining, with the game still running: readiness has flipped but the player has
	// not been dropped.
	deadline := time.Now().Add(drain / 2)
	for {
		resp, err := http.Get("http://" + addr + "/readyz")
		if err == nil {
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusServiceUnavailable {
				break
			}
		}
		if time.Now().After(deadline) {
			t.Fatal("/readyz did not report draining while the game was alive")
		}
		time.Sleep(20 * time.Millisecond)
	}

	m := await(func(m *pb.ServerMessage) bool { return m.GetError() != nil })
	if code := m.GetError().GetCode(); code != "server_restarting" {
		t.Errorf("error code = %q, want server_restarting", code)
	}
	if waited := time.Since(begin); waited < drain-100*time.Millisecond {
		t.Errorf("shut down after %v, before the %v drain timeout: the live game was not waited for", waited, drain)
	}

	select {
	case err := <-done:
		if err != nil {
			t.Errorf("serve returned %v", err)
		}
	case <-time.After(drain + 10*time.Second):
		t.Fatal("serve did not return after the drain timeout")
	}
}

func dialWhenUp(t *testing.T, ctx context.Context, addr string) *websocket.Conn {
	t.Helper()
	var lastErr error
	for range 50 {
		conn, _, err := websocket.Dial(ctx, "ws://"+addr+"/ws", nil)
		if err == nil {
			return conn
		}
		lastErr = err
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("server never came up: %v", lastErr)
	return nil
}

// recorder logs the order the shutdown sequence drives the server in.
type recorder struct {
	mu    sync.Mutex
	games int64
	steps []string
}

func (r *recorder) note(step string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.steps = append(r.steps, step)
}
func (r *recorder) RoomCount() int { return 1 }
func (r *recorder) LiveGameCount() int64 {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.games
}
func (r *recorder) StartDraining() { r.note("drain") }
func (r *recorder) Shutdown()      { r.note("shutdown") }

func TestDrainAndShutdownOrdersDrainBeforeShutdown(t *testing.T) {
	r := &recorder{games: 1}
	start := time.Now()
	drainAndShutdown(r, 300*time.Millisecond, 0)

	if got := strings.Join(r.steps, ","); got != "drain,shutdown" {
		t.Errorf("steps = %q, want drain then shutdown", got)
	}
	if took := time.Since(start); took < 250*time.Millisecond || took > 5*time.Second {
		t.Errorf("returned after %v, want about the 300ms drain timeout", took)
	}
}

func TestCheckHealth(t *testing.T) {
	ok := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/healthz" {
			http.NotFound(w, r)
		}
	}))
	defer ok.Close()
	okAddr := strings.TrimPrefix(ok.URL, "http://")
	_, port, _ := net.SplitHostPort(okAddr)

	broken := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "down", http.StatusServiceUnavailable)
	}))
	defer broken.Close()

	dead, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	deadAddr := dead.Addr().String()
	_ = dead.Close()

	tests := []struct {
		name    string
		addr    string
		wantErr bool
	}{
		{"healthy server", okAddr, false},
		{"bare port, as in the default :8080", ":" + port, false},
		{"wildcard host is dialled on loopback", "0.0.0.0:" + port, false},
		{"non-200 fails", strings.TrimPrefix(broken.URL, "http://"), true},
		{"nothing listening fails", deadAddr, true},
		{"malformed address fails", "not-an-address", true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := checkHealth(tc.addr, time.Second)
			if (err != nil) != tc.wantErr {
				t.Errorf("checkHealth(%q) = %v, wantErr %v", tc.addr, err, tc.wantErr)
			}
		})
	}
}

// TestEnvAnimationScaleAcceptsOnlyZeroToOne: it is passed to every animation plan, and
// wire would clamp a bad value silently, so a typo is caught here where it can be logged.
func TestEnvAnimationScaleAcceptsOnlyZeroToOne(t *testing.T) {
	const key = "OANQUAN_TEST_ANIMATION_SCALE"

	if got := envAnimationScale(key, 1); got != 1 {
		t.Errorf("unset: envAnimationScale = %v, want the fallback", got)
	}
	for value, want := range map[string]float64{
		"0":    0,
		"0.05": 0.05,
		"1":    1,
		"1.5":  1,
		"-0.1": 1,
		"NaN":  1,
		"fast": 1,
	} {
		t.Setenv(key, value)
		if got := envAnimationScale(key, 1); got != want {
			t.Errorf("envAnimationScale(%q) = %v, want %v", value, got, want)
		}
	}
}

func TestLoadConfigDefaults(t *testing.T) {
	cfg := loadConfig()
	if cfg.addr != ":8080" || cfg.turnLimit != 30*time.Second || cfg.grace != 30*time.Second {
		t.Errorf("defaults = %+v", cfg)
	}
	if cfg.animationScale != 1 {
		t.Errorf("animation scale defaults to %v, want 1", cfg.animationScale)
	}
}
