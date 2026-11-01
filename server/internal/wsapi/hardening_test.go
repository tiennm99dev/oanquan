package wsapi

import (
	"context"
	"errors"
	"expvar"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
	pb "github.com/tiennm99dev/oanquan/server/gen/oanquan/v1"
	"github.com/tiennm99dev/oanquan/server/internal/bot"
	"github.com/tiennm99dev/oanquan/server/internal/rules"
	"google.golang.org/protobuf/proto"
)

// Lifecycle and abuse-surface guarantees at the edges of the room actor: what a panic
// costs, what bounds a solo room, what a seat id means after its seat is freed, what
// happens to inputs queued behind a room's last one, and what one address may hold.

// scriptedBot is a strategy a test controls. A nil choose plays the first legal move.
type scriptedBot struct {
	choose           func(rules.Position) rules.Move
	delay            time.Duration
	difficultyPanics bool
}

func (b *scriptedBot) Choose(p rules.Position) rules.Move {
	if b.choose != nil {
		return b.choose(p)
	}
	var buf [10]rules.Move
	return p.LegalMoves(&buf)[0]
}

func (b *scriptedBot) Difficulty() bot.Difficulty {
	if b.difficultyPanics {
		panic("a scripted panic on the room goroutine")
	}
	return bot.Easy
}

func (b *scriptedBot) ThinkingDelay() time.Duration { return b.delay }

func errorCode(m *pb.ServerMessage) string { return m.GetError().GetCode() }

// strategiesByDifficulty makes the difficulty a client asks for pick a scripted bot,
// so two rooms in one server can behave differently.
func strategiesByDifficulty(byDifficulty map[bot.Difficulty]bot.Strategy) func(*Server) {
	return func(s *Server) {
		s.hub.newStrategy = func(d bot.Difficulty, _ *rand.Rand) (bot.Strategy, error) {
			return byDifficulty[d], nil
		}
	}
}

// TestAPanickingSearchClosesOneRoomOnly: the bot's Choose panics on a position with no
// legal move. That must cost one room, tell its player why, and leave every other
// game running.
func TestAPanickingSearchClosesOneRoomOnly(t *testing.T) {
	panicking := &scriptedBot{choose: func(rules.Position) rules.Move { panic("a scripted panic in the search") }}
	api, url := newTestServer(t, Config{}, startFrom(rules.Start(rules.SeatB)), strategiesByDifficulty(map[bot.Difficulty]bot.Strategy{
		bot.Easy: &scriptedBot{},
		bot.Hard: panicking,
	}))

	healthy := dial(t, url)
	healthy.hello("Người chơi")
	healthy.startBot(pb.Difficulty_DIFFICULTY_EASY)
	healthy.await("game_started")
	opening := healthy.await("turn_played").GetTurnPlayed()

	doomed := dial(t, url)
	doomed.hello("Người chơi")
	doomed.startBot(pb.Difficulty_DIFFICULTY_HARD)
	doomed.await("game_started")
	if got := doomed.errorCodeOf(); got != string(codeInternalError) {
		t.Errorf("the panicking room answered %q", got)
	}

	// The other game keeps playing, against its bot.
	healthy.play(firstLegal(t, opening.GetPosition()), pb.Direction_DIRECTION_CCW, opening.GetTurnSeq())
	healthy.await("turn_played")
	if reply := healthy.await("turn_played").GetTurnPlayed(); reply.GetSeat() != pb.Seat_SEAT_B {
		t.Errorf("the other room's bot answered %v", reply)
	}

	awaitRoomCount(t, api, 1)
	if got := len(api.hub.searchSlots); got != 0 {
		t.Errorf("the panic leaked %d search slots", got)
	}

	// The connection itself is fine, and free to open another room.
	doomed.startLocal()
	doomed.await("game_started")
}

// TestAPanicOnTheRoomGoroutineClosesOneRoomOnly is the recover at the top of the room
// itself. It costs one room and one game count, and the connection survives.
func TestAPanicOnTheRoomGoroutineClosesOneRoomOnly(t *testing.T) {
	api, url := newTestServer(t, Config{}, startFrom(rules.Start(rules.SeatB)), strategiesByDifficulty(map[bot.Difficulty]bot.Strategy{
		bot.Hard: &scriptedBot{difficultyPanics: true},
	}))

	other := dial(t, url)
	other.hello("Người chơi")
	other.startLocal()
	start := other.await("game_started").GetGameStarted()

	doomed := dial(t, url)
	doomed.hello("Người chơi")
	doomed.startBot(pb.Difficulty_DIFFICULTY_HARD)
	doomed.await("game_started")
	if got := doomed.errorCodeOf(); got != string(codeInternalError) {
		t.Errorf("the panicking room answered %q", got)
	}

	awaitRoomCount(t, api, 1)
	if got := api.LiveGameCount(); got != 1 {
		t.Errorf("live games = %d, want the other room's alone", got)
	}
	other.play(firstLegal(t, start.GetPosition()), pb.Direction_DIRECTION_CCW, start.GetTurnSeq())
	other.await("turn_played")

	doomed.ping(5)
	if got := doomed.await("pong").GetPong().GetClientTimeMs(); got != 5 {
		t.Errorf("pong echoed %d", got)
	}
}

