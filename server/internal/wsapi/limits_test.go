package wsapi

import (
	"bytes"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	pb "github.com/tiennm99dev/oanquan/server/gen/oanquan/v1"
	"google.golang.org/protobuf/proto"
)

// TestRoomCapRefusesTheNextRoom bounds live rooms across the process, not per
// connection: a fleet of connections each under its own limiter must still
// hit a ceiling.
func TestRoomCapRefusesTheNextRoom(t *testing.T) {
	_, url := newTestServer(t, Config{MaxRooms: 2})

	for range 2 {
		c := dial(t, url)
		c.hello("Chủ phòng")
		c.createRoom()
		c.await("room_state")
	}

	third := dial(t, url)
	third.hello("Người thứ ba")
	third.createRoom()
	if got := third.await("error").GetError().GetCode(); got != "server_full" {
		t.Errorf("error code = %q, want server_full", got)
	}
}

// TestConnectionCapRefusesBeforeUpgrade: the refusal is an HTTP status a
// client can read, and it costs the server no socket.
func TestConnectionCapRefusesBeforeUpgrade(t *testing.T) {
	_, url := newTestServer(t, Config{MaxConnections: 1})

	first := dial(t, url)
	first.hello("Một")

	_, resp, err := websocket.Dial(t.Context(), url+"/ws", nil)
	if err == nil {
		t.Fatal("second connection was accepted past the cap")
	}
	if resp == nil || resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("want 503 before the upgrade, got %v (err %v)", resp, err)
	}
}

// TestPerIPConnectionCapRefusesBeforeUpgrade: off by default, on it refuses
// the same way the global cap does — before the upgrade, so the client reads
// an HTTP status rather than losing a socket it was never granted.
func TestPerIPConnectionCapRefusesBeforeUpgrade(t *testing.T) {
	_, url := newTestServer(t, Config{MaxConnectionsPerIP: 1})

	first := dial(t, url)
	first.hello("Một")

	_, resp, err := websocket.Dial(t.Context(), url+"/ws", nil)
	if err == nil {
		t.Fatal("a second connection from the same address was accepted past the per-IP cap")
	}
	if resp == nil || resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("want 503 before the upgrade, got %v (err %v)", resp, err)
	}
}

// TestPerIPConnectionCapDefaultsOnWithATrustedProxy: once the server can tell clients
// apart, one of them cannot hold every slot unless an operator says it may.
func TestPerIPConnectionCapDefaultsOnWithATrustedProxy(t *testing.T) {
	_, url := newTestServer(t, Config{TrustedProxies: []string{"192.0.2.1"}})

	for range defaultMaxConnectionsPerIP {
		dial(t, url).hello("Người chơi")
	}
	_, resp, err := websocket.Dial(t.Context(), url+"/ws", nil)
	if err == nil {
		t.Fatal("a connection past the default cap was accepted")
	}
	if resp == nil || resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("want 503 before the upgrade, got %v (err %v)", resp, err)
	}
}

// TestPerIPConnectionCapIsOffByDefault: a zero MaxConnectionsPerIP must not
// refuse anything — most players share an address behind one NAT egress, and
// with no trusted proxy to tell them apart, the cap stays off.
func TestPerIPConnectionCapIsOffByDefault(t *testing.T) {
	_, url := newTestServer(t, Config{})

	for range 3 {
		c := dial(t, url)
		c.hello("Người chơi")
	}
}

// TestPerIPConnectionCapReleasesOnDisconnect: the slot a closed connection
// held must be free for the next one, or the cap would starve an address
// permanently after its first burst of reconnects.
func TestPerIPConnectionCapReleasesOnDisconnect(t *testing.T) {
	_, url := newTestServer(t, Config{MaxConnectionsPerIP: 1})

	first := dial(t, url)
	first.hello("Một")
	_ = first.conn.Close(websocket.StatusNormalClosure, "")
	settle()

	second := dial(t, url)
	second.hello("Hai")
}

// TestHandshakeFloodIsRefusedBeforeTheUpgrade: connecting and closing at speed costs
// a refused request, not a session.
func TestHandshakeFloodIsRefusedBeforeTheUpgrade(t *testing.T) {
	_, url := newTestServer(t, Config{})

	for range 2 * handshakeBurst {
		conn, resp, err := websocket.Dial(t.Context(), url+"/ws", nil)
		if err == nil {
			_ = conn.CloseNow()
			continue
		}
		if resp == nil || resp.StatusCode != http.StatusTooManyRequests {
			t.Fatalf("want 429 from the limiter, got %v (err %v)", resp, err)
		}
		return
	}
	t.Errorf("%d handshakes in a burst were all accepted", 2*handshakeBurst)
}

