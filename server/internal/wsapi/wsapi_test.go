package wsapi

import (
	"context"
	"fmt"
	"math/rand/v2"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	pb "github.com/tiennm99dev/oanquan/server/gen/oanquan/v1"
	"github.com/tiennm99dev/oanquan/server/internal/bot"
	"github.com/tiennm99dev/oanquan/server/internal/rules"
	"google.golang.org/protobuf/proto"
)

// Shared test harness: a server on a real socket, a real coder/websocket client,
// and the helpers every topic file below drives a room through.

type testClient struct {
	// welcome is what hello was answered with.
	welcome *pb.Welcome
	t       *testing.T
	conn    *websocket.Conn
	ctx     context.Context
}

// newTestServer starts a server on a real socket. opts adjust the *Server before
// it accepts a connection, for the few knobs Config does not expose.
//
// AnimationScale stays 0 unless a test sets it, so every turn is instant.
func newTestServer(t *testing.T, cfg Config, opts ...func(*Server)) (*Server, string) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)

	if cfg.TurnLimit == 0 {
		cfg.TurnLimit = 30 * time.Second
	}
	if cfg.GraceFor == 0 {
		cfg.GraceFor = time.Second
	}
	// Long enough that no test loses its lobby to the idle clock. The tests that
	// exercise that clock set their own.
	if cfg.IdleFor == 0 {
		cfg.IdleFor = 30 * time.Second
	}

	api := NewServer(ctx, cfg)
	for _, opt := range opts {
		opt(api)
	}
	hs := httptest.NewServer(api)
	t.Cleanup(func() {
		api.Shutdown()
		hs.Close()
	})
	return api, "ws" + strings.TrimPrefix(hs.URL, "http")
}

// instantBots keeps the real strategies and removes their thinking pause, so a
// test can play a whole game without waiting it out.
func instantBots(s *Server) {
	s.hub.newStrategy = func(d bot.Difficulty, rng *rand.Rand) (bot.Strategy, error) {
		strategy, err := bot.New(d, rng)
		if err != nil {
			return nil, err
		}
		return noPause{strategy}, nil
	}
}

type noPause struct{ bot.Strategy }

func (noPause) ThinkingDelay() time.Duration { return 0 }

// fullSpeed takes the rate limits off the connection, for a test playing faster
// than a person clicks.
func fullSpeed(s *Server) {
	s.hub.tuneSession = func(sess *session) {
		now := time.Now()
		sess.submitLimiter = newBucket(1e6, 1e6, now)
		sess.frameLimiter = newBucket(1e6, 1e6, now)
	}
}

// startFrom makes every game in the server begin from p.
func startFrom(p rules.Position) func(*Server) {
	return func(s *Server) {
		s.hub.newGame = func(rules.Seat) *rules.Game { return rules.Resume(p) }
	}
}

// oneMoveFromEnd is a position where SeatA playing square 3 in direction CCW
// captures the last quan stone, which ends the game. Its stones total 70.
func oneMoveFromEnd() rules.Position {
	var p rules.Position
	p.Small[3] = 1
	p.Small[6] = 5
	p.HasQuan = [2]bool{false, true}
	p.Captured = [2]int16{27, 27}
	p.ToMove = rules.SeatA
	return p
}

// oneMoveFromEndFor is oneMoveFromEnd for either seat. SeatB's move is square 9 in
// direction CCW.
func oneMoveFromEndFor(first rules.Seat) rules.Position {
	if first == rules.SeatA {
		return oneMoveFromEnd()
	}
	var p rules.Position
	p.Small[9] = 1
	p.Small[0] = 5
	p.HasQuan = [2]bool{true, false}
	p.Captured = [2]int16{27, 27}
	p.ToMove = rules.SeatB
	return p
}

// endingSquare is the square whose CCW move ends a oneMoveFromEndFor game.
func endingSquare(toMove pb.Seat) uint32 {
	if toMove == pb.Seat_SEAT_B {
		return 9
	}
	return 3
}

func dial(t *testing.T, url string) *testClient {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)

	conn, _, err := websocket.Dial(ctx, url+"/ws", nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	// A long sowing is a large frame, and the server puts no limit on what it
	// sends. The browser has no such limit either.
	conn.SetReadLimit(-1)
	t.Cleanup(func() { _ = conn.Close(websocket.StatusNormalClosure, "") })

	return &testClient{t: t, conn: conn, ctx: ctx}
}

