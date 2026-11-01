package wsapi

import (
	"math/rand/v2"
	"testing"
	"time"

	"github.com/coder/websocket"
	pb "github.com/tiennm99dev/oanquan/server/gen/oanquan/v1"
	"github.com/tiennm99dev/oanquan/server/internal/bot"
	"github.com/tiennm99dev/oanquan/server/internal/rules"
	"google.golang.org/protobuf/proto"
)

// Coming back with a resume token: within the grace window, past it, and what a
// token that no longer resolves to anything gets told.

// TestResumeRestoresTheSnapshotAndTheDeadline drops a connection mid-game and brings
// it back with the resume token. A client renders this message and replays nothing,
// so it has to be the whole position.
func TestResumeRestoresTheSnapshotAndTheDeadline(t *testing.T) {
	_, url := newTestServer(t, Config{GraceFor: 5 * time.Second})

	host := dial(t, url)
	welcome := host.hello("Chủ phòng")
	host.createRoom()
	code := host.await("room_state").GetRoomState().GetRoomCode()

	guest := dial(t, url)
	guest.hello("Khách")
	guest.joinRoom(code)
	host.await("room_state")
	guest.await("room_state")
	agreeAndStart(host, guest)
	start := host.await("game_started").GetGameStarted()
	guest.await("game_started")

	mover, _ := lead(host, guest, start)
	mover.play(firstLegal(t, start.GetPosition()), pb.Direction_DIRECTION_CCW, start.GetTurnSeq())
	played := host.await("turn_played").GetTurnPlayed()
	guest.await("turn_played")

	_ = host.conn.Close(websocket.StatusGoingAway, "")

	// Presence is part of the room's state, so the seat being held is something the
	// other player reads there rather than in a message of its own.
	if away := otherSlot(guest.await("room_state").GetRoomState()); away == nil || away.GetConnected() {
		t.Error("opponent should be shown as away while the seat is held")
	}

	back := resumeAs(t, url, "Chủ phòng", welcome.GetResumeToken())
	restored := back.await("game_started").GetGameStarted()
	if !proto.Equal(restored.GetPosition(), played.GetPosition()) {
		t.Errorf("resumed on %v, want %v", restored.GetPosition(), played.GetPosition())
	}
	if restored.GetDeadlineUnixMs() != played.GetDeadlineUnixMs() {
		t.Errorf("resumed with deadline %d, want %d", restored.GetDeadlineUnixMs(), played.GetDeadlineUnixMs())
	}
	if restored.GetTurnSeq() != played.GetTurnSeq() {
		t.Errorf("resumed on seq %d, want %d", restored.GetTurnSeq(), played.GetTurnSeq())
	}
	if restored.GetYourSeat() != start.GetYourSeat() {
		t.Errorf("resumed in seat %v, want %v", restored.GetYourSeat(), start.GetYourSeat())
	}

	if here := otherSlot(guest.await("room_state").GetRoomState()); here == nil || !here.GetConnected() {
		t.Error("the opponent should be shown as back")
	}

	// And the game carries on from it.
	moverNow := back
	if restored.GetPosition().GetToMove() != restored.GetYourSeat() {
		moverNow = guest
	}
	moverNow.play(firstLegal(t, restored.GetPosition()), pb.Direction_DIRECTION_CCW, restored.GetTurnSeq())
	back.await("turn_played")
}

// TestExpiredWindowForfeits: nobody comes back, and the player who stayed wins even
// when the one who dropped was ahead.
func TestExpiredWindowForfeits(t *testing.T) {
	ahead := oneMoveFromEnd()
	ahead.Captured = [2]int16{50, 4}
	_, url := newTestServer(t, Config{GraceFor: 200 * time.Millisecond}, startFrom(ahead))
	host, guest, _, _ := pvpRoom(t, url)

	_ = host.conn.Close(websocket.StatusGoingAway, "")

	over := guest.await("game_over").GetGameOver()
	if over.GetReason() != pb.GameEndReason_GAME_END_REASON_OPPONENT_LEFT {
		t.Errorf("reason = %v, want OPPONENT_LEFT", over.GetReason())
	}
	if over.GetWinner() != pb.Seat_SEAT_B {
		t.Errorf("winner = %v, want the player who stayed", over.GetWinner())
	}
	if state := guest.await("room_state").GetRoomState(); otherSlot(state) != nil || !mySlot(state).GetIsOwner() {
		t.Errorf("the seat was not vacated: %v", state)
	}
}

