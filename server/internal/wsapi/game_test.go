package wsapi

import (
	"math/rand/v2"
	"runtime"
	"slices"
	"testing"
	"time"

	"github.com/coder/websocket"
	pb "github.com/tiennm99dev/oanquan/server/gen/oanquan/v1"
	"github.com/tiennm99dev/oanquan/server/internal/bot"
	"github.com/tiennm99dev/oanquan/server/internal/rules"
	"google.golang.org/protobuf/proto"
)

// Playing a game: each mode to its end, the clock, the animation budget, and the
// moves a room refuses.

// playOut plays random legal moves until the game ends. moverFor names the client
// that moves for a seat, or nil for a seat the bot plays. Every client in everyone
// must be told the same turns and the same result.
func playOut(t *testing.T, start *pb.GameStarted, moverFor func(pb.Seat) *testClient, everyone ...*testClient) *pb.GameOver {
	t.Helper()
	rng := rand.New(rand.NewPCG(1, 2))
	pos, seq := start.GetPosition(), start.GetTurnSeq()

	for turn := 0; len(pos.GetLegalSquares()) > 0; turn++ {
		if turn > 500 {
			t.Fatal("the game ran past the 500-turn cap")
		}
		if mover := moverFor(pos.GetToMove()); mover != nil {
			direction := pb.Direction_DIRECTION_CCW
			if rng.IntN(2) == 0 {
				direction = pb.Direction_DIRECTION_CW
			}
			squares := pos.GetLegalSquares()
			mover.play(squares[rng.IntN(len(squares))], direction, seq)
		}

		played := everyone[0].await("turn_played").GetTurnPlayed()
		for _, c := range everyone[1:] {
			if got := c.await("turn_played").GetTurnPlayed(); !proto.Equal(got, played) {
				t.Fatalf("two seats saw different turns: %v and %v", played, got)
			}
		}
		if played.GetAuto() {
			t.Fatal("the clock played in a game no clock should have touched")
		}
		if played.GetTurnSeq() <= seq {
			t.Fatalf("turn_seq went from %d to %d", seq, played.GetTurnSeq())
		}
		pos, seq = played.GetPosition(), played.GetTurnSeq()
	}

	over := everyone[0].await("game_over").GetGameOver()
	for _, c := range everyone[1:] {
		if got := c.await("game_over").GetGameOver(); !proto.Equal(got, over) {
			t.Fatalf("two seats saw different results: %v and %v", over, got)
		}
	}
	return over
}

func assertCountAddsUp(t *testing.T, over *pb.GameOver) {
	t.Helper()
	if got := over.GetA().GetNet() + over.GetB().GetNet() + over.GetUncounted(); got != 70 {
		t.Errorf("a.net + b.net + uncounted = %d, want 70: %v", got, over)
	}
	if over.GetReason() == pb.GameEndReason_GAME_END_REASON_UNSPECIFIED {
		t.Error("the game ended with no reason")
	}
}

func TestBotGamePlaysToGameOver(t *testing.T) {
	_, url := newTestServer(t, Config{}, instantBots, fullSpeed)
	c := dial(t, url)
	c.hello("Người thử")
	c.startBot(pb.Difficulty_DIFFICULTY_EASY)

	start := c.await("game_started").GetGameStarted()
	if start.GetMode() != pb.GameMode_GAME_MODE_BOT {
		t.Errorf("mode = %v", start.GetMode())
	}
	if start.GetYourSeat() != pb.Seat_SEAT_A {
		t.Errorf("your_seat = %v, want the human on SEAT_A", start.GetYourSeat())
	}
	if start.GetDeadlineUnixMs() != 0 || start.GetTurnLimitMs() != 0 {
		t.Errorf("a bot game was sent a clock: %v", start)
	}

	over := playOut(t, start, func(s pb.Seat) *testClient {
		if s == pb.Seat_SEAT_A {
			return c
		}
		return nil
	}, c)
	assertCountAddsUp(t, over)
}