// TestSeatlessConnectionIsClosedWhenIdle: answering pings is not playing, and one
// address must not be able to hold slots by doing only that.
func TestSeatlessConnectionIsClosedWhenIdle(t *testing.T) {
	_, url := newTestServer(t, Config{}, func(s *Server) { s.hub.seatlessIdleFor = 200 * time.Millisecond })
	c := dial(t, url)
	c.hello("Người chơi")

	if got := c.await("error").GetError().GetCode(); got != string(codeSessionIdle) {
		t.Errorf("error code = %q, want session_idle", got)
	}
	if _, err := c.read(); err == nil {
		t.Error("the connection stayed open after it was told it had been idle")
	}
}

// TestSeatedOrQueuedConnectionIsNotClosedAsIdle: both of those have a reason to wait.
func TestSeatedOrQueuedConnectionIsNotClosedAsIdle(t *testing.T) {
	const window = 200 * time.Millisecond
	_, url := newTestServer(t, Config{}, func(s *Server) { s.hub.seatlessIdleFor = window })

	seated := dial(t, url)
	seated.hello("Chủ phòng")
	seated.createRoom()
	seated.await("room_state")

	queued := dial(t, url)
	queued.hello("Khách")
	queued.quickMatch()
	queued.await("quick_match_status")

	time.Sleep(3 * window)

	seated.quietUntilPong("error")
	queued.quietUntilPong("error")
}

