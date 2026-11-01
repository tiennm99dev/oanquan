package wsapi

import (
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	pb "github.com/tiennm99dev/oanquan/server/gen/oanquan/v1"
)

// The lobby between games: seating, readiness, starting and leaving.

func TestUnknownRoomCodeIsRefused(t *testing.T) {
	_, url := newTestServer(t, Config{})
	c := dial(t, url)
	c.hello("Khách")
	c.joinRoom("ZZZZZZ")

	if code := c.errorCodeOf(); code != "room_not_found" {
		t.Errorf("error code = %q, want room_not_found", code)
	}
}

// TestSoloRoomIsEvictedWhenItsGameEnds guards against rooms accumulating: a finished
// solo game must leave the registry so its code is reusable.
func TestSoloRoomIsEvictedWhenItsGameEnds(t *testing.T) {
	api, url := newTestServer(t, Config{}, startFrom(oneMoveFromEnd()))
	c := dial(t, url)
	c.hello("Người thử")
	c.startLocal()
	start := c.await("game_started").GetGameStarted()
	c.play(3, pb.Direction_DIRECTION_CCW, start.GetTurnSeq())
	c.await("game_over")

	awaitNoRooms(t, api, "a finished same-device room")

	// Released: "Chơi lại" opens a new room rather than finding the old one.
	c.startLocal()
	c.await("game_started")
}

func TestRoomCodeAlphabetAvoidsLookalikes(t *testing.T) {
	for _, bad := range []rune{'0', 'O', '1', 'I', 'L'} {
		if strings.ContainsRune(roomCodeAlphabet, bad) {
			t.Errorf("alphabet contains the easily-confused %q", bad)
		}
	}

	seen := map[string]bool{}
	for range 1000 {
		code := randomCode()
		if len(code) != roomCodeLen {
			t.Fatalf("code %q is %d chars, want %d", code, len(code), roomCodeLen)
		}
		for _, r := range code {
			if !strings.ContainsRune(roomCodeAlphabet, r) {
				t.Fatalf("code %q contains %q, outside the alphabet", code, r)
			}
		}
		seen[code] = true
	}
	// Not a randomness test, just proof the generator is not returning a constant,
	// which a broken modulo could.
	if len(seen) < 900 {
		t.Errorf("only %d distinct codes in 1000 draws", len(seen))
	}
}

// TestRoomCodesAreUnbiased checks the rejection sampling. A modulo over 256 would
// make the first eight letters of the alphabet about 12% more likely, which this
// tolerance catches and ordinary randomness does not trip.
func TestRoomCodesAreUnbiased(t *testing.T) {
	const draws = 10000

	counts := map[rune]int{}
	for range draws {
		for _, r := range randomCode() {
			counts[r]++
		}
	}

	expected := float64(draws*roomCodeLen) / float64(len(roomCodeAlphabet))
	for _, r := range roomCodeAlphabet {
		got := float64(counts[r])
		if got < expected*0.9 || got > expected*1.1 {
			t.Errorf("letter %q drawn %.0f times, expected about %.0f", r, got, expected)
		}
	}
}

// TestLobbyOpensWithNobodyReady is the room a joiner lands in: it exists, the owner
// is known, and nothing has started.
func TestLobbyOpensWithNobodyReady(t *testing.T) {
	_, url := newTestServer(t, Config{})

	// Set up by hand rather than through pvpLobby: this test is about the frames
	// the handshake produces, and the helper consumes them.
	host := dial(t, url)
	host.hello("Chủ phòng")
	host.createRoom()
	first := host.await("room_state").GetRoomState()
	if first.GetMaxPlayers() != 2 || first.GetMinPlayers() != 2 {
		t.Errorf("seats = %d to %d, want exactly 2", first.GetMinPlayers(), first.GetMaxPlayers())
	}
	if first.GetGraceMs() == 0 {
		t.Error("the room did not say how long a seat is held")
	}

	guest := dial(t, url)
	guest.hello("Khách")
	guest.joinRoom(first.GetRoomCode())

	hostState := host.await("room_state").GetRoomState()
	guestState := guest.await("room_state").GetRoomState()

	if !mySlot(hostState).GetIsOwner() {
		t.Error("the player who created the room does not own it")
	}
	if mySlot(guestState).GetIsOwner() {
		t.Error("the player who joined was made owner")
	}
	if hostState.GetCanStart() || guestState.GetCanStart() {
		t.Error("a game can start with nobody ready")
	}
	if otherSlot(hostState) == nil || otherSlot(hostState).GetName() == "" {
		t.Errorf("the owner cannot see who joined: %+v", hostState)
	}
	// Nothing starts on its own. A player who joined to look at the room must not
	// find themselves on the clock.
	silentFor(t, guest, "game_started", 250*time.Millisecond)
}