// TestAPanicBeforeAGameExistsSaysTheGameCouldNotStart: the same recover, when nothing
// has started yet. The player is waiting for a game, not playing one.
func TestAPanicBeforeAGameExistsSaysTheGameCouldNotStart(t *testing.T) {
	api, url := newTestServer(t, Config{}, func(s *Server) {
		s.hub.newGame = func(rules.Seat) *rules.Game { panic("a scripted panic building the game") }
	})

	c := dial(t, url)
	c.hello("Người chơi")
	c.startLocal()
	if got := c.errorCodeOf(); got != string(codeGameStartFailed) {
		t.Errorf("error = %q", got)
	}
	awaitNoRooms(t, api, "a room whose game could not start")
}

func awaitRoomCount(t *testing.T, api *Server, want int) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for api.hub.roomCount() != want {
		if time.Now().After(deadline) {
			t.Fatalf("%d rooms, want %d", api.hub.roomCount(), want)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// runWorker runs a bot worker on its own goroutine and reports when it has returned.
func runWorker(r *room, strategy bot.Strategy, animEnd time.Time) <-chan struct{} {
	done := make(chan struct{})
	go func() {
		defer close(done)
		r.botWorker(strategy, rules.Start(rules.SeatB), r.turnSeq, animEnd)
	}()
	return done
}

func awaitClosed(t *testing.T, c <-chan struct{}, what string) {
	t.Helper()
	select {
	case <-c:
	case <-time.After(5 * time.Second):
		t.Fatal(what)
	}
}

// TestSearchSlotsLeaveACoreForSockets: every slot being full must not starve the rooms
// that only need to answer a socket.
func TestSearchSlotsLeaveACoreForSockets(t *testing.T) {
	if got, want := cap(handlerHub(t).searchSlots), max(1, runtime.GOMAXPROCS(0)-1); got != want {
		t.Errorf("%d search slots, want %d", got, want)
	}
}

// TestASlotIsFreeDuringTheBotsWait: the slot bounds CPU, and a bot waiting out an
// animation uses none. A long sowing in one room must not hold up a search in another.
func TestASlotIsFreeDuringTheBotsWait(t *testing.T) {
	for _, tc := range []struct {
		name    string
		animEnd time.Time
		delay   time.Duration
	}{
		{"the animation", time.Now().Add(time.Hour), 0},
		{"the thinking delay", time.Now(), time.Hour},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := handlerRoom(t, roomModeBot)
			r.hub.searchSlots = make(chan struct{}, 1)
			chosen := make(chan struct{})
			strategy := &scriptedBot{delay: tc.delay, choose: func(p rules.Position) rules.Move {
				close(chosen)
				var buf [10]rules.Move
				return p.LegalMoves(&buf)[0]
			}}

			done := runWorker(r, strategy, tc.animEnd)
			awaitClosed(t, chosen, "the worker never searched")

			select {
			case r.hub.searchSlots <- struct{}{}:
			case <-time.After(5 * time.Second):
				t.Fatal("the slot stayed held while the worker waited")
			}
			select {
			case <-done:
				t.Fatal("the worker did not wait")
			default:
			}

			// The wait ends with the room.
			r.cancel()
			awaitClosed(t, done, "the worker outlived its room")
		})
	}
}

// TestABlockedAcquireEndsWhenTheRoomCloses: every slot is taken by other rooms, and
// this room has closed. Its worker must not wait for a slot it has no use for.
func TestABlockedAcquireEndsWhenTheRoomCloses(t *testing.T) {
	r := handlerRoom(t, roomModeBot)
	r.hub.searchSlots = make(chan struct{}, 1)
	r.hub.searchSlots <- struct{}{}
	var searched atomic.Bool
	strategy := &scriptedBot{choose: func(rules.Position) rules.Move {
		searched.Store(true)
		panic("the worker searched without a slot")
	}}

	done := runWorker(r, strategy, time.Now())
	select {
	case <-done:
		t.Fatal("the worker did not wait for a slot")
	case <-time.After(50 * time.Millisecond):
	}

	r.cancel()
	awaitClosed(t, done, "the blocked worker outlived its room")
	if searched.Load() {
		t.Error("the worker searched without a slot")
	}
}