func (c *testClient) send(m *pb.ClientMessage) {
	c.t.Helper()
	raw, err := proto.Marshal(m)
	if err != nil {
		c.t.Fatalf("marshal: %v", err)
	}
	if err := c.conn.Write(c.ctx, websocket.MessageBinary, raw); err != nil {
		c.t.Fatalf("write: %v", err)
	}
}

func (c *testClient) recv() *pb.ServerMessage {
	c.t.Helper()
	m, err := c.read()
	if err != nil {
		c.t.Fatalf("read: %v", err)
	}
	return m
}

// read is recv without the Fatal, so await can report what it did see before
// giving up. A timeout closes the socket, as coder/websocket always does when a
// read's context ends, so it is only for a failure.
func (c *testClient) read() (*pb.ServerMessage, error) {
	ctx, cancel := context.WithTimeout(c.ctx, 10*time.Second)
	defer cancel()

	typ, raw, err := c.conn.Read(ctx)
	if err != nil {
		return nil, err
	}
	if typ != websocket.MessageBinary {
		return nil, fmt.Errorf("expected a binary frame, got %v", typ)
	}
	var m pb.ServerMessage
	if err := proto.Unmarshal(raw, &m); err != nil {
		return nil, fmt.Errorf("unmarshal: %w", err)
	}
	return &m, nil
}

// await reads until a message of the wanted case arrives, so a test states the
// event it cares about rather than every frame that precedes it. A failure names
// every frame it skipped, since the one that arrived instead is almost always the
// explanation.
func (c *testClient) await(want string) *pb.ServerMessage {
	c.t.Helper()
	var seen []string
	for range 20 {
		m, err := c.read()
		if err != nil {
			c.t.Fatalf("awaiting %q: read: %v (skipped %v)", want, err, seen)
		}
		if payloadCase(m) == want {
			return m
		}
		seen = append(seen, describe(m))
	}
	c.t.Fatalf("never received a %q message (skipped %v)", want, seen)
	return nil
}

// errorCodeOf awaits the next error and returns its code.
func (c *testClient) errorCodeOf() string {
	c.t.Helper()
	return c.await("error").GetError().GetCode()
}

// describe names a skipped frame, with the error code when it is one.
func describe(m *pb.ServerMessage) string {
	if e := m.GetError(); e != nil {
		return "error:" + e.GetCode()
	}
	return payloadCase(m)
}

func payloadCase(m *pb.ServerMessage) string {
	switch m.GetPayload().(type) {
	case *pb.ServerMessage_Welcome:
		return "welcome"
	case *pb.ServerMessage_GameStarted:
		return "game_started"
	case *pb.ServerMessage_TurnPlayed:
		return "turn_played"
	case *pb.ServerMessage_MoveRejected:
		return "move_rejected"
	case *pb.ServerMessage_GameOver:
		return "game_over"
	case *pb.ServerMessage_Error:
		return "error"
	case *pb.ServerMessage_Pong:
		return "pong"
	case *pb.ServerMessage_RoomState:
		return "room_state"
	case *pb.ServerMessage_ChatMessage:
		return "chat_message"
	case *pb.ServerMessage_ChatHistory:
		return "chat_history"
	case *pb.ServerMessage_QuickMatchStatus:
		return "quick_match_status"
	}
	// Named rather than empty: a missing arm here makes every await for that
	// message time out with nothing to say about why.
	return fmt.Sprintf("unmapped(%T)", m.GetPayload())
}

// mySlot is the recipient's own row in a RoomState, which is the only place their
// role and their readiness live.
func mySlot(state *pb.RoomState) *pb.PlayerSlot {
	for _, p := range state.GetPlayers() {
		if p.GetIsMe() {
			return p
		}
	}
	return nil
}

// otherSlot is the other player, or nil when the recipient is alone in the room.
func otherSlot(state *pb.RoomState) *pb.PlayerSlot {
	for _, p := range state.GetPlayers() {
		if !p.GetIsMe() {
			return p
		}
	}
	return nil
}

func (c *testClient) hello(nickname string) *pb.Welcome {
	c.t.Helper()
	c.send(&pb.ClientMessage{Payload: &pb.ClientMessage_Hello{Hello: &pb.Hello{
		ProtocolVersion: ProtocolVersion,
		Nickname:        nickname,
	}}})
	c.welcome = c.await("welcome").GetWelcome()
	return c.welcome
}

func (c *testClient) play(square uint32, d pb.Direction, seq uint32) {
	c.t.Helper()
	c.send(&pb.ClientMessage{Payload: &pb.ClientMessage_PlayMove{
		PlayMove: &pb.PlayMove{Square: square, Direction: d, TurnSeq: seq},
	}})
}