// TestReadyIsRenderedPerRecipient is the guard against the two flags being swapped,
// which would show a player their opponent's readiness as their own.
func TestReadyIsRenderedPerRecipient(t *testing.T) {
	_, url := newTestServer(t, Config{})
	host, guest, _ := pvpLobby(t, url)

	guest.setReady(true)

	guestState := guest.await("room_state").GetRoomState()
	hostState := host.await("room_state").GetRoomState()

	if !mySlot(guestState).GetReady() || otherSlot(guestState).GetReady() {
		t.Errorf("the guest should see only their own readiness, got %+v", guestState)
	}
	if mySlot(hostState).GetReady() || !otherSlot(hostState).GetReady() {
		t.Errorf("the owner should see only the guest's readiness, got %+v", hostState)
	}
	if !hostState.GetCanStart() {
		t.Error("the owner cannot start a game their guest is ready for")
	}
}

// TestOwnerHasNoReadinessOfTheirOwn: Start is the owner's readiness, and a second
// flag they would have to set first buys nothing.
func TestOwnerHasNoReadinessOfTheirOwn(t *testing.T) {
	_, url := newTestServer(t, Config{})
	host, _, _ := pvpLobby(t, url)

	host.setReady(true)

	if got := host.errorCodeOf(); got != "owner_needs_no_ready" {
		t.Errorf("the owner readying returned %q", got)
	}
}

// TestStartIsRefusedUntilTheGuestIsReady covers each way a start is not yet a game.
func TestStartIsRefusedUntilTheGuestIsReady(t *testing.T) {
	_, url := newTestServer(t, Config{})

	host := dial(t, url)
	host.hello("Chủ phòng")
	host.createRoom()
	code := host.await("room_state").GetRoomState().GetRoomCode()

	// Alone in the room.
	host.startGame()
	if got := host.errorCodeOf(); got != "need_more_players" {
		t.Errorf("starting alone returned %q, want need_more_players", got)
	}

	guest := dial(t, url)
	guest.hello("Khách")
	guest.joinRoom(code)
	host.await("room_state")
	guest.await("room_state")

	// Seated, but not ready.
	host.startGame()
	if got := host.errorCodeOf(); got != "not_everyone_ready" {
		t.Errorf("starting with an unready guest returned %q, want not_everyone_ready", got)
	}

	// A guest who readies and takes it back is not ready either.
	guest.setReady(true)
	host.await("room_state")
	guest.setReady(false)
	host.await("room_state")
	host.startGame()
	if got := host.errorCodeOf(); got != "not_everyone_ready" {
		t.Errorf("starting after the guest unreadied returned %q", got)
	}
}

// TestStartIsRefusedWhileTheGuestIsAway: the first thing a game does is send
// everybody the board, so a held seat is not good enough.
func TestStartIsRefusedWhileTheGuestIsAway(t *testing.T) {
	_, url := newTestServer(t, Config{GraceFor: time.Minute})
	host, guest, _ := pvpLobby(t, url)

	guest.setReady(true)
	host.await("room_state")
	_ = guest.conn.Close(websocket.StatusAbnormalClosure, "")
	host.await("room_state")

	host.startGame()
	if got := host.errorCodeOf(); got != "player_offline" {
		t.Errorf("starting with the guest away returned %q", got)
	}
}

func TestOnlyTheOwnerStarts(t *testing.T) {
	_, url := newTestServer(t, Config{})
	_, guest, _ := pvpLobby(t, url)

	guest.startGame()
	if got := guest.errorCodeOf(); got != "not_the_owner" {
		t.Errorf("a guest starting the game returned %q, want not_the_owner", got)
	}
}

