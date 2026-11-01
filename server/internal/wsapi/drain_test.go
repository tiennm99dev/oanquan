package wsapi

import (
	"io"
	"net/http"
	"testing"

	pb "github.com/tiennm99dev/oanquan/server/gen/oanquan/v1"
)

func getStatus(t *testing.T, url string) int {
	t.Helper()
	resp, err := http.Get(url)
	if err != nil {
		t.Fatalf("GET %s: %v", url, err)
	}
	_ = resp.Body.Close()
	return resp.StatusCode
}

// TestReadyzFlipsOnDrain: /healthz is liveness and never moves; /readyz is what a
// load balancer should stop trusting once the process has started shutting down.
func TestReadyzFlipsOnDrain(t *testing.T) {
	api, url := newTestServer(t, Config{})
	httpURL := "http" + url[len("ws"):]

	if got := getStatus(t, httpURL+"/readyz"); got != http.StatusOK {
		t.Errorf("before draining: status = %d, want 200", got)
	}

	api.StartDraining()

	if got := getStatus(t, httpURL+"/readyz"); got != http.StatusServiceUnavailable {
		t.Errorf("while draining: status = %d, want 503", got)
	}
	if got := getStatus(t, httpURL+"/healthz"); got != http.StatusOK {
		t.Errorf("healthz while draining: status = %d, want 200 (liveness must not move)", got)
	}
}

// TestDrainRefusesNewRooms: a creator past the drain point is told the server is
// restarting, not that it is full. A full room might free up, a draining one never
// will. Every way of opening a room is refused the same way.
func TestDrainRefusesNewRooms(t *testing.T) {
	api, url := newTestServer(t, Config{})
	api.StartDraining()

	c := dial(t, url)
	c.hello("Người thử")
	attempts := map[string]func(){
		"create":     c.createRoom,
		"bot":        func() { c.startBot(pb.Difficulty_DIFFICULTY_EASY) },
		"local":      c.startLocal,
		"quickMatch": c.quickMatch,
	}
	for name, attempt := range attempts {
		attempt()
		if got := c.errorCodeOf(); got != "server_restarting" {
			t.Errorf("%s: error code = %q, want server_restarting", name, got)
		}
	}
	if n := len(api.hub.waiting); n != 0 {
		t.Errorf("%d sessions queued while draining", n)
	}
}

// TestLiveGameCountTracksGamesNotLobbies is the invariant a drain waits on: a room
// sitting in its lobby costs a restart nothing, and must not be counted the way a
// running game is.
func TestLiveGameCountTracksGamesNotLobbies(t *testing.T) {
	api, url := newTestServer(t, Config{}, startFrom(oneMoveFromEnd()))

	host, guest, _ := pvpLobby(t, url)
	if got := api.LiveGameCount(); got != 0 {
		t.Fatalf("a lobby with nobody playing counted as %d live games, want 0", got)
	}

	agreeAndStart(host, guest)
	start := host.await("game_started").GetGameStarted()
	guest.await("game_started")
	if got := api.LiveGameCount(); got != 1 {
		t.Fatalf("live games = %d after starting, want 1", got)
	}

	host.play(3, pb.Direction_DIRECTION_CCW, start.GetTurnSeq())
	host.await("game_over")
	if got := api.LiveGameCount(); got != 0 {
		t.Errorf("live games = %d after the game ended, want 0", got)
	}
}

// TestDrainRefusesStartGameOnAnExistingLobby covers what newRegisteredRoom's own
// drain check cannot: a lobby that existed before the drain decision has no further
// room-creation call to refuse, so the start itself has to know.
func TestDrainRefusesStartGameOnAnExistingLobby(t *testing.T) {
	api, url := newTestServer(t, Config{})
	host, guest, _ := pvpLobby(t, url)
	guest.setReady(true)
	host.await("room_state")

	api.StartDraining()

	host.startGame()
	if got := host.errorCodeOf(); got != "server_restarting" {
		t.Errorf("error code = %q, want server_restarting", got)
	}
}

// TestDrainRefusesQuickMatchAutoStart: the second seat filling after the drain
// decision must not start a game either, even though nobody sent StartGame for it to
// refuse.
func TestDrainRefusesQuickMatchAutoStart(t *testing.T) {
	r := handlerRoom(t, roomModePvP)
	r.hub.startDraining()
	first, second := offlineSession(t, 8), offlineSession(t, 8)

	r.handleCreate(createInput{sess: first, autoStart: true})
	r.handleJoin(joinInput{sess: second})

	if r.game != nil {
		t.Error("quick match auto-started a game after the drain decision")
	}
}