// TestAPanicInTheWorkerReleasesItsSlotAndTellsTheRoom: nothing but the room may touch
// the seats, so the worker reports it as an input.
func TestAPanicInTheWorkerReleasesItsSlotAndTellsTheRoom(t *testing.T) {
	r := handlerRoom(t, roomModeBot)
	strategy := &scriptedBot{choose: func(rules.Position) rules.Move { panic("a scripted panic in the search") }}

	awaitClosed(t, runWorker(r, strategy, time.Now()), "the panicking worker never returned")

	if got := len(r.hub.searchSlots); got != 0 {
		t.Errorf("the panic leaked %d search slots", got)
	}
	select {
	case msg := <-r.inputs:
		if _, ok := msg.(botFailedInput); !ok {
			t.Errorf("the room was told %T", msg)
		}
	default:
		t.Error("the room was never told")
	}
}

// TestBotMoveSurvivesAFullInbox: these games have no clock, so a move dropped by a full
// inbox would hang the game for good.
func TestBotMoveSurvivesAFullInbox(t *testing.T) {
	r := handlerRoom(t, roomModeBot)
	for len(r.inputs) < cap(r.inputs) {
		r.inputs <- chatInput{}
	}

	done := runWorker(r, &scriptedBot{}, time.Now())
	// Long enough for a worker that would drop the move to have dropped it.
	time.Sleep(50 * time.Millisecond)

	timeout := time.After(5 * time.Second)
	for {
		select {
		case msg := <-r.inputs:
			if _, ok := msg.(botMoveInput); ok {
				awaitClosed(t, done, "the worker never returned")
				return
			}
		case <-timeout:
			t.Fatal("the bot's move was lost")
		case <-done:
			if len(r.inputs) == 0 {
				t.Fatal("the worker returned without its move reaching the inbox")
			}
		}
	}
}

// TestSoloRoomClosesWhenIdle bounds a game with no clock: a connected tab left open must
// not hold a goroutine for the life of the process.
func TestSoloRoomClosesWhenIdle(t *testing.T) {
	for _, tc := range soloModes {
		t.Run(tc.name, func(t *testing.T) {
			api, url := newTestServer(t, Config{SoloIdleFor: 150 * time.Millisecond}, instantBots, startFrom(rules.Start(rules.SeatA)))
			c := dial(t, url)
			c.hello("Người chơi")
			tc.start(c)
			c.await("game_started")

			if got := c.errorCodeOf(); got != string(codeRoomIdleClosed) {
				t.Errorf("an idle solo room closed with %q", got)
			}
			awaitNoRooms(t, api, "an idle solo room")
			if got := api.LiveGameCount(); got != 0 {
				t.Errorf("live games = %d after the idle close", got)
			}
		})
	}
}

func TestSoloIdleWindowDefaultsToThirtyMinutes(t *testing.T) {
	for _, mode := range []string{roomModeBot, roomModeLocal} {
		if got := handlerRoom(t, mode).idleFor; got != 30*time.Minute {
			t.Errorf("%s idle window = %v", mode, got)
		}
	}
	if got := handlerRoom(t, roomModePvP).idleFor; got != time.Minute {
		t.Errorf("a lobby took the solo window: %v", got)
	}
}

// TestAcceptedMoveResetsTheSoloIdleWindow plays for longer than the window, one move at a
// time. Only the moves can be keeping the room open.
func TestAcceptedMoveResetsTheSoloIdleWindow(t *testing.T) {
	const idle = time.Second
	_, url := newTestServer(t, Config{SoloIdleFor: idle})
	c := dial(t, url)
	c.hello("Người chơi")
	c.startLocal()
	start := time.Now()
	pos, seq := func() (*pb.Position, uint32) {
		s := c.await("game_started").GetGameStarted()
		return s.GetPosition(), s.GetTurnSeq()
	}()

	for range 4 {
		time.Sleep(idle * 2 / 5)
		c.play(firstLegal(t, pos), pb.Direction_DIRECTION_CCW, seq)
		played := c.await("turn_played").GetTurnPlayed()
		pos, seq = played.GetPosition(), played.GetTurnSeq()
	}
	if elapsed := time.Since(start); elapsed <= idle {
		t.Fatalf("the moves took only %v, so they prove nothing", elapsed)
	}

	// And the window still runs once the moves stop.
	if got := c.errorCodeOf(); got != string(codeRoomIdleClosed) {
		t.Errorf("error = %q", got)
	}
}