func TestAThirdPlayerIsRefused(t *testing.T) {
	_, url := newTestServer(t, Config{})
	_, _, code := pvpLobby(t, url)

	third := dial(t, url)
	third.hello("Người thứ ba")
	third.joinRoom(code)
	if got := third.errorCodeOf(); got != "room_full" {
		t.Errorf("a third player got %q, want room_full", got)
	}
}

func TestCannotJoinYourOwnRoom(t *testing.T) {
	_, url := newTestServer(t, Config{})
	host := dial(t, url)
	host.hello("Chủ phòng")
	host.createRoom()
	code := host.await("room_state").GetRoomState().GetRoomCode()

	host.joinRoom(code)
	if got := host.errorCodeOf(); got != "cannot_join_own_room" {
		t.Errorf("self-join returned %q", got)
	}
}

// TestNextGameNeedsAFreshReady is the whole replay flow: a finished game returns
// both players to the lobby, and the readiness that started the last one is spent.
func TestNextGameNeedsAFreshReady(t *testing.T) {
	_, url := newTestServer(t, Config{}, startFrom(oneMoveFromEnd()))
	host, guest, first, _ := pvpRoom(t, url)

	host.play(3, pb.Direction_DIRECTION_CCW, first.GetTurnSeq())
	host.await("game_over")
	guest.await("game_over")
	hostState := host.await("room_state").GetRoomState()
	guestState := guest.await("room_state").GetRoomState()

	if otherSlot(hostState).GetReady() || mySlot(guestState).GetReady() {
		t.Error("the readiness that started the last game survived it")
	}
	if hostState.GetCanStart() {
		t.Error("the owner can start a game nobody has readied for")
	}

	host.startGame()
	if got := host.errorCodeOf(); got != "not_everyone_ready" {
		t.Errorf("starting a second game without a fresh ready returned %q", got)
	}

	agreeAndStart(host, guest)
	second := host.await("game_started").GetGameStarted()
	guest.await("game_started")

	if second.GetTurnSeq() <= first.GetTurnSeq() {
		t.Errorf("turn_seq must keep rising across games: %d then %d, so a move still in "+
			"flight from the first could be applied to the second",
			first.GetTurnSeq(), second.GetTurnSeq())
	}
}

func TestLobbyActionsAreRefusedDuringAGame(t *testing.T) {
	_, url := newTestServer(t, Config{})
	host, guest, _, _ := pvpRoom(t, url)

	guest.setReady(false)
	if got := guest.errorCodeOf(); got != "game_in_progress" {
		t.Errorf("unreadying mid-game returned %q, want game_in_progress", got)
	}
	host.startGame()
	if got := host.errorCodeOf(); got != "game_in_progress" {
		t.Errorf("starting mid-game returned %q, want game_in_progress", got)
	}
}

// TestLeavingNeedsAnUnreadyFirst is the friction the lobby is meant to have: a
// player the owner is waiting on has to take that back before walking away.
func TestLeavingNeedsAnUnreadyFirst(t *testing.T) {
	_, url := newTestServer(t, Config{})
	host, guest, _ := pvpLobby(t, url)

	guest.setReady(true)
	guest.await("room_state")
	host.await("room_state")

	guest.leaveRoom()
	if got := guest.errorCodeOf(); got != "must_unready_first" {
		t.Errorf("leaving while ready returned %q, want must_unready_first", got)
	}

	guest.setReady(false)
	guest.await("room_state")
	host.await("room_state")
	guest.leaveRoom()

	// The room survives: the owner is still in it, now on their own.
	alone := host.await("room_state").GetRoomState()
	if otherSlot(alone) != nil {
		t.Errorf("the owner still sees a guest who left: %+v", alone)
	}
	if !mySlot(alone).GetIsOwner() || alone.GetCanStart() {
		t.Errorf("the room the owner is left with is wrong: %+v", alone)
	}
}