func TestLocalGamePlaysToGameOverOnOneSocket(t *testing.T) {
	_, url := newTestServer(t, Config{}, fullSpeed)
	c := dial(t, url)
	c.hello("Người thử")
	c.startLocal()

	start := c.await("game_started").GetGameStarted()
	if start.GetMode() != pb.GameMode_GAME_MODE_LOCAL {
		t.Errorf("mode = %v", start.GetMode())
	}
	if start.GetYourSeat() != pb.Seat_SEAT_UNSPECIFIED {
		t.Errorf("your_seat = %v, want unspecified", start.GetYourSeat())
	}
	if start.GetDeadlineUnixMs() != 0 || start.GetTurnLimitMs() != 0 {
		t.Errorf("a same-device game was sent a clock: %v", start)
	}
	if players := start.GetPlayers(); len(players) != 2 || !players[0].GetIsMe() || !players[1].GetIsMe() {
		t.Errorf("the one player should be both sides: %v", players)
	}

	sides := map[pb.Seat]bool{}
	over := playOut(t, start, func(s pb.Seat) *testClient {
		sides[s] = true
		return c
	}, c)
	if !sides[pb.Seat_SEAT_A] || !sides[pb.Seat_SEAT_B] {
		t.Errorf("one socket moved for %v, want both sides", sides)
	}
	assertCountAddsUp(t, over)
}

func TestOnlineGamePlaysToGameOver(t *testing.T) {
	_, url := newTestServer(t, Config{}, fullSpeed)
	host, guest, hostStart, guestStart := pvpRoom(t, url)

	if hostStart.GetMode() != pb.GameMode_GAME_MODE_ONLINE {
		t.Errorf("mode = %v", hostStart.GetMode())
	}
	if hostStart.GetYourSeat() != pb.Seat_SEAT_A || guestStart.GetYourSeat() != pb.Seat_SEAT_B {
		t.Errorf("seats = %v and %v", hostStart.GetYourSeat(), guestStart.GetYourSeat())
	}
	if hostStart.GetDeadlineUnixMs() == 0 || hostStart.GetTurnLimitMs() == 0 {
		t.Errorf("an online game was sent no clock: %v", hostStart)
	}

	over := playOut(t, hostStart, func(s pb.Seat) *testClient {
		if s == pb.Seat_SEAT_A {
			return host
		}
		return guest
	}, host, guest)
	assertCountAddsUp(t, over)

	// A room outlives its game.
	if got := host.await("room_state").GetRoomState(); len(got.GetPlayers()) != 2 {
		t.Errorf("the room did not return to its lobby: %v", got)
	}
}

func TestLocalRoomRefusesASecondConnection(t *testing.T) {
	api, url := newTestServer(t, Config{})
	c := dial(t, url)
	c.hello("Người thử")
	c.startLocal()
	c.await("game_started")

	other := dial(t, url)
	other.hello("Người lạ")
	other.joinRoom(onlyRoom(t, api.hub))
	if got := other.errorCodeOf(); got != string(codeRoomFull) {
		t.Errorf("joining a same-device room answered %q", got)
	}
}

func TestBotRepliesAfterItsRealThinkingDelay(t *testing.T) {
	_, url := newTestServer(t, Config{}, startFrom(rules.Start(rules.SeatB)))
	c := dial(t, url)
	c.hello("Người thử")
	c.startBot(pb.Difficulty_DIFFICULTY_EASY)
	start := c.await("game_started").GetGameStarted()
	if start.GetPosition().GetToMove() != pb.Seat_SEAT_B {
		t.Fatalf("to_move = %v", start.GetPosition().GetToMove())
	}

	// The bot opens, which the human did not ask it to do.
	opened := c.await("turn_played").GetTurnPlayed()
	if opened.GetSeat() != pb.Seat_SEAT_B || opened.GetAuto() {
		t.Errorf("the bot's opening was %v", opened)
	}
	if opened.GetPosition().GetToMove() != pb.Seat_SEAT_A {
		t.Errorf("after the bot's move to_move = %v", opened.GetPosition().GetToMove())
	}
}