// TestRejectedMovesDoNotExtendTheSoloIdleWindow: a refused move changed nothing, so a
// stream of them must not hold the room open. That has to stay true after a presence
// change, which marks the room as changed.
func TestRejectedMovesDoNotExtendTheSoloIdleWindow(t *testing.T) {
	for _, tc := range []struct {
		name      string
		reconnect bool
	}{
		{"on its own", false},
		{"after a presence change", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const idle = 600 * time.Millisecond
			_, url := newTestServer(t, Config{SoloIdleFor: idle, GraceFor: time.Minute}, fullSpeed)
			c := dial(t, url)
			welcome := c.hello("Người chơi")
			c.startLocal()
			start := time.Now()
			c.await("game_started")

			if tc.reconnect {
				_ = c.conn.Close(websocket.StatusAbnormalClosure, "")
				c = resumeAs(t, url, "Người chơi", welcome.GetResumeToken())
				c.await("game_started")
			}

			// Sent from a second goroutine, so the reader below sees the close as soon
			// as it comes. Each frame is a stale move, which the room rejects.
			stale, err := proto.Marshal(&pb.ClientMessage{Payload: &pb.ClientMessage_PlayMove{
				PlayMove: &pb.PlayMove{Square: 1, Direction: pb.Direction_DIRECTION_CCW, TurnSeq: 1 << 30},
			}})
			if err != nil {
				t.Fatal(err)
			}
			stop := make(chan struct{})
			pumped := make(chan struct{})
			go func() {
				defer close(pumped)
				ticker := time.NewTicker(20 * time.Millisecond)
				defer ticker.Stop()
				for {
					select {
					case <-stop:
						return
					case <-ticker.C:
						if err := c.conn.Write(c.ctx, websocket.MessageBinary, stale); err != nil {
							return
						}
					}
				}
			}()
			defer func() {
				close(stop)
				<-pumped
			}()

			rejected := 0
			for {
				m := c.recv()
				if m.GetMoveRejected() != nil {
					rejected++
					continue
				}
				if errorCode(m) == string(codeRoomIdleClosed) {
					break
				}
			}
			if rejected == 0 {
				t.Error("no move was rejected, so this proves nothing")
			}
			// A rejected move that reset the window would run until the pump stopped,
			// which it does not until this returns, so the bound here is generous.
			if elapsed := time.Since(start); elapsed > 3*idle {
				t.Errorf("the room closed after %v with a %v window", elapsed, idle)
			}
		})
	}
}

// TestSoloRoomExitReleasesItsSeat: a room that closes on its idle clock must let go of
// the connections still sitting in it, or they are stuck pointing at a goroutine that
// has exited and can never be seated cleanly again.
func TestSoloRoomExitReleasesItsSeat(t *testing.T) {
	api, url := newTestServer(t, Config{SoloIdleFor: 100 * time.Millisecond})
	c := dial(t, url)
	c.hello("Người chơi")
	c.startLocal()
	start := c.await("game_started").GetGameStarted()

	if got := c.errorCodeOf(); got != string(codeRoomIdleClosed) {
		t.Fatalf("error = %q", got)
	}
	awaitNoRooms(t, api, "an idle room")

	c.play(firstLegal(t, start.GetPosition()), pb.Direction_DIRECTION_CCW, start.GetTurnSeq())
	if got := c.errorCodeOf(); got != string(codeNotInAGame) {
		t.Errorf("a move after the close answered %q", got)
	}
}

// TestRoomExitAnswersInputsQueuedBehindTheLastOne: the owner leaves an empty room while
// a friend's join is already queued behind it. The room is gone by the time the join is
// reached, and the friend must be told so rather than waiting forever.
func TestRoomExitAnswersInputsQueuedBehindTheLastOne(t *testing.T) {
	r := handlerRoom(t, roomModePvP)
	host, friend := offlineSession(t, 64), offlineSession(t, 64)

	r.inputs <- createInput{sess: host}
	r.inputs <- lobbyInput{sess: host, player: "p1", action: lobbyLeave}
	r.inputs <- joinInput{sess: friend}
	r.inputs <- resumeInput{player: "p1", sess: friend, prior: host}
	r.inputs <- moveInput{sess: friend}
	r.run()

	var codes []string
	for _, m := range queued(t, friend) {
		codes = append(codes, errorCode(m))
	}
	for _, want := range []string{"room_not_found", "session_not_resumable", "not_in_a_game"} {
		if !slices.Contains(codes, want) {
			t.Errorf("inputs queued behind the room's last were answered with %v, want %s", codes, want)
		}
	}
}

// TestDisconnectNoticeSurvivesAFullInbox: the notice that a socket died is what starts
// its seat's reconnect window. Dropped by a full inbox, the seat stays bound to a dead
// connection and counts as connected forever.
func TestDisconnectNoticeSurvivesAFullInbox(t *testing.T) {
	r := handlerRoom(t, roomModePvP)
	r.graceFor = time.Minute
	host := offlineSession(t, 4*roomInputCap)
	host.room, host.seatID = r, "p1"

	r.inputs <- createInput{sess: host}
	for len(r.inputs) < cap(r.inputs) {
		r.inputs <- lobbyInput{sess: host, player: "p1", action: lobbyReady, ready: true}
	}

	left := make(chan struct{})
	go func() {
		host.leaveRoom()
		close(left)
	}()
	go r.run()
	t.Cleanup(r.cancel)

	awaitClosed(t, left, "leaveRoom never returned")

	// FIFO: this is handled after the disconnect, so a seat that entered its grace
	// window refuses it, and one still bound to the dead connection delivers it.
	r.sendReliably(chatInput{sess: host, player: "p1", text: "still here?"})
	got := awaitFrame(t, host, func(m *pb.ServerMessage) bool {
		return m.GetChatMessage() != nil || errorCode(m) == "not_your_seat"
	})
	if errorCode(got) != "not_your_seat" {
		t.Errorf("the seat is still bound to the disconnected session: got %s", describe(got))
	}
}