// TestRetryWithTheOldTokenAfterADroppedResume: the replacement token exists only in a
// Welcome the client may never have read. Losing that connection must not cost the
// seat when the client comes back with the only token it has.
func TestRetryWithTheOldTokenAfterADroppedResume(t *testing.T) {
	_, url := newTestServer(t, Config{GraceFor: 5 * time.Second})
	host, guest, start, _ := pvpRoom(t, url)
	token := host.welcome.GetResumeToken()

	_ = host.conn.Close(websocket.StatusAbnormalClosure, "")
	guest.await("room_state")

	first := resumeAs(t, url, "Chủ phòng", token)
	first.await("game_started")
	guest.await("room_state")

	_ = first.conn.Close(websocket.StatusAbnormalClosure, "")
	guest.await("room_state")

	second := resumeAs(t, url, "Chủ phòng", token)
	restored := second.await("game_started").GetGameStarted()
	if !proto.Equal(restored.GetPosition(), start.GetPosition()) {
		t.Errorf("the retry resumed on %v, want %v", restored.GetPosition(), start.GetPosition())
	}
}

// TestDroppedResumeWhoseConnectionDiedFirstKeepsTheSeat: the new connection is gone
// before the room even takes the resume, so the seat must stay reachable through the
// presented token.
func TestDroppedResumeWhoseConnectionDiedFirstKeepsTheSeat(t *testing.T) {
	r := handlerRoom(t, roomModePvP)
	host, guest := offlineSession(t, 64), offlineSession(t, 64)
	host.hub, host.resumeToken = r.hub, "first-token"
	r.hub.register(host)
	r.handleCreate(createInput{sess: host})
	r.handleJoin(joinInput{sess: guest})

	dead, retry := offlineSession(t, 64), offlineSession(t, 64)
	dead.hub, dead.resumeToken = r.hub, "dead-token"
	dead.close()
	r.handleResume(resumeInput{player: "p1", sess: dead, prior: host, token: "first-token"})

	prior, ok := r.hub.resumable("first-token")
	if !ok || prior != dead {
		t.Fatalf("the presented token resolves to %v (%v), want the connection that took the seat", prior, ok)
	}
	r.handleResume(resumeInput{player: "p1", sess: retry, prior: prior, token: "first-token"})
	if r.seatOf("p1").sess != retry {
		t.Error("the retry did not get the seat back")
	}
}

// TestDisplacedTabCannotDisplaceTheOtherBack: a duplicated tab shares one token, and
// each resume closes the other tab's socket. Unless one of them is refused, the two
// take the seat from each other for as long as the window lasts.
func TestDisplacedTabCannotDisplaceTheOtherBack(t *testing.T) {
	_, url := newTestServer(t, Config{GraceFor: 5 * time.Second})
	host, _, _, _ := pvpRoom(t, url)
	shared := host.welcome.GetResumeToken()

	duplicate := dial(t, url)
	duplicate.send(&pb.ClientMessage{Payload: &pb.ClientMessage_Hello{Hello: &pb.Hello{
		ProtocolVersion: ProtocolVersion,
		Nickname:        "Chủ phòng",
		ResumeToken:     shared,
	}}})
	duplicateToken := duplicate.await("welcome").GetWelcome().GetResumeToken()
	duplicate.await("game_started")

	// The original tab comes back on the shared token and wins the seat...
	original := resumeAs(t, url, "Chủ phòng", shared)
	original.await("game_started")

	// ...and the duplicate, which had stored its own, is told it is over.
	again := resumeAs(t, url, "Chủ phòng", duplicateToken)
	if code := again.errorCodeOf(); code != "session_not_resumable" {
		t.Errorf("the displaced tab got %q, want session_not_resumable", code)
	}
}