func TestEachKnownDifficultyMapsToItsStrategy(t *testing.T) {
	cases := map[pb.Difficulty]bot.Difficulty{
		pb.Difficulty_DIFFICULTY_EASY:   bot.Easy,
		pb.Difficulty_DIFFICULTY_MEDIUM: bot.Medium,
		pb.Difficulty_DIFFICULTY_HARD:   bot.Hard,
	}
	for in, want := range cases {
		if got, ok := difficulty(in); !ok || got != want {
			t.Errorf("difficulty(%v) = %v, %v, want %v", in, got, ok, want)
		}
	}
	for _, bad := range []pb.Difficulty{pb.Difficulty_DIFFICULTY_UNSPECIFIED, pb.Difficulty(99)} {
		if _, ok := difficulty(bad); ok {
			t.Errorf("difficulty(%v) was accepted", bad)
		}
	}
}

func TestUnknownDifficultyIsRefused(t *testing.T) {
	_, url := newTestServer(t, Config{})
	c := dial(t, url)
	c.hello("Người thử")
	c.startBot(pb.Difficulty_DIFFICULTY_UNSPECIFIED)
	if got := c.errorCodeOf(); got != string(codeUnknownDifficulty) {
		t.Errorf("error = %q", got)
	}
}

// TestClockPlaysALegalMoveWhenTimeRunsOut lets a turn expire. The move has to be
// one the position allowed, played for the seat on turn, flagged auto.
func TestClockPlaysALegalMoveWhenTimeRunsOut(t *testing.T) {
	_, url := newTestServer(t, Config{TurnLimit: 150 * time.Millisecond})
	host, guest, start, _ := pvpRoom(t, url)

	played := guest.await("turn_played").GetTurnPlayed()
	if !played.GetAuto() {
		t.Error("a move nobody sent was not flagged auto")
	}
	if played.GetSeat() != start.GetPosition().GetToMove() {
		t.Errorf("the clock moved for %v, on turn was %v", played.GetSeat(), start.GetPosition().GetToMove())
	}
	if !slices.Contains(start.GetPosition().GetLegalSquares(), played.GetSquare()) {
		t.Errorf("the clock played square %d, legal were %v", played.GetSquare(), start.GetPosition().GetLegalSquares())
	}
	if played.GetDeadlineUnixMs() <= start.GetDeadlineUnixMs() {
		t.Error("the deadline did not move on with the turn")
	}

	// The next turn runs out too, for the other seat.
	next := host.await("turn_played").GetTurnPlayed()
	if !proto.Equal(next, played) {
		t.Errorf("the seats saw different turns: %v and %v", played, next)
	}
	if again := host.await("turn_played").GetTurnPlayed(); !again.GetAuto() || again.GetSeat() == played.GetSeat() {
		t.Errorf("the second expiry played %v", again)
	}
}

// TestClockRunsForADisconnectedPlayer: the clock is not paused for a dropped
// connection, so the player who stayed is never left waiting on one.
func TestClockRunsForADisconnectedPlayer(t *testing.T) {
	_, url := newTestServer(t, Config{TurnLimit: 150 * time.Millisecond, GraceFor: time.Minute})
	host, guest, _, _ := pvpRoom(t, url)

	_ = host.conn.Close(websocket.StatusAbnormalClosure, "")

	for range 2 {
		if played := guest.await("turn_played").GetTurnPlayed(); !played.GetAuto() {
			t.Errorf("a turn nobody played was not flagged auto: %v", played)
		}
	}
}

// TestBotAndLocalGamesNeverAutoMove waits past a tiny turn limit in both modes
// that have no clock. Nobody moves, so nothing may arrive.
func TestBotAndLocalGamesNeverAutoMove(t *testing.T) {
	const limit = 50 * time.Millisecond
	_, url := newTestServer(t, Config{TurnLimit: limit}, instantBots, startFrom(rules.Start(rules.SeatA)))

	versusBot := dial(t, url)
	versusBot.hello("Người thử")
	versusBot.startBot(pb.Difficulty_DIFFICULTY_EASY)
	versusBot.await("game_started")

	local := dial(t, url)
	local.hello("Người thử")
	local.startLocal()
	local.await("game_started")

	time.Sleep(4 * limit)
	versusBot.quietUntilPong("turn_played", "error")
	local.quietUntilPong("turn_played", "error")
}