// TestBusyRoomIsNotReportedAsGone: a resume that finds the room's inbox full is being
// told the room is busy, because it is alive.
func TestBusyRoomIsNotReportedAsGone(t *testing.T) {
	r := handlerRoom(t, roomModePvP)
	prior, next := offlineSession(t, 8), offlineSession(t, 8)
	prior.room, prior.seatID = r, "p1"

	for len(r.inputs) < cap(r.inputs) {
		r.inputs <- lobbyInput{}
	}
	next.resumeFrom(prior, "")
	if got := queued(t, next); len(got) != 1 || errorCode(got[0]) != "busy" {
		t.Errorf("resume into a busy room got %v, want busy", got)
	}

	r.cancel()
	next.resumeFrom(prior, "")
	if got := queued(t, next); len(got) != 1 || errorCode(got[0]) != "session_not_resumable" {
		t.Errorf("resume into a finished room got %v, want session_not_resumable", got)
	}
}

// TestPairingWhoseJoinerIsGoneRequeuesTheWaiter: the pairing's joiner died before it
// was seated. Nobody else can ever find this room, so the waiter goes back in line.
func TestPairingWhoseJoinerIsGoneRequeuesTheWaiter(t *testing.T) {
	r := handlerRoom(t, roomModePvP)
	waiter, partner := offlineSession(t, 64), offlineSession(t, 64)

	r.handleCreate(createInput{sess: waiter, autoStart: true})
	partner.cancel() // gone between the pairing and the seating
	r.handleJoin(joinInput{sess: partner})

	assertBackInTheQueue(t, r, waiter)
}

// TestPairingWhoseWaiterIsGoneRequeuesTheJoiner: the waiter's connection ended after
// it was paired and before it was seated, and the other player has already been told
// the wait is over.
func TestPairingWhoseWaiterIsGoneRequeuesTheJoiner(t *testing.T) {
	r := handlerRoom(t, roomModePvP)
	waiter, joiner := offlineSession(t, 64), offlineSession(t, 64)

	waiter.cancel()
	r.handleCreate(createInput{sess: waiter, autoStart: true})
	r.handleJoin(joinInput{sess: joiner})

	assertBackInTheQueue(t, r, joiner)
}

// assertBackInTheQueue checks a failed pairing closed its room and left survivor
// waiting at the head of the queue, knowing it is, and seated nowhere.
func assertBackInTheQueue(t *testing.T, r *room, survivor *session) {
	t.Helper()
	if r.ctx.Err() == nil {
		t.Error("the failed pairing's room is still open")
	}
	if r.game != nil {
		t.Error("a game started for a pairing that fell through")
	}
	if len(r.hub.waiting) != 1 || r.hub.waiting[0] != survivor {
		t.Errorf("queue = %v, want the survivor alone", r.hub.waiting)
	}
	if room, _ := survivor.currentRoom(); room != nil {
		t.Error("the survivor is still attached to the closed room")
	}
	frames := queued(t, survivor)
	if len(frames) == 0 || !frames[len(frames)-1].GetQuickMatchStatus().GetQueued() {
		t.Errorf("the survivor was not told it is queued: %v", frames)
	}
}

// TestQuickMatchRefusesASeatedSession: the check dispatch makes runs outside the
// queue's lock, so the queue has to make it again. A seated session left in line
// would be paired out of its own game by the next stranger.
func TestQuickMatchRefusesASeatedSession(t *testing.T) {
	r := handlerRoom(t, roomModePvP)
	seated := offlineSession(t, 64)
	r.handleCreate(createInput{sess: seated})

	if err := r.hub.quickMatch(seated); !errors.Is(err, errAlreadySeated) {
		t.Errorf("err = %v, want errAlreadySeated", err)
	}
	if len(r.hub.waiting) != 0 {
		t.Error("a seated session was queued")
	}
}