// TestPresentedTokenExpiresWithTheWindow: keeping the old token valid must not make it
// valid for good.
func TestPresentedTokenExpiresWithTheWindow(t *testing.T) {
	const grace = 300 * time.Millisecond
	api, url := newTestServer(t, Config{GraceFor: grace})
	host, _, _, _ := pvpRoom(t, url)
	token := host.welcome.GetResumeToken()

	_ = host.conn.Close(websocket.StatusAbnormalClosure, "")
	back := resumeAs(t, url, "Chủ phòng", token)
	back.await("game_started")

	time.Sleep(grace + 200*time.Millisecond)
	if _, ok := api.hub.resumable(token); ok {
		t.Error("the presented token still resolves after its window")
	}
}

// TestOldTokenCannotTakeARefilledSeat: seat ids are reused. A player who dropped and
// lost the seat must be refused, not dropped into whoever holds the id now. Driven
// directly because over the wire the token expires with the same window.
func TestOldTokenCannotTakeARefilledSeat(t *testing.T) {
	r := handlerRoom(t, roomModePvP)
	host, alice, carol, returning := offlineSession(t, 64), offlineSession(t, 64), offlineSession(t, 64), offlineSession(t, 64)

	r.handleCreate(createInput{sess: host})
	r.handleJoin(joinInput{sess: alice})
	r.holdSeat(r.seatOf("p2"))
	r.vacate(r.seatOf("p2"))

	r.handleJoin(joinInput{sess: carol})
	r.holdSeat(r.seatOf("p2")) // Carol is away, on the seat Alice used to hold
	queued(t, returning)

	r.handleResume(resumeInput{player: "p2", sess: returning, prior: alice})
	got := queued(t, returning)
	if len(got) != 1 || got[0].GetError().GetCode() != string(codeSessionNotResumable) {
		t.Fatalf("an old token got %v, want session_not_resumable", got)
	}
	if r.seatOf("p2").heldFor != carol {
		t.Error("the refused resume disturbed the seat's real occupant")
	}

	r.handleResume(resumeInput{player: "p2", sess: returning, prior: carol})
	if r.seatOf("p2").sess != returning {
		t.Error("the real occupant's resume did not restore their seat")
	}
}

// awaitResultReplay reads a resume's frames up to the replayed result and returns
// it with the final position that came with it.
func awaitResultReplay(t *testing.T, back *testClient) (*pb.GameStarted, *pb.GameOver) {
	t.Helper()
	var order []string
	var final *pb.GameStarted
	for {
		m := back.recv()
		order = append(order, payloadCase(m))
		if s := m.GetGameStarted(); s != nil {
			final = s
		}
		if over := m.GetGameOver(); over != nil {
			if final == nil {
				t.Fatalf("frames = %v: the result came with no position to show it on", order)
			}
			return final, over
		}
		if len(order) > 6 {
			t.Fatalf("no game_over replayed after the resume: %v", order)
		}
	}
}

// TestResultOfAGameThatEndedWhileAwayIsDeliveredOnResume: the player comes back to
// the room the game returned to, and is owed the result, the board it ended on, and
// a room state that says nothing is being played.
func TestResultOfAGameThatEndedWhileAwayIsDeliveredOnResume(t *testing.T) {
	_, url := newTestServer(t, Config{GraceFor: 10 * time.Second}, startFrom(oneMoveFromEnd()))
	host, guest, start, _ := pvpRoom(t, url)
	guestToken := guest.welcome.GetResumeToken()

	_ = guest.conn.Close(websocket.StatusAbnormalClosure, "")
	host.await("room_state") // the guest is away

	host.play(3, pb.Direction_DIRECTION_CCW, start.GetTurnSeq())
	played := host.await("turn_played").GetTurnPlayed()
	live := host.await("game_over").GetGameOver()

	back := resumeAs(t, url, "Khách", guestToken)
	final, over := awaitResultReplay(t, back)
	if !proto.Equal(over, live) {
		t.Errorf("replayed %v, the game ended %v", over, live)
	}
	if !proto.Equal(final.GetPosition(), played.GetPosition()) {
		t.Errorf("replayed the board %v, the game ended on %v", final.GetPosition(), played.GetPosition())
	}
	if final.GetYourSeat() != pb.Seat_SEAT_B {
		t.Errorf("replayed seat %v, want the guest's", final.GetYourSeat())
	}
	if back.await("room_state").GetRoomState().GetGameInProgress() {
		t.Error("the room state after a finished game claims one is still running")
	}

	// Once per resume.
	back.quietUntilPong("game_over")
}