// TestDeadlineCountsFromTheEndOfTheAnimation: the clock must not spend a player's
// time on a replay they are still watching, and a fast opponent must not be able
// to shorten it. The second move is sent inside the first's animation, so its own
// animation starts when the first's ends.
func TestDeadlineCountsFromTheEndOfTheAnimation(t *testing.T) {
	const limit = 2 * time.Second
	_, url := newTestServer(t, Config{TurnLimit: limit, AnimationScale: 1})
	host, guest, hostStart, _ := pvpRoom(t, url)
	mover, waits := lead(host, guest, hostStart)

	before := time.Now()
	mover.play(firstLegal(t, hostStart.GetPosition()), pb.Direction_DIRECTION_CCW, hostStart.GetTurnSeq())
	first := waits.await("turn_played").GetTurnPlayed()
	received := time.Now()

	firstAnim := time.Duration(first.GetAnimationMs()) * time.Millisecond
	if firstAnim == 0 {
		t.Fatal("a real turn had no animation")
	}
	const tolerance = time.Second // what scheduling can eat between the server and here
	deadline := time.UnixMilli(first.GetDeadlineUnixMs())
	if got, want := deadline.Sub(received), firstAnim+limit-tolerance; got < want {
		t.Errorf("deadline - now = %v at receipt, want at least %v", got, want)
	}

	// Sent straight away, inside the first animation, and accepted.
	waits.play(firstLegal(t, first.GetPosition()), pb.Direction_DIRECTION_CCW, first.GetTurnSeq())
	mover.await("turn_played") // the first turn's own echo
	second := mover.await("turn_played").GetTurnPlayed()
	if second.GetSeat() == first.GetSeat() || second.GetAuto() {
		t.Fatalf("the second move came back as %v", second)
	}

	// before is earlier than the server's clock at the first move, so this is a
	// lower bound with nothing to tolerate but millisecond rounding.
	secondAnim := time.Duration(second.GetAnimationMs()) * time.Millisecond
	want := before.Add(firstAnim + secondAnim + limit).Add(-2 * time.Millisecond)
	if got := time.UnixMilli(second.GetDeadlineUnixMs()); got.Before(want) {
		t.Errorf("the second deadline is %v, want at least %v: the first animation was not carried over",
			got.Sub(before), want.Sub(before))
	}
}

// TestRoomSurvivesPastTheOldDeadlineAfterGameOver: a game's end clears its clock.
// A stale deadline would pick from an empty list, panic and close the room the next
// game needs.
func TestRoomSurvivesPastTheOldDeadlineAfterGameOver(t *testing.T) {
	const limit = 200 * time.Millisecond
	_, url := newTestServer(t, Config{TurnLimit: limit}, startFrom(oneMoveFromEnd()))
	host, guest, start, _ := pvpRoom(t, url)

	host.play(3, pb.Direction_DIRECTION_CCW, start.GetTurnSeq())
	played := host.await("turn_played").GetTurnPlayed()
	if played.GetDeadlineUnixMs() != 0 {
		t.Errorf("the final turn carried a deadline: %v", played)
	}
	assertCountAddsUp(t, host.await("game_over").GetGameOver())
	guest.await("game_over")

	time.Sleep(limit + limit/2)
	host.quietUntilPong("turn_played", "error")
	guest.quietUntilPong("turn_played", "error")

	agreeAndStart(host, guest)
	second := host.await("game_started").GetGameStarted()
	guest.await("game_started")
	if second.GetTurnSeq() <= played.GetTurnSeq() {
		t.Errorf("turn_seq went from %d to %d across games", played.GetTurnSeq(), second.GetTurnSeq())
	}
}