// TestQuickMatchSkipsAQueuedSessionThatHasTakenASeat: pairing it would send its real
// game a disconnect.
func TestQuickMatchSkipsAQueuedSessionThatHasTakenASeat(t *testing.T) {
	r := handlerRoom(t, roomModePvP)
	seated, stranger := offlineSession(t, 64), offlineSession(t, 64)
	r.handleCreate(createInput{sess: seated})
	r.hub.waiting = []*session{seated}

	if err := r.hub.quickMatch(stranger); err != nil {
		t.Fatalf("quickMatch: %v", err)
	}
	if len(r.hub.waiting) != 1 || r.hub.waiting[0] != stranger {
		t.Errorf("queue = %v, want the stranger alone", r.hub.waiting)
	}
	if room, _ := seated.currentRoom(); room != r {
		t.Error("the seated session was pulled out of its room")
	}
}

// TestPairingRefusedForTheAskersAddressKeepsTheWaiterQueued: the room budget that ran
// out is not the waiter's.
func TestPairingRefusedForTheAskersAddressKeepsTheWaiterQueued(t *testing.T) {
	h := handlerHub(t)
	waiter, asker := offlineSession(t, 64), offlineSession(t, 64)
	asker.remoteIP = "198.51.100.7"
	h.roomsByAddr[asker.remoteIP] = maxRoomsPerAddress
	h.waiting = []*session{waiter}

	if err := h.quickMatch(asker); !errors.Is(err, errAddressFull) {
		t.Fatalf("err = %v, want errAddressFull", err)
	}
	if len(h.waiting) != 1 || h.waiting[0] != waiter {
		t.Errorf("queue = %v, want the waiter back at its head", h.waiting)
	}
}

// TestResumeLeavesTheQuickMatchQueue: a connection that resumes into a seat while
// queued must not stay in the queue, or a later pairing pulls it out of the game it is
// playing.
func TestResumeLeavesTheQuickMatchQueue(t *testing.T) {
	r := handlerRoom(t, roomModePvP)
	prior, next := offlineSession(t, 64), offlineSession(t, 64)
	r.handleCreate(createInput{sess: prior})
	r.holdSeat(r.seatOf("p1"))

	r.hub.waiting = []*session{next}
	r.handleResume(resumeInput{player: "p1", sess: next, prior: prior})

	if len(r.hub.waiting) != 0 {
		t.Error("a resumed connection is still queued for a quick match")
	}
}

// TestRefusedActionsDoNotKeepALobbyAlive: the idle window restarts when the room
// changes, not when somebody pokes it. A refused action every 100ms must not hold a
// 300ms lobby open.
func TestRefusedActionsDoNotKeepALobbyAlive(t *testing.T) {
	_, url := newTestServer(t, Config{IdleFor: 300 * time.Millisecond})
	host := dial(t, url)
	host.hello("Chủ phòng")
	host.createRoom()
	host.await("room_state")

	// The owner has no readiness, so each of these is refused and changes nothing.
	const pokes = 9
	for range pokes {
		host.setReady(true)
		time.Sleep(100 * time.Millisecond)
	}

	refusedBeforeClose := 0
	for {
		code := errorCode(host.recv())
		if code == "owner_needs_no_ready" {
			refusedBeforeClose++
		}
		if code == "room_idle_closed" {
			break
		}
	}
	if refusedBeforeClose == pokes {
		t.Error("the lobby outlived the whole run of refused actions")
	}
}

// TestReadyToggleKeepsALobbyAlive: a readiness change is the room changing, so it
// restarts the idle window.
func TestReadyToggleKeepsALobbyAlive(t *testing.T) {
	_, url := newTestServer(t, Config{IdleFor: 400 * time.Millisecond})
	host, guest, _ := pvpLobby(t, url)

	start := time.Now()
	for i := range 4 {
		guest.setReady(i%2 == 0)
		host.await("room_state")
		time.Sleep(150 * time.Millisecond)
	}
	if got := host.errorCodeOf(); got != "room_idle_closed" {
		t.Fatalf("got %q, want room_idle_closed", got)
	}
	if elapsed := time.Since(start); elapsed < 700*time.Millisecond {
		t.Errorf("the lobby closed after %v, though readiness changed for about 600ms", elapsed)
	}
}

// TestSilentSocketIsClosed: a socket that never says Hello holds a slot of the global
// connection cap for nothing, so it is closed after the handshake deadline. A greeted
// connection is left alone.
func TestSilentSocketIsClosed(t *testing.T) {
	_, url := newTestServer(t, Config{}, func(s *Server) {
		s.hub.helloTimeout = 200 * time.Millisecond
	})

	greeted := dial(t, url)
	greeted.hello("Người chơi")

	silent := dial(t, url)
	opened := time.Now()
	for {
		if _, err := silent.read(); err != nil {
			// read gives up on its own, which would look the same as a close; the
			// server's deadline is a fraction of that.
			if time.Since(opened) > 5*time.Second {
				t.Fatalf("the silent socket was never closed by the server: %v", err)
			}
			break
		}
	}

	// The silent socket outlived its deadline, and the greeted one started earlier,
	// so its deadline has passed too.
	greeted.ping(7)
	if got := greeted.await("pong").GetPong().GetClientTimeMs(); got != 7 {
		t.Errorf("pong echoed %d, want 7", got)
	}
}

