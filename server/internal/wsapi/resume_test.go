package wsapi

import (
	"testing"
	"time"

	"github.com/coder/websocket"
	pb "github.com/tiennm99dev/oanquan/server/gen/oanquan/v1"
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

// TestResultOfAGameThatEndedWhileAwayIsDeliveredOnResume: the player comes back to
// the lobby the game returned to, and is owed the result, after the room state.
func TestResultOfAGameThatEndedWhileAwayIsDeliveredOnResume(t *testing.T) {
	_, url := newTestServer(t, Config{GraceFor: 10 * time.Second}, startFrom(oneMoveFromEnd()))

	host := dial(t, url)
	host.hello("Chủ phòng")
	host.createRoom()
	code := host.await("room_state").GetRoomState().GetRoomCode()

	guest := dial(t, url)
	guestWelcome := guest.hello("Khách")
	guest.joinRoom(code)
	host.await("room_state")
	guest.await("room_state")
	agreeAndStart(host, guest)
	start := host.await("game_started").GetGameStarted()
	guest.await("game_started")

	_ = guest.conn.Close(websocket.StatusAbnormalClosure, "")
	host.await("room_state") // the guest is away

	host.play(3, pb.Direction_DIRECTION_CCW, start.GetTurnSeq())
	live := host.await("game_over").GetGameOver()

	back := resumeAs(t, url, "Khách", guestWelcome.GetResumeToken())
	var order []string
	var over *pb.GameOver
	for over == nil {
		m := back.recv()
		order = append(order, payloadCase(m))
		over = m.GetGameOver()
		if len(order) > 6 {
			t.Fatalf("no game_over replayed after the resume: %v", order)
		}
	}
	if order[len(order)-2] != "room_state" {
		t.Errorf("frames = %v, want game_over right after room_state", order)
	}
	if !proto.Equal(over, live) {
		t.Errorf("replayed %v, the game ended %v", over, live)
	}

	// Once only.
	back.quietUntilPong("game_over")
}

// TestResumeReplaysNothingForAGameSeenLive: a player who was connected when the game
// ended already has the result, so a later refresh in the lobby is answered with the
// lobby alone.
func TestResumeReplaysNothingForAGameSeenLive(t *testing.T) {
	_, url := newTestServer(t, Config{}, startFrom(oneMoveFromEnd()))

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

	host.play(3, pb.Direction_DIRECTION_CCW, start.GetTurnSeq())
	host.await("game_over")
	guest.await("game_over")
	host.await("room_state")

	_ = host.conn.Close(websocket.StatusAbnormalClosure, "")
	back := resumeAs(t, url, "Chủ phòng", welcome.GetResumeToken())
	back.await("room_state")
	back.quietUntilPong("game_over")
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