// TestResumeGetsTheResultOfAGameThatEndedWhileItsSocketLookedOpen: a socket that has
// gone silent still counts as connected until the keepalive notices, so the result
// is queued to a seat whose player never sees it. The resume has to carry it anyway.
func TestResumeGetsTheResultOfAGameThatEndedWhileItsSocketLookedOpen(t *testing.T) {
	_, url := newTestServer(t, Config{GraceFor: 10 * time.Second}, startFrom(oneMoveFromEnd()))
	host, guest, start, _ := pvpRoom(t, url)

	// The guest's socket stays open and nothing reads it from here on.
	host.play(3, pb.Direction_DIRECTION_CCW, start.GetTurnSeq())
	live := host.await("game_over").GetGameOver()
	host.await("room_state")

	back := resumeAs(t, url, "Khách", guest.welcome.GetResumeToken())
	if _, over := awaitResultReplay(t, back); !proto.Equal(over, live) {
		t.Errorf("replayed %v, the game ended %v", over, live)
	}
}

// TestRefreshAfterAGameShowsItsResultAgain: nothing proves a client read the frame
// that ended the game, and showing a result twice costs nothing, so every resume until
// the next game gets it.
func TestRefreshAfterAGameShowsItsResultAgain(t *testing.T) {
	_, url := newTestServer(t, Config{}, startFrom(oneMoveFromEnd()))
	host, guest, start, _ := pvpRoom(t, url)

	host.play(3, pb.Direction_DIRECTION_CCW, start.GetTurnSeq())
	live := host.await("game_over").GetGameOver()
	guest.await("game_over")
	host.await("room_state")

	_ = host.conn.Close(websocket.StatusAbnormalClosure, "")
	back := resumeAs(t, url, "Chủ phòng", host.welcome.GetResumeToken())
	if _, over := awaitResultReplay(t, back); !proto.Equal(over, live) {
		t.Errorf("replayed %v, the game ended %v", over, live)
	}
}

// TestResultReplayNamesAPlayerWhoForfeited: the leaver's seat is gone by the time the
// player who stayed reloads, and the result still has to say who they beat.
func TestResultReplayNamesAPlayerWhoForfeited(t *testing.T) {
	_, url := newTestServer(t, Config{GraceFor: 5 * time.Second})
	host, guest, _, _ := pvpRoom(t, url)

	host.leaveRoom()
	guest.await("game_over")
	guest.await("room_state")

	_ = guest.conn.Close(websocket.StatusAbnormalClosure, "")
	back := resumeAs(t, url, "Khách", guest.welcome.GetResumeToken())
	final, over := awaitResultReplay(t, back)
	if over.GetReason() != pb.GameEndReason_GAME_END_REASON_OPPONENT_LEFT {
		t.Errorf("reason = %v, want OPPONENT_LEFT", over.GetReason())
	}
	if len(final.GetPlayers()) != 2 {
		t.Errorf("the replay names %d players, want both: %v", len(final.GetPlayers()), final.GetPlayers())
	}
}

// TestNextGameForgetsTheLastResult: a resume during the next game is that game's
// business, and must not be shown how the last one ended.
func TestNextGameForgetsTheLastResult(t *testing.T) {
	r := handlerRoom(t, roomModePvP)
	host, guest := offlineSession(t, 64), offlineSession(t, 64)

	r.handleCreate(createInput{sess: host})
	r.handleJoin(joinInput{sess: guest})
	r.beginGame()
	r.forfeit(rules.SeatB)
	if r.seatOf("p1").resultReplay == nil || r.seatOf("p2").resultReplay == nil {
		t.Fatal("a finished game left a seat with no result to replay")
	}

	r.beginGame()
	if r.seatOf("p1").resultReplay != nil || r.seatOf("p2").resultReplay != nil {
		t.Error("a new game kept the last game's result")
	}
}