func (c *testClient) startBot(d pb.Difficulty) {
	c.t.Helper()
	c.send(&pb.ClientMessage{Payload: &pb.ClientMessage_StartBotGame{
		StartBotGame: &pb.StartBotGame{Difficulty: d},
	}})
}

func (c *testClient) startLocal() {
	c.t.Helper()
	c.send(&pb.ClientMessage{Payload: &pb.ClientMessage_StartLocalGame{StartLocalGame: &pb.StartLocalGame{}}})
}

func (c *testClient) createRoom() {
	c.t.Helper()
	c.send(&pb.ClientMessage{Payload: &pb.ClientMessage_CreateRoom{CreateRoom: &pb.CreateRoom{}}})
}

func (c *testClient) joinRoom(code string) {
	c.t.Helper()
	c.send(&pb.ClientMessage{Payload: &pb.ClientMessage_JoinRoom{
		JoinRoom: &pb.JoinRoom{RoomCode: code},
	}})
}

func (c *testClient) setReady(ready bool) {
	c.t.Helper()
	c.send(&pb.ClientMessage{Payload: &pb.ClientMessage_SetReady{
		SetReady: &pb.SetReady{Ready: ready},
	}})
}

func (c *testClient) startGame() {
	c.t.Helper()
	c.send(&pb.ClientMessage{Payload: &pb.ClientMessage_StartGame{StartGame: &pb.StartGame{}}})
}

func (c *testClient) say(text string) {
	c.t.Helper()
	c.send(&pb.ClientMessage{Payload: &pb.ClientMessage_SendChat{
		SendChat: &pb.SendChat{Text: text},
	}})
}

func (c *testClient) leaveRoom() {
	c.t.Helper()
	c.send(&pb.ClientMessage{Payload: &pb.ClientMessage_LeaveRoom{LeaveRoom: &pb.LeaveRoom{}}})
}

func (c *testClient) quickMatch() {
	c.t.Helper()
	c.send(&pb.ClientMessage{Payload: &pb.ClientMessage_QuickMatch{QuickMatch: &pb.QuickMatch{}}})
}

func (c *testClient) cancelQuickMatch() {
	c.t.Helper()
	c.send(&pb.ClientMessage{
		Payload: &pb.ClientMessage_CancelQuickMatch{CancelQuickMatch: &pb.CancelQuickMatch{}},
	})
}

func (c *testClient) ping(at int64) {
	c.t.Helper()
	c.send(&pb.ClientMessage{Payload: &pb.ClientMessage_Ping{Ping: &pb.Ping{ClientTimeMs: at}}})
}

// quietUntilPong proves no frame of the unwanted kind has arrived so far, without
// ending the connection the way a timed-out read would. The server answers a ping
// in order, so everything sent before it has been read by the time the pong is.
func (c *testClient) quietUntilPong(unwanted ...string) {
	c.t.Helper()
	c.ping(1)
	for {
		m := c.recv()
		kind := payloadCase(m)
		if kind == "pong" {
			return
		}
		if slices.Contains(unwanted, kind) {
			c.t.Fatalf("received an unexpected %s", describe(m))
		}
	}
}

// silentFor asserts the client receives no message of the given kind within a
// short window. Used where the correct behaviour is that nothing happens. The read
// that times out closes the socket, so the client is finished afterwards.
func silentFor(t *testing.T, c *testClient, unwanted string, d time.Duration) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), d)
	defer cancel()

	for {
		_, raw, err := c.conn.Read(ctx)
		if err != nil {
			return // nothing arrived, which is the pass
		}
		var m pb.ServerMessage
		if err := proto.Unmarshal(raw, &m); err != nil {
			return
		}
		if payloadCase(&m) == unwanted {
			t.Fatalf("received an unexpected %q", unwanted)
		}
	}
}

// pvpLobby seats two players and stops there: the room exists, nobody is ready
// and no game has been started.
func pvpLobby(t *testing.T, url string) (host, guest *testClient, code string) {
	t.Helper()

	host = dial(t, url)
	host.hello("Chủ phòng")
	host.createRoom()
	code = host.await("room_state").GetRoomState().GetRoomCode()

	guest = dial(t, url)
	guest.hello("Khách")
	guest.joinRoom(code)
	host.await("room_state")
	guest.await("room_state")
	return host, guest, code
}

// agreeAndStart has the guest of a freshly seated pair declare ready and the owner
// start once the room has said so. The owner waits on that room_state because a
// StartGame that overtook the readiness would be refused.
func agreeAndStart(host, guest *testClient) {
	host.t.Helper()
	guest.setReady(true)
	host.await("room_state")
	host.startGame()
}

