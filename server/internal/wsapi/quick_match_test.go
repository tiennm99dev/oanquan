package wsapi

import (
	"context"
	"testing"

	"github.com/coder/websocket"
	pb "github.com/tiennm99dev/oanquan/server/gen/oanquan/v1"
	"github.com/tiennm99dev/oanquan/server/internal/rules"
)

// quickPair queues two fresh connections and returns them with their GameStarted.
func quickPair(t *testing.T, url string) (first, second *testClient, firstStart *pb.GameStarted) {
	t.Helper()
	first = dial(t, url)
	first.hello("Người chờ")
	first.quickMatch()
	if !first.await("quick_match_status").GetQuickMatchStatus().GetQueued() {
		t.Fatal("the first asker should be queued, nobody else waiting yet")
	}

	second = dial(t, url)
	second.hello("Người đến sau")
	second.quickMatch()
	if second.await("quick_match_status").GetQuickMatchStatus().GetQueued() {
		t.Error("the one who completes the pair must not be left queued")
	}
	if first.await("quick_match_status").GetQuickMatchStatus().GetQueued() {
		t.Error("the waiter must be told the wait is over once matched")
	}

	firstStart = first.await("game_started").GetGameStarted()
	second.await("game_started")
	return first, second, firstStart
}

// TestQuickMatchPairsTwoWaiters is the core promise: two strangers who both ask are
// seated together and the first game begins itself, with nobody pressing ready or
// start.
func TestQuickMatchPairsTwoWaiters(t *testing.T) {
	_, url := newTestServer(t, Config{})
	_, _, start := quickPair(t, url)
	if start.GetMode() != pb.GameMode_GAME_MODE_ONLINE || start.GetDeadlineUnixMs() == 0 {
		t.Errorf("a quick match is an online game with a clock: %v", start)
	}
}

// TestFirstMoverVaries: a new room draws who moves first, so neither side of the
// board is favoured. Twenty rooms all drawing one side is a one-in-a-million miss.
func TestFirstMoverVaries(t *testing.T) {
	_, url := newTestServer(t, Config{})
	seen := map[pb.Seat]bool{}
	for range 20 {
		_, _, start := quickPair(t, url)
		seen[start.GetPosition().GetToMove()] = true
		if len(seen) == 2 {
			return
		}
	}
	t.Errorf("twenty new rooms all opened with %v", seen)
}

// TestNextGameFromTheLobbyAlternates: a series in one room is fair because the
// first move changes hands, rather than being drawn again.
func TestNextGameFromTheLobbyAlternates(t *testing.T) {
	_, url := newTestServer(t, Config{}, func(s *Server) {
		s.hub.newGame = func(first rules.Seat) *rules.Game {
			return rules.Resume(oneMoveFromEndFor(first))
		}
	})
	owner, guest, start := quickPair(t, url)

	opener := start.GetPosition().GetToMove()
	for game := range 3 {
		want := opener
		if game%2 == 1 {
			want = pb.Seat_SEAT_A + pb.Seat_SEAT_B - opener
		}
		if got := start.GetPosition().GetToMove(); got != want {
			t.Errorf("game %d opened with %v, want %v", game, got, want)
		}

		mover := owner
		if start.GetPosition().GetToMove() != start.GetYourSeat() {
			mover = guest
		}
		mover.play(endingSquare(start.GetPosition().GetToMove()), pb.Direction_DIRECTION_CCW, start.GetTurnSeq())
		owner.await("game_over")
		guest.await("game_over")
		owner.await("room_state")
		guest.await("room_state")

		agreeAndStart(owner, guest)
		start = owner.await("game_started").GetGameStarted()
		guest.await("game_started")
	}
}

// TestQuickMatchCancelStopsTheWait covers withdrawing from the queue and staying out
// of it: a cancelled waiter must not surface later as somebody's match.
func TestQuickMatchCancelStopsTheWait(t *testing.T) {
	_, url := newTestServer(t, Config{})

	waiter := dial(t, url)
	waiter.hello("Người chờ")
	waiter.quickMatch()
	if !waiter.await("quick_match_status").GetQuickMatchStatus().GetQueued() {
		t.Fatal("expected to be queued")
	}

	waiter.cancelQuickMatch()
	if waiter.await("quick_match_status").GetQuickMatchStatus().GetQueued() {
		t.Error("a cancel should answer queued:false")
	}

	// A cancel a second time is not an error: it is idempotent.
	waiter.cancelQuickMatch()
	if waiter.await("quick_match_status").GetQuickMatchStatus().GetQueued() {
		t.Error("cancelling twice should still answer queued:false, not an error")
	}

	other := dial(t, url)
	other.hello("Người khác")
	other.quickMatch()
	if !other.await("quick_match_status").GetQuickMatchStatus().GetQueued() {
		t.Error("the cancelled waiter must not still be in line to be matched with")
	}
}