// TestRoomBudgetIsPerAddress: reconnecting mints a fresh per-connection budget, so the
// address is what has to hold the line.
func TestRoomBudgetIsPerAddress(t *testing.T) {
	_, url := newTestServer(t, Config{}, func(s *Server) {
		s.hub.roomLimiter = newKeyedLimiter(0.001, roomBurst, time.Hour)
	})

	first := dial(t, url)
	first.hello("Một")
	for range roomBurst {
		first.createRoom()
		first.await("room_state")
	}

	// A new connection has a full budget of its own, but the same address.
	second := dial(t, url)
	second.hello("Hai")
	second.createRoom()
	if got := second.errorCodeOf(); got != "too_many_rooms" {
		t.Errorf("a reconnect got %q, want too_many_rooms", got)
	}
}

// TestRoomCreationIsRateLimited stops one connection minting goroutines, games and
// registry entries without bound. Every way of opening a room spends the same budget.
func TestRoomCreationIsRateLimited(t *testing.T) {
	_, url := newTestServer(t, Config{})
	c := dial(t, url)
	c.hello("Người thử")

	for range roomBurst + 3 {
		c.createRoom()
	}

	for range 40 {
		if m := c.recv(); errorCode(m) == "too_many_rooms" {
			return
		}
	}
	t.Error("one connection created rooms past the burst without being limited")
}