// TestRoomStateSaysWhetherAGameIsRunning: a client works out whether its board is
// stale from this one field, so it has to be right in a lobby and during a game.
func TestRoomStateSaysWhetherAGameIsRunning(t *testing.T) {
	_, url := newTestServer(t, Config{GraceFor: 5 * time.Second})

	host := dial(t, url)
	host.hello("Chủ phòng")
	host.createRoom()
	if host.await("room_state").GetRoomState().GetGameInProgress() {
		t.Error("an empty lobby claims a game is running")
	}
	_, guest, _, _ := pvpRoom(t, url)
	token := guest.welcome.GetResumeToken()

	_ = guest.conn.Close(websocket.StatusAbnormalClosure, "")
	back := resumeAs(t, url, "Khách", token)
	if !back.await("room_state").GetRoomState().GetGameInProgress() {
		t.Error("a resume into a running game was told nothing is running")
	}
}

// TestSoloResumeRestoresTheGame: a reload is the commonest thing that happens to a
// solo game. There is no lobby state to send, only the position.
func TestSoloResumeRestoresTheGame(t *testing.T) {
	for _, tc := range soloModes {
		t.Run(tc.name, func(t *testing.T) {
			_, url := newTestServer(t, Config{GraceFor: 5 * time.Second}, instantBots, startFrom(rules.Start(rules.SeatA)))
			c := dial(t, url)
			welcome := c.hello("Người chơi")
			tc.start(c)
			start := c.await("game_started").GetGameStarted()

			_ = c.conn.Close(websocket.StatusAbnormalClosure, "")

			back := resumeAs(t, url, "Người chơi", welcome.GetResumeToken())
			restored := back.await("game_started").GetGameStarted()
			if !proto.Equal(restored, start) {
				t.Errorf("resumed on %v, want %v", restored, start)
			}
			back.quietUntilPong("room_state", "error")
		})
	}
}

// slowBot makes a game's bot wait before it answers, so a test has a moment in which
// the player can drop out while it thinks.
func slowBot(delay time.Duration) func(*Server) {
	return func(s *Server) {
		s.hub.newStrategy = func(d bot.Difficulty, rng *rand.Rand) (bot.Strategy, error) {
			strategy, err := bot.New(d, rng)
			if err != nil {
				return nil, err
			}
			return pausedFor{strategy, delay}, nil
		}
	}
}

type pausedFor struct {
	bot.Strategy
	delay time.Duration
}

func (p pausedFor) ThinkingDelay() time.Duration { return p.delay }

// TestSoloResumeDuringTheLastReplayShowsTheResult: the last move resolves at once on
// the server while the client replays it for seconds, so a reload in that time has
// to find the room still there, with the result.
func TestSoloResumeDuringTheLastReplayShowsTheResult(t *testing.T) {
	for _, tc := range soloModes {
		t.Run(tc.name, func(t *testing.T) {
			api, url := newTestServer(t, Config{GraceFor: 5 * time.Second, AnimationScale: 1},
				instantBots, startFrom(oneMoveFromEnd()))
			c := dial(t, url)
			welcome := c.hello("Người chơi")
			tc.start(c)
			start := c.await("game_started").GetGameStarted()
			c.play(3, pb.Direction_DIRECTION_CCW, start.GetTurnSeq())
			live := c.await("game_over").GetGameOver()

			_ = c.conn.Close(websocket.StatusAbnormalClosure, "")

			back := resumeAs(t, url, "Người chơi", welcome.GetResumeToken())
			final, over := awaitResultReplay(t, back)
			if !proto.Equal(over, live) {
				t.Errorf("replayed %v, the game ended %v", over, live)
			}
			if final.GetMode() != start.GetMode() {
				t.Errorf("the replay's mode is %v, want %v", final.GetMode(), start.GetMode())
			}
			// The result has been read and the replay is the only thing left, so
			// the room still closes on its own.
			awaitNoRooms(t, api, "a finished solo room after its result was replayed")
		})
	}
}