// TestLiveRoomsPerAddressAreCapped: a solo room can be kept alive indefinitely, so the
// rate limit alone cannot stop one address filling the room ceiling given time.
func TestLiveRoomsPerAddressAreCapped(t *testing.T) {
	h := handlerHub(t)
	h.maxRooms = 2 * maxRoomsPerAddress

	var rooms []*room
	for range maxRoomsPerAddress {
		r, err := h.newRegisteredRoom(roomModeLocal, "198.51.100.7")
		if err != nil {
			t.Fatalf("room %d of the allowance was refused: %v", len(rooms), err)
		}
		rooms = append(rooms, r)
	}
	if _, err := h.newRegisteredRoom(roomModeLocal, "198.51.100.7"); !errors.Is(err, errAddressFull) {
		t.Fatalf("err = %v past the allowance, want errAddressFull", err)
	}
	if _, err := h.newRegisteredRoom(roomModeLocal, "198.51.100.8"); err != nil {
		t.Errorf("another address was refused: %v", err)
	}

	rooms[0].cancel()
	deadline := time.Now().Add(5 * time.Second)
	for {
		_, err := h.newRegisteredRoom(roomModeLocal, "198.51.100.7")
		if err == nil {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("an evicted room did not release its address's slot: %v", err)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// TestUntrustedForwardedRequestWarnsOnce: a proxy nobody declared puts every player on
// one rate limit, and nothing else in the logs would say so.
func TestUntrustedForwardedRequestWarnsOnce(t *testing.T) {
	var logged bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logged, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })

	s := &Server{}
	for range 3 {
		r := httptest.NewRequest(http.MethodGet, "/ws", nil)
		r.RemoteAddr = "203.0.113.9:4000"
		r.Header.Set("X-Forwarded-For", "198.51.100.7")
		if got := s.clientIP(r); got != "203.0.113.9" {
			t.Errorf("got %q, want the peer", got)
		}
	}
	if n := strings.Count(logged.String(), "OANQUAN_TRUSTED_PROXIES"); n != 1 {
		t.Errorf("warned %d times, want once: %s", n, logged.String())
	}
}

// TestClosedSeatlessConnectionsAreNotRetained: such a connection can never be resumed,
// so keeping it for the grace window lets churn alone hold one session per connect.
func TestClosedSeatlessConnectionsAreNotRetained(t *testing.T) {
	api, url := newTestServer(t, Config{GraceFor: time.Minute})

	for range 20 {
		c := dial(t, url)
		c.hello("Người chơi")
		_ = c.conn.Close(websocket.StatusNormalClosure, "")
	}

	deadline := time.Now().Add(5 * time.Second)
	for {
		api.hub.mu.Lock()
		held := len(api.hub.sessions)
		api.hub.mu.Unlock()
		if held == 0 {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%d closed seatless sessions still held", held)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// TestSeatedConnectionKeepsItsTokenAfterItCloses: the other half of the same rule. A
// seat is what a resume comes back for, so its token outlives the socket.
func TestSeatedConnectionKeepsItsTokenAfterItCloses(t *testing.T) {
	api, url := newTestServer(t, Config{GraceFor: time.Minute})
	c := dial(t, url)
	welcome := c.hello("Chủ phòng")
	c.createRoom()
	c.await("room_state")
	_ = c.conn.Close(websocket.StatusNormalClosure, "")
	settle()

	if _, ok := api.hub.resumable(welcome.GetResumeToken()); !ok {
		t.Error("a seated connection's token did not outlive its socket")
	}
}

// TestFrameFloodClosesTheConnection: a message that matches no dispatch arm
// used to be free at line rate. Now every frame is metered before it is
// decoded, and a flood is closed rather than throttled.
func TestFrameFloodClosesTheConnection(t *testing.T) {
	_, url := newTestServer(t, Config{})
	c := dial(t, url)
	c.hello("Người thử")

	empty, _ := proto.Marshal(&pb.ClientMessage{})
	for range frameBurst + 20 {
		if err := c.conn.Write(c.ctx, websocket.MessageBinary, empty); err != nil {
			return // closed on us mid-flood, which is the point
		}
	}
	// Each frame within the burst is answered as unknown, so the close arrives
	// after those replies rather than in place of them.
	for range 2 * (frameBurst + 20) {
		_, _, err := c.conn.Read(c.ctx)
		if err != nil {
			return
		}
	}
	t.Error("connection survived a frame flood")
}

// TestClientIPTrustsOnlyConfiguredProxies covers the three shapes the limiter
// key can take: no proxy configured, a trusted proxy carrying a forwarded
// chain, and a forged header from a peer that is not a proxy.
func TestClientIPTrustsOnlyConfiguredProxies(t *testing.T) {
	req := func(remote, xff string) *http.Request {
		r := httptest.NewRequest(http.MethodGet, "/ws", nil)
		r.RemoteAddr = remote
		if xff != "" {
			r.Header.Set("X-Forwarded-For", xff)
		}
		return r
	}

	plain := &Server{}
	if got := plain.clientIP(req("203.0.113.9:4000", "10.0.0.1")); got != "203.0.113.9" {
		t.Errorf("no proxies configured: got %q, want the peer", got)
	}

	s := &Server{proxies: parsePrefixes([]string{"127.0.0.1", "10.0.0.0/8", "not-an-address"})}
	cases := []struct{ remote, xff, want string }{
		// The proxy appended the client; the client forged nothing.
		{"127.0.0.1:5000", "198.51.100.7", "198.51.100.7"},
		// Two trusted hops behind the peer, then the client.
		{"127.0.0.1:5000", "198.51.100.7, 10.1.2.3", "198.51.100.7"},
		// The client forged a header; the proxy appended the real address
		// after it, and the rightmost untrusted entry wins.
		{"10.9.9.9:5000", "1.2.3.4, 198.51.100.7", "198.51.100.7"},
		// A peer that is not a proxy is taken at its socket address, header
		// or not.
		{"203.0.113.9:4000", "198.51.100.7", "203.0.113.9"},
		// A garbage hop falls back to the proxy itself rather than keying a
		// bucket on whatever was typed.
		{"127.0.0.1:5000", "not an ip", "127.0.0.1"},
		// An IPv4-mapped peer still matches its IPv4 prefix.
		{"[::ffff:127.0.0.1]:5000", "198.51.100.7", "198.51.100.7"},
		// A client's key is the address it owns, whichever way it arrived.
		{"[::ffff:203.0.113.9]:4000", "", "203.0.113.9"},
		{"[2001:db8:1:2:aaaa::1]:4000", "", "2001:db8:1:2::/64"},
		{"127.0.0.1:5000", "2001:db8:1:2:bbbb::7", "2001:db8:1:2::/64"},
	}
	for _, tc := range cases {
		if got := s.clientIP(req(tc.remote, tc.xff)); got != tc.want {
			t.Errorf("remote=%s xff=%q: got %q, want %q", tc.remote, tc.xff, got, tc.want)
		}
	}
}

// TestIdleRoomReleasesItsSeats: a room that closes on its idle clock must let
// go of the connections still sitting in it, or they are stuck pointing at a
// goroutine that has exited and can never be seated cleanly again.
func TestIdleRoomReleasesItsSeats(t *testing.T) {
	api, url := newTestServer(t, Config{IdleFor: 200 * time.Millisecond})
	host := dial(t, url)
	host.hello("Chủ phòng")
	host.createRoom()
	host.await("room_state")

	if got := host.await("error").GetError().GetCode(); got != "room_idle_closed" {
		t.Fatalf("error code = %q, want room_idle_closed", got)
	}
	settle()
	if n := api.hub.roomCount(); n != 0 {
		t.Fatalf("%d rooms still registered after the idle close", n)
	}

	// Released, not merely tolerated: it must not still point at the dead room,
	// which would answer this as busy instead of as no room at all.
	host.say("x")
	if got := host.await("error").GetError().GetCode(); got != "not_in_a_room" {
		t.Errorf("chat after the idle close returned %q, want not_in_a_room", got)
	}

	// The connection is free again: a second room opens and seats it.
	host.createRoom()
	if host.await("room_state").GetRoomState().GetRoomCode() == "" {
		t.Error("could not be seated in a new room after the idle close")
	}
}