// TestForfeitClearsTheClockToo is the same guard on the other way a game ends.
func TestForfeitClearsTheClockToo(t *testing.T) {
	const limit = 200 * time.Millisecond
	api, url := newTestServer(t, Config{TurnLimit: limit})
	host, guest, _, _ := pvpRoom(t, url)

	guest.leaveRoom()
	over := host.await("game_over").GetGameOver()
	if over.GetReason() != pb.GameEndReason_GAME_END_REASON_OPPONENT_LEFT || over.GetWinner() != pb.Seat_SEAT_A {
		t.Errorf("result = %v", over)
	}

	time.Sleep(limit + limit/2)
	host.quietUntilPong("turn_played", "error")
	if got := api.hub.roomCount(); got != 1 {
		t.Errorf("%d rooms after the deadline passed, want the one the host is in", got)
	}
}

// TestMoveRejections walks every refusal. Each carries the current sequence, and
// none of them plays anything.
func TestMoveRejections(t *testing.T) {
	position := rules.Start(rules.SeatA)
	position.Small[2] = 0
	position.Captured[rules.SeatA] = 5
	_, url := newTestServer(t, Config{}, startFrom(position), fullSpeed)
	host, guest, start, _ := pvpRoom(t, url)
	seq := start.GetTurnSeq()

	const (
		notYourTurn = pb.RejectReason_REJECT_REASON_NOT_YOUR_TURN
		stale       = pb.RejectReason_REJECT_REASON_STALE_TURN
		illegal     = pb.RejectReason_REJECT_REASON_ILLEGAL_MOVE
	)
	ccw := pb.Direction_DIRECTION_CCW
	cases := []struct {
		name   string
		from   *testClient
		square uint32
		dir    pb.Direction
		seq    uint32
		want   pb.RejectReason
	}{
		{"the wrong seat", guest, 7, ccw, seq, notYourTurn},
		{"a stale sequence", host, 1, ccw, seq - 1, stale},
		{"a future sequence", host, 1, ccw, seq + 99, stale},
		{"quan square 0", host, 0, ccw, seq, illegal},
		{"quan square 6", host, 6, ccw, seq, illegal},
		{"the opponent's row", host, 7, ccw, seq, illegal},
		{"an empty square", host, 2, ccw, seq, illegal},
		{"a square off the board", host, 12, ccw, seq, illegal},
		{"the largest square", host, 1<<32 - 1, ccw, seq, illegal},
		{"no direction", host, 1, pb.Direction_DIRECTION_UNSPECIFIED, seq, illegal},
		{"an unknown direction", host, 1, pb.Direction(99), seq, illegal},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tc.from.play(tc.square, tc.dir, tc.seq)
			got := tc.from.await("move_rejected").GetMoveRejected()
			if got.GetReason() != tc.want {
				t.Errorf("reason = %v, want %v", got.GetReason(), tc.want)
			}
			if got.GetTurnSeq() != seq {
				t.Errorf("rejection carried seq %d, want the current %d", got.GetTurnSeq(), seq)
			}
		})
	}

	host.quietUntilPong("turn_played")
	guest.quietUntilPong("turn_played")

	// And the real move is still open.
	host.play(1, ccw, seq)
	if played := guest.await("turn_played").GetTurnPlayed(); played.GetTurnSeq() != seq+1 {
		t.Errorf("the move after the rejections came back as %v", played)
	}
}

func TestMoveAnswersOutsideAGame(t *testing.T) {
	_, url := newTestServer(t, Config{}, startFrom(oneMoveFromEnd()))

	nowhere := dial(t, url)
	nowhere.hello("Người thử")
	nowhere.play(1, pb.Direction_DIRECTION_CCW, 1)
	if got := nowhere.errorCodeOf(); got != string(codeNotInAGame) {
		t.Errorf("a move from no room answered %q", got)
	}

	host, guest, _ := pvpLobby(t, url)
	host.play(1, pb.Direction_DIRECTION_CCW, 0)
	if got := host.errorCodeOf(); got != string(codeGameNotStarted) {
		t.Errorf("a move in the lobby answered %q", got)
	}

	agreeAndStart(host, guest)
	start := host.await("game_started").GetGameStarted()
	host.play(3, pb.Direction_DIRECTION_CCW, start.GetTurnSeq())
	played := host.await("turn_played").GetTurnPlayed()
	host.await("game_over")

	host.play(3, pb.Direction_DIRECTION_CCW, played.GetTurnSeq())
	got := host.await("move_rejected").GetMoveRejected()
	if got.GetReason() != pb.RejectReason_REJECT_REASON_GAME_OVER || got.GetTurnSeq() != played.GetTurnSeq() {
		t.Errorf("a move after the end answered %v", got)
	}
}