// TestSoloResultSurvivesADropWhileTheBotThinks: the bot's reply ends the game while
// nobody is connected, and the player comes back inside the window to read it.
func TestSoloResultSurvivesADropWhileTheBotThinks(t *testing.T) {
	_, url := newTestServer(t, Config{GraceFor: 5 * time.Second},
		slowBot(300*time.Millisecond), startFrom(oneMoveFromEndFor(rules.SeatB)))
	c := dial(t, url)
	welcome := c.hello("Người chơi")
	c.startBot(pb.Difficulty_DIFFICULTY_EASY)
	c.await("game_started")

	_ = c.conn.Close(websocket.StatusAbnormalClosure, "")
	time.Sleep(600 * time.Millisecond) // the bot answers, and the game ends

	back := resumeAs(t, url, "Người chơi", welcome.GetResumeToken())
	if _, over := awaitResultReplay(t, back); over.GetReason() == pb.GameEndReason_GAME_END_REASON_OPPONENT_LEFT {
		t.Errorf("the dropped player was told they forfeited: %v", over)
	}
}

// TestFinishedSoloRoomClosesOnLeave: leaving says nobody will come back for the result,
// so the room does not wait out the replay it was held open for.
func TestFinishedSoloRoomClosesOnLeave(t *testing.T) {
	api, url := newTestServer(t, Config{GraceFor: 30 * time.Second, AnimationScale: 1},
		instantBots, startFrom(oneMoveFromEnd()))
	c := dial(t, url)
	c.hello("Người chơi")
	c.startLocal()
	start := c.await("game_started").GetGameStarted()
	c.play(3, pb.Direction_DIRECTION_CCW, start.GetTurnSeq())
	c.await("game_over")

	c.leaveRoom()
	awaitNoRooms(t, api, "a finished solo room its player left")
}

// TestNewGameClosesAFinishedSoloRoomStillReplaying: "play again" pressed during the
// wait must not leave the old room holding a slot.
func TestNewGameClosesAFinishedSoloRoomStillReplaying(t *testing.T) {
	api, url := newTestServer(t, Config{GraceFor: 30 * time.Second, AnimationScale: 1},
		instantBots, startFrom(oneMoveFromEnd()))
	c := dial(t, url)
	c.hello("Người chơi")
	c.startLocal()
	start := c.await("game_started").GetGameStarted()
	c.play(3, pb.Direction_DIRECTION_CCW, start.GetTurnSeq())
	c.await("game_over")

	c.startLocal()
	c.await("game_started")
	deadline := time.Now().Add(3 * time.Second)
	for api.RoomCount() != 1 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if got := api.RoomCount(); got != 1 {
		t.Errorf("rooms = %d after a new game, want only the new one", got)
	}
}

// TestSoloExpiredWindowClosesTheRoom: nobody is coming back, and a bot's seat must
// not keep the room open with nothing left to vacate it.
func TestSoloExpiredWindowClosesTheRoom(t *testing.T) {
	for _, tc := range soloModes {
		t.Run(tc.name, func(t *testing.T) {
			api, url := newTestServer(t, Config{GraceFor: 150 * time.Millisecond}, instantBots, startFrom(rules.Start(rules.SeatA)))
			c := dial(t, url)
			c.hello("Người chơi")
			tc.start(c)
			c.await("game_started")

			_ = c.conn.Close(websocket.StatusAbnormalClosure, "")

			awaitNoRooms(t, api, "a solo room nobody came back to")
			if got := api.LiveGameCount(); got != 0 {
				t.Errorf("live games = %d after the room closed", got)
			}
		})
	}
}

// TestUnknownResumeTokenIsAnsweredNotSilent: a token the server never registered, or
// has already forgotten past its grace window, must not get silence, because the
// client's resume latch would wait forever. The connection stays usable as the fresh
// session it is.
func TestUnknownResumeTokenIsAnsweredNotSilent(t *testing.T) {
	_, url := newTestServer(t, Config{})
	c := resumeAs(t, url, "Người chơi", "no-such-token")

	if code := c.errorCodeOf(); code != "session_not_resumable" {
		t.Errorf("error code = %q, want session_not_resumable", code)
	}

	c.createRoom()
	if code := c.await("room_state").GetRoomState().GetRoomCode(); code == "" {
		t.Error("a connection answered session_not_resumable must still be usable as a fresh session")
	}
}