// TestQuickMatchDropsADisconnectedWaiter is the ghost case: a waiter whose socket
// ends without a CancelQuickMatch must not be handed to the next stranger who asks.
func TestQuickMatchDropsADisconnectedWaiter(t *testing.T) {
	_, url := newTestServer(t, Config{})

	ghost := dial(t, url)
	ghost.hello("Ma")
	ghost.quickMatch()
	ghost.await("quick_match_status")
	_ = ghost.conn.Close(websocket.StatusNormalClosure, "")
	settle()

	a := dial(t, url)
	a.hello("A")
	a.quickMatch()
	if !a.await("quick_match_status").GetQuickMatchStatus().GetQueued() {
		t.Fatal("A should be freshly queued, not matched with a ghost")
	}

	b := dial(t, url)
	b.hello("B")
	b.quickMatch()

	a.await("game_started")
	b.await("game_started")
}

// TestQuickMatchRefusedWhenAlreadySeated guards against a session that already holds
// a seat asking to be queued as well.
func TestQuickMatchRefusedWhenAlreadySeated(t *testing.T) {
	_, url := newTestServer(t, Config{})

	c := dial(t, url)
	c.hello("Chủ phòng")
	c.createRoom()
	c.await("room_state")

	c.quickMatch()
	if got := c.errorCodeOf(); got != "already_in_a_room" {
		t.Errorf("error code = %q, want already_in_a_room", got)
	}
}

// TestQuickMatchRefusesASecondRequest guards the other half of the same check: a
// session already queued must not be queued twice.
func TestQuickMatchRefusesASecondRequest(t *testing.T) {
	_, url := newTestServer(t, Config{})

	c := dial(t, url)
	c.hello("Người chờ")
	c.quickMatch()
	c.await("quick_match_status")

	c.quickMatch()
	if got := c.errorCodeOf(); got != "already_queued" {
		t.Errorf("error code = %q, want already_queued", got)
	}
}

// TestQuickMatchServerFullTellsBothSides is the room-cap edge: a match that cannot
// open a room must not leave either side believing it is still queued.
func TestQuickMatchServerFullTellsBothSides(t *testing.T) {
	_, url := newTestServer(t, Config{MaxRooms: 1})

	filler := dial(t, url)
	filler.hello("Chiếm chỗ")
	filler.createRoom()
	filler.await("room_state")

	waiter := dial(t, url)
	waiter.hello("Người chờ")
	waiter.quickMatch()
	waiter.await("quick_match_status")

	newcomer := dial(t, url)
	newcomer.hello("Người đến sau")
	newcomer.quickMatch()

	if got := newcomer.errorCodeOf(); got != "server_full" {
		t.Errorf("newcomer error = %q, want server_full", got)
	}
	if got := waiter.errorCodeOf(); got != "server_full" {
		t.Errorf("waiter error = %q, want server_full", got)
	}

	// Neither is left queued: a fresh pair must not resurrect this one.
	third := dial(t, url)
	third.hello("Người thứ ba")
	third.quickMatch()
	if !third.await("quick_match_status").GetQuickMatchStatus().GetQueued() {
		t.Fatal("third should be freshly queued, not immediately matched with a stale waiter")
	}
}

// TestQuickMatchSkipsAWaiterWhoseConnectionEnded covers the window between a waiter's
// socket closing and its teardown dequeuing it: a match drawn in that window must not
// seat the ghost.
func TestQuickMatchSkipsAWaiterWhoseConnectionEnded(t *testing.T) {
	h := handlerHub(t)

	gone, cancelGone := context.WithCancel(t.Context())
	cancelGone()
	ghost := &session{id: "ghost", ctx: gone, out: make(chan []byte, 1)}
	live := &session{id: "live", ctx: t.Context(), out: make(chan []byte, 8)}

	h.mu.Lock()
	h.waiting = append(h.waiting, ghost)
	h.mu.Unlock()

	if err := h.quickMatch(live); err != nil {
		t.Fatalf("quickMatch: %v", err)
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.waiting) != 1 || h.waiting[0] != live {
		t.Fatalf("queue = %v, want the live session alone", h.waiting)
	}
	if len(h.rooms) != 0 {
		t.Fatal("a room was opened for a waiter with no connection behind it")
	}
}