// TestStrangerCannotPlayForASeatedPlayer: turn_seq is a small integer, so its being
// unguessable is not a defence. Holding the code must not be enough.
func TestStrangerCannotPlayForASeatedPlayer(t *testing.T) {
	_, url := newTestServer(t, Config{})
	host, guest, code := pvpLobby(t, url)
	agreeAndStart(host, guest)
	start := host.await("game_started").GetGameStarted()
	guest.await("game_started")

	stranger := dial(t, url)
	stranger.hello("Kẻ lạ")
	stranger.joinRoom(code)
	if got := stranger.errorCodeOf(); got != string(codeGameInProgress) {
		t.Fatalf("a stranger joining answered %q", got)
	}
	stranger.play(firstLegal(t, start.GetPosition()), pb.Direction_DIRECTION_CCW, start.GetTurnSeq())
	if got := stranger.errorCodeOf(); got != string(codeNotInAGame) {
		t.Errorf("a stranger's move answered %q", got)
	}
	host.quietUntilPong("turn_played")
}

// TestAStaleBotMoveIsDropped: the game moved on while the bot was thinking, so what
// it chose answers a board that no longer exists.
func TestAStaleBotMoveIsDropped(t *testing.T) {
	r := handlerRoom(t, roomModeBot)
	r.hub.newStrategy = func(bot.Difficulty, *rand.Rand) (bot.Strategy, error) {
		return &scriptedBot{delay: time.Hour}, nil
	}
	r.hub.newGame = func(rules.Seat) *rules.Game { return rules.NewGame(rules.SeatB) }
	sess := offlineSession(t, 16)
	r.handleStartBot(startBotInput{sess: sess, difficulty: bot.Easy})
	queued(t, sess)

	r.handleBotMove(botMoveInput{move: rules.Move{Square: 7, Dir: rules.DirCCW}, turnSeq: r.turnSeq + 1})
	if got := queued(t, sess); len(got) != 0 {
		t.Errorf("a stale bot move was played: %v", got)
	}

	r.handleBotMove(botMoveInput{move: rules.Move{Square: 7, Dir: rules.DirCCW}, turnSeq: r.turnSeq})
	if got := queued(t, sess); len(got) != 1 || got[0].GetTurnPlayed() == nil {
		t.Errorf("the current bot move was not played: %v", got)
	}
	r.cancel()
}

// TestGoroutinesReturnToBaseline guards the leak the design names: a bot worker, a
// room, or a session that outlives its game costs a goroutine per abandoned match,
// which only shows up under sustained play.
func TestGoroutinesReturnToBaseline(t *testing.T) {
	_, url := newTestServer(t, Config{}, instantBots)

	playOne := func() {
		c := dial(t, url)
		c.hello("Người thử")
		c.startBot(pb.Difficulty_DIFFICULTY_EASY)
		c.await("game_started")
		c.leaveRoom()
		c.await("game_over")
		_ = c.conn.Close(websocket.StatusNormalClosure, "")
	}

	// Warm up first: the HTTP server and the dialer start pools of their own, and
	// counting those as a leak would make this test lie.
	playOne()
	settle()
	baseline := runtime.NumGoroutine()

	for range 10 {
		playOne()
	}
	settle()

	// A little slack for the transport's own bookkeeping; a real leak here is one
	// goroutine per game, so ten games would show ten or more.
	if got := runtime.NumGoroutine(); got > baseline+5 {
		t.Errorf("goroutines grew from %d to %d over 10 games", baseline, got)
	}
}

// settle waits for teardown to finish. Rooms and sessions end asynchronously, so
// sampling immediately would count goroutines that are already on their way out.
func settle() {
	for range 20 {
		runtime.Gosched()
		time.Sleep(25 * time.Millisecond)
	}
	runtime.GC()
}