// TestLeavingMidGameIsAForfeit: leaving always loses, even a player who is ahead,
// and the leaver is told the result on the way out.
func TestLeavingMidGameIsAForfeit(t *testing.T) {
	ahead := oneMoveFromEnd()
	ahead.Captured = [2]int16{50, 4}
	_, url := newTestServer(t, Config{}, startFrom(ahead))
	host, guest, _, _ := pvpRoom(t, url)

	host.leaveRoom()
	for _, c := range []*testClient{host, guest} {
		over := c.await("game_over").GetGameOver()
		if over.GetReason() != pb.GameEndReason_GAME_END_REASON_OPPONENT_LEFT {
			t.Errorf("reason = %v", over.GetReason())
		}
		if over.GetWinner() != pb.Seat_SEAT_B {
			t.Errorf("winner = %v, want the player who stayed", over.GetWinner())
		}
		if over.GetA().GetNet() <= over.GetB().GetNet() {
			t.Errorf("nets are not the breakdown of the position: %v", over)
		}
		assertCountAddsUp(t, over)
	}

	// The leaver is out of the room, and the one who stayed now owns it.
	if state := guest.await("room_state").GetRoomState(); !mySlot(state).GetIsOwner() || otherSlot(state) != nil {
		t.Errorf("the room left behind is %v", state)
	}
	host.say("còn đó không")
	if got := host.errorCodeOf(); got != "not_in_a_room" {
		t.Errorf("the leaver's connection answered %q", got)
	}
}

// TestOwnerLeavingPromotesTheOtherPlayer: the role outlives the player who held it,
// or the room would be one nobody can start.
func TestOwnerLeavingPromotesTheOtherPlayer(t *testing.T) {
	_, url := newTestServer(t, Config{})
	host, guest, code := pvpLobby(t, url)

	host.leaveRoom()

	promoted := guest.await("room_state").GetRoomState()
	if !mySlot(promoted).GetIsOwner() {
		t.Errorf("the player left behind was not promoted: %+v", promoted)
	}
	if otherSlot(promoted) != nil {
		t.Errorf("the owner who left is still shown as present: %+v", promoted)
	}

	// And the promotion is real: the new owner can start a game with the next
	// person to walk in.
	third := dial(t, url)
	third.hello("Người mới")
	third.joinRoom(code)
	guest.await("room_state")
	third.await("room_state")
	agreeAndStart(guest, third)

	guest.await("game_started")
	third.await("game_started")
}

// TestPromotedOwnerLosesTheirReadiness: their readiness is Start now, and a flag
// left set from being a guest would mean nothing.
func TestPromotedOwnerLosesTheirReadiness(t *testing.T) {
	_, url := newTestServer(t, Config{})
	host, guest, _ := pvpLobby(t, url)

	guest.setReady(true)
	host.await("room_state")
	// Drained on both sides, so the state read below is the promotion and not the
	// readiness that preceded it.
	guest.await("room_state")
	host.leaveRoom()

	promoted := guest.await("room_state").GetRoomState()
	if mySlot(promoted).GetReady() {
		t.Errorf("the promoted owner is still carrying a guest's readiness: %+v", promoted)
	}
}

// TestLastPlayerOutClosesTheRoom bounds the code and the goroutine: nothing is
// coming that could fill a room whose code the hub is about to forget.
func TestLastPlayerOutClosesTheRoom(t *testing.T) {
	api, url := newTestServer(t, Config{})
	host, guest, _ := pvpLobby(t, url)

	guest.leaveRoom()
	host.await("room_state")
	host.leaveRoom()

	awaitNoRooms(t, api, "a room nobody is in")
}

// TestIdleLobbyCloses bounds a room nobody starts a game in. One open tab would
// otherwise hold a code and a goroutine for the life of the process.
func TestIdleLobbyCloses(t *testing.T) {
	api, url := newTestServer(t, Config{IdleFor: 150 * time.Millisecond})

	host := dial(t, url)
	host.hello("Chủ phòng")
	host.createRoom()
	host.await("room_state")

	if got := host.errorCodeOf(); got != "room_idle_closed" {
		t.Errorf("an idle room closed with %q", got)
	}
	awaitNoRooms(t, api, "an idle room")
}