// TestDrainReleasesTheQuickMatchQueue: nobody queued can be paired from here on, so
// they are told now rather than left searching until the shutdown.
func TestDrainReleasesTheQuickMatchQueue(t *testing.T) {
	api, url := newTestServer(t, Config{})
	c := dial(t, url)
	c.hello("Người chơi")
	c.quickMatch()
	c.await("quick_match_status")

	api.StartDraining()

	if got := c.await("error").GetError().GetCode(); got != string(codeServerRestarting) {
		t.Errorf("error code = %q, want server_restarting", got)
	}
	if len(api.hub.waiting) != 0 {
		t.Errorf("queue = %v, want it empty", api.hub.waiting)
	}
}

// TestDrainLetsALiveGameFinish: draining must not cut a game that was already running
// short, which is the very outcome it exists to avoid.
func TestDrainLetsALiveGameFinish(t *testing.T) {
	api, url := newTestServer(t, Config{}, startFrom(oneMoveFromEnd()))
	host, guest, start, _ := pvpRoom(t, url)

	api.StartDraining()

	host.play(3, pb.Direction_DIRECTION_CCW, start.GetTurnSeq())
	host.await("game_over")
	guest.await("game_over")
	if got := api.LiveGameCount(); got != 0 {
		t.Errorf("live games = %d after the game ended during a drain, want 0", got)
	}
}

// TestShutdownNotifiesPlayersMidGame races Shutdown against in-flight reads, which is
// where cancelling the read context would destroy the socket before the notice could
// leave. Several connections rather than one: whether any single socket loses that
// race is timing.
func TestShutdownNotifiesPlayersMidGame(t *testing.T) {
	api, url := newTestServer(t, Config{}, instantBots)

	const players = 8
	clients := make([]*testClient, 0, players)
	for range players {
		c := dial(t, url)
		c.hello("Người chơi")
		c.startLocal()
		c.await("game_started")
		clients = append(clients, c)
	}

	api.Shutdown()

	for i, c := range clients {
		if got := c.errorCodeOf(); got != "server_restarting" {
			t.Errorf("client %d shutdown notice = %q, want server_restarting", i, got)
		}
	}
}

// TestVersionEndpoint: GET /version answers with exactly the string the server was
// configured with, in plain text, so a deploy check can diff it against what was just
// built without parsing anything.
func TestVersionEndpoint(t *testing.T) {
	for _, tc := range []struct{ configured, want string }{
		{"v1.2.3-test", "v1.2.3-test"},
		{"", defaultVersion},
	} {
		_, url := newTestServer(t, Config{Version: tc.configured})
		resp, err := http.Get("http" + url[len("ws"):] + "/version")
		if err != nil {
			t.Fatalf("GET /version: %v", err)
		}
		body, err := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if err != nil {
			t.Fatalf("read body: %v", err)
		}
		if got := string(body); got != tc.want {
			t.Errorf("/version = %q, want %q", got, tc.want)
		}
	}
}

// TestDebugVarsNotOnPublicMux: /debug/vars is only ever supposed to answer on the
// separate address OANQUAN_DEBUG_ADDR names.
func TestDebugVarsNotOnPublicMux(t *testing.T) {
	_, url := newTestServer(t, Config{})
	if got := getStatus(t, "http"+url[len("ws"):]+"/debug/vars"); got != http.StatusNotFound {
		t.Errorf("/debug/vars on the public mux = %d, want 404", got)
	}
}

// TestSoloRoomStartCancelsForATornDownConnection: a solo room has no lobby to wait
// in, so a ghost seat must end the room outright rather than being left to a grace
// window with no game in it.
func TestSoloRoomStartCancelsForATornDownConnection(t *testing.T) {
	r := handlerRoom(t, roomModeLocal)
	dead := offlineSession(t, 1)
	dead.cancel()

	r.handleStartLocal(startLocalInput{sess: dead})

	if r.ctx.Err() == nil {
		t.Error("a room seated only by a torn-down connection must be cancelled")
	}
	if r.game != nil {
		t.Error("a game was started against a connection that had already torn down")
	}
}