// TestLimiterKeyFoldsAddressesToWhatOneClientOwns: an IPv4-mapped address is its IPv4
// host, and an IPv6 client owns a whole /64.
func TestLimiterKeyFoldsAddressesToWhatOneClientOwns(t *testing.T) {
	cases := []struct{ in, want string }{
		{"203.0.113.9", "203.0.113.9"},
		{"::ffff:203.0.113.9", "203.0.113.9"},
		{"2001:db8:1:2:aaaa:bbbb:cccc:dddd", "2001:db8:1:2::/64"},
		{"2001:db8:1:2:1::1", "2001:db8:1:2::/64"},
		{"2001:db8:1:3::1", "2001:db8:1:3::/64"},
		{"fe80::1%eth0", "fe80::/64"},
		{"not-an-address", "not-an-address"},
		{"", ""},
	}
	for _, tc := range cases {
		if got := limiterKey(tc.in); got != tc.want {
			t.Errorf("limiterKey(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

// TestResponsesCarrySecurityHeaders covers the small text endpoints and an unknown path
// alike: the headers are set before routing.
func TestResponsesCarrySecurityHeaders(t *testing.T) {
	api, _ := newTestServer(t, Config{})
	want := map[string]string{
		"X-Content-Type-Options":  "nosniff",
		"Content-Security-Policy": "frame-ancestors 'self'",
		"Referrer-Policy":         "strict-origin-when-cross-origin",
	}
	for _, path := range []string{"/healthz", "/version", "/no/such/page"} {
		rec := httptest.NewRecorder()
		api.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		for name, value := range want {
			if got := rec.Header().Get(name); got != value {
				t.Errorf("GET %s: %s = %q, want %q", path, name, got, value)
			}
		}
	}
}

// TestOpponentNeverSeesAnUnsanitizedNickname is the boundary that matters: sanitization
// is only worth anything if the hostile string cannot reach the other player's screen.
func TestOpponentNeverSeesAnUnsanitizedNickname(t *testing.T) {
	_, url := newTestServer(t, Config{})

	host := dial(t, url)
	host.hello("Chủ phòng")
	host.createRoom()
	code := host.await("room_state").GetRoomState().GetRoomCode()

	const nul = rune(0)
	hostile := "  Kẻ" + string(nul) + " xấu" + string(zeroWidthSpace) + string(bidiOverride) +
		"  " + strings.Repeat("z", 40)
	guest := dial(t, url)
	guest.hello(hostile)
	guest.joinRoom(code)

	shown := otherSlot(host.await("room_state").GetRoomState()).GetName()
	for _, r := range []rune{nul, zeroWidthSpace, bidiOverride} {
		if strings.ContainsRune(shown, r) {
			t.Errorf("opponent name %q still carries the invisible rune %U", shown, r)
		}
	}
	if n := len([]rune(shown)); n > maxNicknameRunes {
		t.Errorf("opponent name is %d runes, over the %d cap", n, maxNicknameRunes)
	}
}

// TestSeatingATornDownConnectionOpensItsWindow covers the race between a connection dying
// and the room draining the message that seats it: nothing else would ever tell the room,
// since leaveRoom only notifies a room the session had already attached to.
func TestSeatingATornDownConnectionOpensItsWindow(t *testing.T) {
	seatedThenDead := func() (*room, *session, *session) {
		r := handlerRoom(t, roomModePvP)
		live, dead := offlineSession(t, 16), offlineSession(t, 16)
		dead.cancel()
		return r, live, dead
	}

	t.Run("create", func(t *testing.T) {
		r, _, dead := seatedThenDead()
		r.handleCreate(createInput{sess: dead})
		if s := r.seats[0]; s == nil || s.sess != nil || s.graceUntil.IsZero() {
			t.Errorf("seat = %+v, want held in its window", s)
		}
	})
	t.Run("join", func(t *testing.T) {
		r, live, dead := seatedThenDead()
		r.handleCreate(createInput{sess: live})
		r.handleJoin(joinInput{sess: dead})
		if s := r.seats[1]; s == nil || s.sess != nil {
			t.Errorf("seat = %+v, want held in its window", s)
		}
		if r.allConnected() {
			t.Error("allConnected must not report true with a ghost seat behind it")
		}
	})
	t.Run("resume", func(t *testing.T) {
		r, live, dead := seatedThenDead()
		r.handleCreate(createInput{sess: live})
		r.holdSeat(r.seatOf("p1"))
		r.handleResume(resumeInput{player: "p1", sess: dead, prior: live})
		if s := r.seats[0]; s.sess != nil || s.graceUntil.IsZero() {
			t.Errorf("seat = %+v, want held in its window", s)
		}
	})
}

func TestUnderRootIsAPathBoundaryNotAPrefix(t *testing.T) {
	root := filepath.Clean("/srv/web")

	if underRoot(root, filepath.Clean("/srv/webhooks/secret")) {
		t.Error("a sibling directory sharing a name prefix must not count as inside the root")
	}
	if !underRoot(root, filepath.Clean("/srv/web/index.html")) {
		t.Error("a real child was rejected")
	}
	if !underRoot(root, root) {
		t.Error("the root itself should be allowed")
	}
}

// TestStaticCacheHeaders pins the two cache policies the single-page bundle depends on.
// The failure they prevent is silent and total: an index.html cached across a deploy
// names hashed assets that no longer exist, so the app loads into a blank page with
// nothing in the log.
func TestStaticCacheHeaders(t *testing.T) {
	dir := t.TempDir()
	assets := filepath.Join(dir, "_app", "immutable", "chunks")
	if err := os.MkdirAll(assets, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte("<!doctype html>"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(assets, "abc123.js"), []byte("export{}"), 0o644); err != nil {
		t.Fatal(err)
	}

	srv := NewServer(context.Background(), Config{WebDir: dir})
	defer srv.Shutdown()

	cases := []struct {
		name string
		path string
		want string
	}{
		{"hashed asset", "/_app/immutable/chunks/abc123.js", "public, max-age=31536000, immutable"},
		{"the shell", "/", "no-cache"},
		{"a deep link falling back to the shell", "/online", "no-cache"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.path, nil))

			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200", rec.Code)
			}
			if got := rec.Header().Get("Cache-Control"); got != tc.want {
				t.Errorf("Cache-Control = %q, want %q", got, tc.want)
			}
		})
	}
}

// TestMetricsCountMoves covers both directions a move can go. movesSubmitted rises either
// way, which is what makes it the denominator for an acceptance rate.
func TestMetricsCountMoves(t *testing.T) {
	_, url := newTestServer(t, Config{}, startFrom(rules.Start(rules.SeatA)))
	c := dial(t, url)
	c.hello("Người thử")
	c.startLocal()
	start := c.await("game_started").GetGameStarted()

	mapValue := func(m *expvar.Map, key string) int64 {
		if v, ok := m.Get(key).(*expvar.Int); ok {
			return v.Value()
		}
		return 0
	}
	reason := pb.RejectReason_REJECT_REASON_ILLEGAL_MOVE.String()
	submitted, accepted, rejected := metrics.movesSubmitted.Value(), metrics.movesAccepted.Value(), mapValue(metrics.movesRejected, reason)

	c.play(0, pb.Direction_DIRECTION_CCW, start.GetTurnSeq())
	c.await("move_rejected")
	c.play(1, pb.Direction_DIRECTION_CCW, start.GetTurnSeq())
	c.await("turn_played")

	// Other tests in this package share the counters, but none run in parallel with
	// this one.
	if got := metrics.movesSubmitted.Value() - submitted; got != 2 {
		t.Errorf("submitted rose by %d, want 2", got)
	}
	if got := metrics.movesAccepted.Value() - accepted; got != 1 {
		t.Errorf("accepted rose by %d, want 1", got)
	}
	if got := mapValue(metrics.movesRejected, reason) - rejected; got != 1 {
		t.Errorf("rejected rose by %d, want 1", got)
	}
}