// TestFreshHelloIsNotToldItCannotResume: a Hello with no resume token at all is not a
// resume attempt, and must not be answered as a failed one.
func TestFreshHelloIsNotToldItCannotResume(t *testing.T) {
	_, url := newTestServer(t, Config{})
	c := dial(t, url)
	c.hello("Người chơi")

	c.createRoom()
	if m := c.recv(); payloadCase(m) == "error" {
		t.Fatalf("a fresh Hello with no resume token got %q, want none", m.GetError().GetCode())
	}
}

// TestChatHistoryIsReplayedOnResumeInTheLobby is the commonest refresh there is, and
// the one a replay hung off the end of handleResume would miss: that function returns
// early for a lobby resume.
func TestChatHistoryIsReplayedOnResumeInTheLobby(t *testing.T) {
	_, url := newTestServer(t, Config{})

	host := dial(t, url)
	welcome := host.hello("Chủ phòng")
	host.createRoom()
	code := host.await("room_state").GetRoomState().GetRoomCode()

	guest := dial(t, url)
	guest.hello("Khách")
	guest.joinRoom(code)
	host.await("room_state")
	guest.await("room_state")

	host.say("một")
	host.await("chat_message")
	guest.say("hai")
	host.await("chat_message")

	// The tab reloads: same token, new socket, still in the lobby.
	_ = host.conn.Close(websocket.StatusAbnormalClosure, "")
	back := resumeAs(t, url, "Chủ phòng", welcome.GetResumeToken())

	history := back.await("chat_history").GetChatHistory().GetMessages()
	if len(history) != 2 {
		t.Fatalf("the resumed lobby replayed %d messages, want 2: %+v", len(history), history)
	}
	if history[0].GetText() != "một" || history[1].GetText() != "hai" {
		t.Errorf("history is out of order: %+v", history)
	}
	if !history[0].GetFromMe() || history[1].GetFromMe() {
		t.Errorf("authorship did not survive the resume: %+v", history)
	}
}

// TestChatHistoryIsReplayedOnResumeMidGame covers the same during a game, where
// handleResume takes its other path.
func TestChatHistoryIsReplayedOnResumeMidGame(t *testing.T) {
	_, url := newTestServer(t, Config{})

	host := dial(t, url)
	welcome := host.hello("Chủ phòng")
	host.createRoom()
	code := host.await("room_state").GetRoomState().GetRoomCode()

	guest := dial(t, url)
	guest.hello("Khách")
	guest.joinRoom(code)
	host.await("room_state")
	guest.await("room_state")
	agreeAndStart(host, guest)
	host.await("game_started")
	guest.await("game_started")

	host.say("đang chơi")
	host.await("chat_message")

	_ = host.conn.Close(websocket.StatusAbnormalClosure, "")
	back := resumeAs(t, url, "Chủ phòng", welcome.GetResumeToken())

	if got := back.await("chat_history").GetChatHistory().GetMessages(); len(got) != 1 {
		t.Errorf("a mid-game resume replayed %d messages, want 1", len(got))
	}
}

// TestResumeReclaimsALobbySeat: a room outlives its games, so a player who refreshes
// between them has a lobby to come back to rather than a refusal.
func TestResumeReclaimsALobbySeat(t *testing.T) {
	_, url := newTestServer(t, Config{})

	host := dial(t, url)
	welcome := host.hello("Chủ phòng")
	host.createRoom()
	code := host.await("room_state").GetRoomState().GetRoomCode()

	guest := dial(t, url)
	guest.hello("Khách")
	guest.joinRoom(code)
	host.await("room_state")
	guest.await("room_state")

	// The owner's tab reloads: same token, new socket.
	_ = host.conn.Close(websocket.StatusAbnormalClosure, "")
	guest.await("room_state")

	second := resumeAs(t, url, "Chủ phòng", welcome.GetResumeToken())
	back := second.await("room_state").GetRoomState()
	if !mySlot(back).GetIsOwner() {
		t.Errorf("the owner came back as a guest: %+v", back)
	}
	if otherSlot(back) == nil || back.GetRoomCode() != code {
		t.Errorf("the resumed lobby is not the one they left: %+v", back)
	}
	guest.await("room_state") // the owner is back

	// And the room still works from both sides.
	agreeAndStart(second, guest)
	second.await("game_started")
	guest.await("game_started")
}