// TestSoloRoomsHaveNoLobby: a solo room is its game. Readiness and starting mean
// nothing in one, and it does not outlive its game.
func TestSoloRoomsHaveNoLobby(t *testing.T) {
	for _, tc := range soloModes {
		t.Run(tc.name, func(t *testing.T) {
			_, url := newTestServer(t, Config{}, instantBots)
			c := dial(t, url)
			c.hello("Người chơi")
			tc.start(c)
			c.await("game_started")

			c.setReady(true)
			if got := c.errorCodeOf(); got != "not_in_a_room" {
				t.Errorf("readying in a solo room answered %q", got)
			}
			c.startGame()
			if got := c.errorCodeOf(); got != "not_in_a_room" {
				t.Errorf("starting in a solo room answered %q", got)
			}
		})
	}
}

// TestLeavingASoloRoomClosesIt: there is no clock and no opponent to end a solo game,
// so leaving has to, or the player could not open another room.
func TestLeavingASoloRoomClosesIt(t *testing.T) {
	for _, tc := range soloModes {
		t.Run(tc.name, func(t *testing.T) {
			api, url := newTestServer(t, Config{}, instantBots)
			c := dial(t, url)
			c.hello("Người chơi")
			tc.start(c)
			c.await("game_started")

			c.leaveRoom()
			over := c.await("game_over").GetGameOver()
			if over.GetReason() != pb.GameEndReason_GAME_END_REASON_OPPONENT_LEFT {
				t.Errorf("reason = %v", over.GetReason())
			}
			awaitNoRooms(t, api, "a solo room its player left")

			c.startLocal()
			c.await("game_started")
		})
	}
}

// soloModes is every room mode with one person in it.
var soloModes = []struct {
	name  string
	start func(*testClient)
}{
	{"bot", func(c *testClient) { c.startBot(pb.Difficulty_DIFFICULTY_EASY) }},
	{"local", func(c *testClient) { c.startLocal() }},
}

// TestOneConnectionCannotStrandRooms is the regression for rooms that outlive the
// only connection that could ever end them. attach overwrites the session's room
// pointer, and without telling the old room it would park in select forever holding
// a goroutine and a room code.
func TestOneConnectionCannotStrandRooms(t *testing.T) {
	api, url := newTestServer(t, Config{})

	c := dial(t, url)
	c.hello("Người chơi")

	const rooms = 4
	for range rooms {
		c.createRoom()
		c.await("room_state")
	}

	_ = c.conn.Close(websocket.StatusNormalClosure, "")

	awaitNoRooms(t, api, "rooms that outlived the only connection that was ever in them")
}

// TestNoOtherRoomMidGame guards a player walking out of a running game by opening or
// joining another room: every room-opening message is refused with
// already_in_a_game, the player keeps their seat, and the same requests are allowed
// again once that game is over.
func TestNoOtherRoomMidGame(t *testing.T) {
	_, url := newTestServer(t, Config{}, startFrom(oneMoveFromEnd()))
	host, guest, start, _ := pvpRoom(t, url)

	other := dial(t, url)
	other.hello("Phòng bên")
	other.createRoom()
	otherCode := other.await("room_state").GetRoomState().GetRoomCode()

	attempts := map[string]func(){
		"create":     host.createRoom,
		"join":       func() { host.joinRoom(otherCode) },
		"quickMatch": host.quickMatch,
		"botGame":    func() { host.startBot(pb.Difficulty_DIFFICULTY_EASY) },
		"localGame":  host.startLocal,
	}
	for name, attempt := range attempts {
		attempt()
		if got := host.errorCodeOf(); got != "already_in_a_game" {
			t.Errorf("%s mid-game returned %q, want already_in_a_game", name, got)
		}
	}

	// Still seated: the game plays out to its end with the host in it.
	host.play(3, pb.Direction_DIRECTION_CCW, start.GetTurnSeq())
	host.await("game_over")
	guest.await("game_over")

	host.createRoom()
	if code := host.await("room_state").GetRoomState().GetRoomCode(); code == "" || code == otherCode {
		t.Errorf("create after the game returned room %q, want a fresh room", code)
	}
}