// pvpRoom seats two players and plays them into a game. It returns each player's
// own GameStarted. The room's creator holds seats[0], which plays SeatA.
func pvpRoom(t *testing.T, url string) (host, guest *testClient, hostStart, guestStart *pb.GameStarted) {
	t.Helper()
	host, guest, _ = pvpLobby(t, url)
	agreeAndStart(host, guest)
	hostStart = host.await("game_started").GetGameStarted()
	guestStart = guest.await("game_started").GetGameStarted()
	return host, guest, hostStart, guestStart
}

// lead sorts a pair into the player on turn and the one who waits.
func lead(host, guest *testClient, hostStart *pb.GameStarted) (mover, waits *testClient) {
	if hostStart.GetPosition().GetToMove() == hostStart.GetYourSeat() {
		return host, guest
	}
	return guest, host
}

// firstLegal is a legal square from a position's list.
func firstLegal(t *testing.T, p *pb.Position) uint32 {
	t.Helper()
	if len(p.GetLegalSquares()) == 0 {
		t.Fatal("the position has no legal square")
	}
	return p.GetLegalSquares()[0]
}

// resumeAs reconnects with a live token and returns the new connection, having
// consumed its Welcome.
func resumeAs(t *testing.T, url, nickname, token string) *testClient {
	t.Helper()

	c := dial(t, url)
	c.send(&pb.ClientMessage{Payload: &pb.ClientMessage_Hello{Hello: &pb.Hello{
		ProtocolVersion: ProtocolVersion,
		Nickname:        nickname,
		ResumeToken:     token,
	}}})
	c.await("welcome")
	return c
}

// offlineSession builds a session with no websocket behind it, for the guarantees
// that live below the transport: who may speak for a seat, and what a full outbox
// costs the player behind it.
func offlineSession(t *testing.T, capacity int) *session {
	t.Helper()

	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	return &session{
		id:      randomToken(),
		ctx:     ctx,
		cancel:  cancel,
		out:     make(chan []byte, capacity),
		flushed: make(chan struct{}),
		// Generous rather than zero: a test about something else has no reason to
		// also be a test of rate limiting.
		submitLimiter: newBucket(1000, 1000, time.Now()),
		roomLimiter:   newBucket(1000, 1000, time.Now()),
		chatLimiter:   newBucket(1000, 1000, time.Now()),
		frameLimiter:  newBucket(1000, 1000, time.Now()),
	}
}

// queued reads whatever the session has waiting for its writer, decoded.
func queued(t *testing.T, s *session) []*pb.ServerMessage {
	t.Helper()

	var out []*pb.ServerMessage
	for {
		select {
		case raw := <-s.out:
			var m pb.ServerMessage
			if err := proto.Unmarshal(raw, &m); err != nil {
				t.Fatalf("decode: %v", err)
			}
			out = append(out, &m)
		default:
			return out
		}
	}
}

// handlerHub builds a hub for tests that drive a room's handlers directly.
func handlerHub(t *testing.T) *hub {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	return newHub(ctx, Config{TurnLimit: time.Second, GraceFor: time.Second, IdleFor: time.Minute, MaxRooms: 10})
}

// handlerRoom builds a room that is driven by direct handler calls, without its
// goroutine running.
func handlerRoom(t *testing.T, mode string) *room {
	t.Helper()
	return newRoom(handlerHub(t), "AAAAAA", mode)
}

// awaitFrame blocks on a session's outbox until a frame satisfies want, so a
// handler-level test waits on the event itself rather than on a sleep.
func awaitFrame(t *testing.T, s *session, want func(*pb.ServerMessage) bool) *pb.ServerMessage {
	t.Helper()
	timeout := time.After(5 * time.Second)
	for {
		select {
		case raw := <-s.out:
			var m pb.ServerMessage
			if err := proto.Unmarshal(raw, &m); err != nil {
				t.Fatalf("decode: %v", err)
			}
			if want(&m) {
				return &m
			}
		case <-timeout:
			t.Fatal("the awaited frame never reached the session")
		}
	}
}

// awaitNoRooms waits for the hub to forget every room it holds.
func awaitNoRooms(t *testing.T, api *Server, what string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for api.hub.roomCount() != 0 {
		if time.Now().After(deadline) {
			t.Fatalf("%s was never evicted from the hub", what)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// onlyRoom returns the code of the one room the hub holds.
func onlyRoom(t *testing.T, h *hub) string {
	t.Helper()
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.rooms) != 1 {
		t.Fatalf("the hub holds %d rooms, want 1", len(h.rooms))
	}
	for code := range h.rooms {
		return code
	}
	return ""
}
