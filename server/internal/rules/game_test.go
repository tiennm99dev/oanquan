package rules

import (
	"errors"
	"math/rand/v2"
	"testing"
)

func mustPlay(t *testing.T, g *Game, moves ...Move) {
	t.Helper()
	for i, m := range moves {
		if g.Over() {
			t.Fatalf("game over before move %d (%+v): %+v", i, m, g.Result())
		}
		before := g.Position()
		tr, err := g.Play(m)
		if err != nil {
			t.Fatalf("move %d (%+v) on %+v: %v", i, m, before, err)
		}
		checkReplay(t, before, g.Position(), tr)
	}
}

// The stall boards hold 70 points so that the invariant check passes alongside
// the end rule under test.
func stallBoard() Position {
	return Position{Small: [12]uint8{1: 1, 3: 1, 7: 1}, HasQuan: bothQuan, Captured: [2]int16{23, 24}}
}

func repetitionBoard() Position {
	return Position{Small: [12]uint8{1: 1, 7: 1}, HasQuan: bothQuan, Captured: [2]int16{24, 24}}
}

var repetitionLine = []Move{{1, DirCCW}, {7, DirCCW}, {2, DirCW}, {8, DirCW}}

func TestRepetitionLineReturnsToTheStartingPosition(t *testing.T) {
	p := repetitionBoard()
	start := p
	for _, m := range repetitionLine {
		p.Apply(m, nil)
	}
	if p != start {
		t.Errorf("got %+v, want %+v", p, start)
	}
}

func TestThirdOccurrenceEndsTheGameAtTurnEight(t *testing.T) {
	g := Resume(repetitionBoard())
	mustPlay(t, g, repetitionLine...)
	if g.Over() {
		t.Fatal("the second occurrence ended the game")
	}
	mustPlay(t, g, repetitionLine[:3]...)
	if g.Over() {
		t.Fatal("the game ended before turn 8")
	}
	mustPlay(t, g, repetitionLine[3])
	if !g.Over() || g.Result().Reason != EndRepetition {
		t.Fatalf("after turn 8: over %v, result %+v", g.Over(), g.Result())
	}
	if g.turns != 8 {
		t.Errorf("turns = %d, want 8", g.turns)
	}
	checkResult(t, g.Result())
	if g.Legal() != nil {
		t.Errorf("Legal after the end = %v", g.Legal())
	}
}

func TestDebtCycleEndsByRepetitionAtTurn28(t *testing.T) {
	cycle := []Move{
		{2, DirCCW}, {10, DirCW}, {1, DirCW}, {9, DirCCW}, {5, DirCW}, {10, DirCW}, {4, DirCW},
		{9, DirCW}, {3, DirCW}, {11, DirCCW}, {2, DirCW}, {8, DirCCW}, {1, DirCW}, {9, DirCCW},
	}
	seed := Position{Small: [12]uint8{10: 1}, HasQuan: noQuan0, Captured: [2]int16{0, 59}}
	if !seed.BeginTurn(nil) {
		t.Fatal("the seed has supply to borrow from")
	}
	checkInvariant(t, seed)
	if seed.Debt != [2]int32{5, 0} {
		t.Fatalf("debt after the first spread = %v", seed.Debt)
	}

	g := Resume(seed)
	mustPlay(t, g, cycle...)
	key := g.Position()
	if key.Debt != [2]int32{10, 0} {
		t.Fatalf("debt after one cycle = %v", key.Debt)
	}
	key.Debt = seed.Debt
	if key != seed {
		t.Fatalf("one cycle ended on %+v, want the seed %+v", key, seed)
	}
	if g.Over() {
		t.Fatalf("the game ended after one cycle: %+v", g.Result())
	}

	mustPlay(t, g, cycle...)
	if !g.Over() || g.Result().Reason != EndRepetition {
		t.Fatalf("after two cycles: over %v, result %+v", g.Over(), g.Result())
	}
	if g.turns != 28 {
		t.Errorf("turns = %d, want 28", g.turns)
	}
	if got := g.Position().Debt; got != [2]int32{15, 0} {
		t.Errorf("debt = %v, want [15 0]", got)
	}
	checkResult(t, g.Result())
}

func TestSpreadAtTheNoProgressLimitLetsPlayContinue(t *testing.T) {
	g := Resume(Position{Small: [12]uint8{7: 1}, HasQuan: bothQuan, Captured: [2]int16{5, 0}, ToMove: SeatB})
	g.noProgress = noProgressLimit - 1
	mustPlay(t, g, Move{7, DirCCW})
	if g.Over() {
		t.Fatalf("the game ended instead of spreading: %+v", g.Result())
	}
	if g.noProgress != 0 {
		t.Errorf("no-progress counter = %d, want 0", g.noProgress)
	}
	want := Position{Small: [12]uint8{1: 1, 2: 1, 3: 1, 4: 1, 5: 1, 8: 1}, HasQuan: bothQuan}
	if got := g.Position(); got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestRepetitionCheckSeesThePostSpreadPosition(t *testing.T) {
	before := Position{Small: [12]uint8{7: 1}, HasQuan: bothQuan, Captured: [2]int16{5, 44}, ToMove: SeatB}
	preSpread := Position{Small: [12]uint8{8: 1}, HasQuan: bothQuan, Captured: [2]int16{5, 44}, ToMove: SeatA}
	postSpread := Position{Small: [12]uint8{1: 1, 2: 1, 3: 1, 4: 1, 5: 1, 8: 1}, HasQuan: bothQuan, Captured: [2]int16{0, 44}}

	g := Resume(before)
	g.seen[preSpread] = repetitionLimit - 1
	mustPlay(t, g, Move{7, DirCCW})
	if g.Over() {
		t.Fatalf("the pre-spread position was counted: %+v", g.Result())
	}

	g = Resume(before)
	g.seen[postSpread] = repetitionLimit - 1
	mustPlay(t, g, Move{7, DirCCW})
	if !g.Over() || g.Result().Reason != EndRepetition {
		t.Fatalf("the post-spread position was not counted: over %v, result %+v", g.Over(), g.Result())
	}
}

func TestRepetitionIgnoresDebt(t *testing.T) {
	p := repetitionBoard()
	g := Resume(p)
	withDebt := p
	withDebt.Debt = [2]int32{7, 3}
	h := Resume(withDebt)
	if len(g.seen) != 1 || len(h.seen) != 1 || g.seen[p] != 1 || h.seen[p] != 1 {
		t.Errorf("seen maps %v and %v, want the debt-free position once", g.seen, h.seen)
	}
}

func TestResumePanicsWhenTheMoverHasAnEmptyRow(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("Resume accepted a mover with an empty row")
		}
	}()
	Resume(Position{Small: [12]uint8{7: 1}, HasQuan: bothQuan, Captured: [2]int16{10, 39}})
}

func TestNewGameAndResumeCountTheirInitialPosition(t *testing.T) {
	start := Start(SeatB)
	if n := NewGame(SeatB).seen[start]; n != 1 {
		t.Errorf("NewGame counted the setup %d times, want 1", n)
	}
	board := repetitionBoard()
	if n := Resume(board).seen[board]; n != 1 {
		t.Errorf("Resume counted its position %d times, want 1", n)
	}
	if got := NewGame(SeatB).Position(); got != start {
		t.Errorf("NewGame position = %+v", got)
	}
}

func TestNoProgressEndsTheGameAtTheLimit(t *testing.T) {
	g := Resume(stallBoard())
	g.noProgress = noProgressLimit - 1
	mustPlay(t, g, Move{1, DirCCW})
	if !g.Over() || g.Result().Reason != EndNoProgress {
		t.Fatalf("over %v, result %+v", g.Over(), g.Result())
	}
	checkResult(t, g.Result())
	if r := g.Result(); r.Uncounted != 20 || r.Net != [2]int{25, 25} || !r.Draw {
		t.Errorf("a stall goes to the normal count, got %+v", r)
	}
}

func TestNoProgressCounterCountsAndCaptureResetsIt(t *testing.T) {
	g := Resume(stallBoard())
	mustPlay(t, g, Move{1, DirCCW})
	if g.noProgress != 1 {
		t.Errorf("counter after a quiet turn = %d, want 1", g.noProgress)
	}

	g = Resume(Position{Small: [12]uint8{1: 1, 4: 2, 7: 1}, HasQuan: bothQuan, Captured: [2]int16{22, 23}})
	g.noProgress = noProgressLimit - 1
	mustPlay(t, g, Move{1, DirCCW})
	if g.Over() || g.noProgress != 0 {
		t.Errorf("a capture at the limit: over %v, counter %d", g.Over(), g.noProgress)
	}
}

func TestTurnLimitEndsTheGameAtTurn500(t *testing.T) {
	g := Resume(stallBoard())
	g.turns = turnLimit - 2
	mustPlay(t, g, Move{1, DirCCW})
	if g.Over() {
		t.Fatalf("the game ended at turn 499: %+v", g.Result())
	}

	g = Resume(stallBoard())
	g.turns = turnLimit - 1
	mustPlay(t, g, Move{1, DirCCW})
	if !g.Over() || g.Result().Reason != EndTurnLimit || g.turns != 500 {
		t.Fatalf("over %v, turns %d, result %+v", g.Over(), g.turns, g.Result())
	}
	checkResult(t, g.Result())
}

func TestEndChecksRunInOrder(t *testing.T) {
	// A move that takes the last quan stone ends the game before any spread or
	// stall check could fire.
	board := Position{Small: [12]uint8{3: 1, 6: 5}, HasQuan: noQuan0, Captured: [2]int16{25, 29}}
	g := Resume(board)
	g.noProgress = noProgressLimit - 1
	g.turns = turnLimit - 1
	mustPlay(t, g, Move{3, DirCCW})
	if g.Result().Reason != EndBothQuan {
		t.Errorf("reason = %d, want both quan captured", g.Result().Reason)
	}

	// Repetition comes before no-progress.
	g = Resume(stallBoard())
	after := stallBoard()
	after.Apply(Move{1, DirCCW}, nil)
	g.seen[after] = repetitionLimit - 1
	g.noProgress = noProgressLimit - 1
	g.turns = turnLimit - 1
	mustPlay(t, g, Move{1, DirCCW})
	if g.Result().Reason != EndRepetition {
		t.Errorf("reason = %d, want repetition", g.Result().Reason)
	}

	// No-progress comes before the turn cap.
	g = Resume(stallBoard())
	g.noProgress = noProgressLimit - 1
	g.turns = turnLimit - 1
	mustPlay(t, g, Move{1, DirCCW})
	if g.Result().Reason != EndNoProgress {
		t.Errorf("reason = %d, want no progress", g.Result().Reason)
	}
}

func TestFinalCaptureWithALeftover(t *testing.T) {
	g := Resume(Position{Small: [12]uint8{0: 3, 3: 1, 6: 5}, HasQuan: noQuan0, Captured: [2]int16{26, 25}})
	mustPlay(t, g, Move{3, DirCCW})
	r := g.Result()
	if !g.Over() || r.Reason != EndBothQuan {
		t.Fatalf("over %v, result %+v", g.Over(), r)
	}
	if got := g.Position().Captured[SeatA]; got != 41 {
		t.Errorf("A captured %d, want 26 + 15", got)
	}
	if r.Net != [2]int{42, 25} || r.Uncounted != 3 || r.Winner != SeatA || r.Draw {
		t.Errorf("got %+v", r)
	}
	checkResult(t, r)

	// The same board with empty stocks, as the rule table states it.
	g = Resume(Position{Small: [12]uint8{0: 3, 3: 1, 6: 5}, HasQuan: noQuan0})
	mustPlay(t, g, Move{3, DirCCW})
	if r := g.Result(); r.Net != [2]int{16, 0} || r.Uncounted != 3 || r.Winner != SeatA {
		t.Errorf("got %+v", r)
	}
}

func TestSupplyEndThroughTheGame(t *testing.T) {
	g := Resume(Position{Small: [12]uint8{6: 3, 8: 1}, HasQuan: bothQuan, Captured: [2]int16{1, 3}, ToMove: SeatB})
	mustPlay(t, g, Move{8, DirCCW})
	r := g.Result()
	if !g.Over() || r.Reason != EndNoSupply {
		t.Fatalf("over %v, result %+v", g.Over(), r)
	}
	if r.Net != [2]int{1, 4} || r.Uncounted != 23 || r.Winner != SeatB {
		t.Errorf("got %+v", r)
	}
}

func TestPlayCarriesTheNextPlayersSpreadInItsTrace(t *testing.T) {
	before := Position{Small: [12]uint8{7: 1}, HasQuan: bothQuan, Captured: [2]int16{2, 47}, ToMove: SeatB}
	g := Resume(before)
	tr, err := g.Play(Move{7, DirCCW})
	if err != nil {
		t.Fatal(err)
	}
	borrowed := 0
	for _, s := range tr {
		if s.Kind == StepSpread && s.Seat == SeatA {
			borrowed += int(s.Borrowed)
		}
	}
	if borrowed != 3 {
		t.Errorf("borrowed %d in the trace %+v, want 3", borrowed, tr)
	}
	checkReplay(t, before, g.Position(), tr)
	checkInvariant(t, g.Position())
	if got := g.Position().Debt; got != [2]int32{3, 0} {
		t.Errorf("debt = %v", got)
	}
}

func TestIllegalMovesAreRejected(t *testing.T) {
	tests := []struct {
		name string
		move Move
	}{
		{"quan square 0", Move{0, DirCCW}},
		{"quan square 6", Move{6, DirCW}},
		{"opponent's row", Move{8, DirCCW}},
		{"empty square", Move{1, DirCCW}},
		{"out of range", Move{12, DirCCW}},
		{"far out of range", Move{255, DirCW}},
		{"direction zero", Move{2, 0}},
		{"direction two", Move{2, 2}},
		{"direction minus two", Move{2, -2}},
	}
	board := Position{Small: [12]uint8{0: 5, 2: 1, 6: 5, 8: 2}, HasQuan: bothQuan, Captured: [2]int16{20, 17}}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			g := Resume(board)
			tr, err := g.Play(tc.move)
			if !errors.Is(err, ErrIllegalMove) {
				t.Errorf("err = %v, want ErrIllegalMove", err)
			}
			if tr != nil || g.Position() != board || g.turns != 0 || g.Over() {
				t.Errorf("a rejected move changed the game: %+v", g.Position())
			}
		})
	}
}

func TestPlayAfterTheEndIsRejected(t *testing.T) {
	g := NewGame(SeatA)
	g.Forfeit(SeatB)
	if _, err := g.Play(Move{1, DirCCW}); !errors.Is(err, ErrGameOver) {
		t.Errorf("err = %v, want ErrGameOver", err)
	}
	// Game over is reported ahead of illegality.
	if _, err := g.Play(Move{0, 0}); !errors.Is(err, ErrGameOver) {
		t.Errorf("err = %v, want ErrGameOver", err)
	}
}

func TestLegalReturnsASliceTheCallerOwns(t *testing.T) {
	g := NewGame(SeatA)
	moves := g.Legal()
	if len(moves) != 10 {
		t.Fatalf("Legal has %d moves", len(moves))
	}
	moves[0] = Move{}
	if g.Legal()[0] == (Move{}) {
		t.Error("changing the returned slice changed the game")
	}
}

func TestForfeitByALeaderStillLoses(t *testing.T) {
	g := Resume(Position{Small: [12]uint8{1: 1, 8: 4}, HasQuan: bothQuan, Captured: [2]int16{40, 5}, ToMove: SeatB})
	r := g.Forfeit(SeatA)
	if r.Reason != EndForfeit || r.Winner != SeatB || r.Draw {
		t.Errorf("got %+v", r)
	}
	if r.Net != [2]int{41, 9} || r.Uncounted != 20 {
		t.Errorf("nets stay as counted, got %+v", r)
	}
	checkResult(t, r)
	if !g.Over() || g.Result() != r {
		t.Errorf("over %v, result %+v", g.Over(), g.Result())
	}
}

func TestForfeitAtTheStartIsSafe(t *testing.T) {
	for _, loser := range []Seat{SeatA, SeatB} {
		g := NewGame(SeatA)
		r := g.Forfeit(loser)
		if r.Net != [2]int{25, 25} || r.Uncounted != 20 || r.Winner != loser.opponent() || r.Draw || r.Reason != EndForfeit {
			t.Errorf("%d leaves: %+v", loser, r)
		}
	}
}

func TestForfeitAfterTheEndKeepsTheResult(t *testing.T) {
	g := Resume(repetitionBoard())
	mustPlay(t, g, repetitionLine...)
	mustPlay(t, g, repetitionLine...)
	want := g.Result()
	if got := g.Forfeit(SeatA); got != want || g.Result() != want {
		t.Errorf("Forfeit changed the result from %+v to %+v", want, got)
	}
}

func TestRandomGamesKeepTheInvariantAndEnd(t *testing.T) {
	games := 20_000
	if testing.Short() {
		games = 2_000
	}
	r := rand.New(rand.NewPCG(1, 2))
	reasons := map[EndReason]int{}
	for range games {
		g := NewGame(Seat(r.IntN(2)))
		checkInvariant(t, g.Position())
		for !g.Over() {
			if g.turns >= turnLimit {
				t.Fatalf("the game passed %d turns: %+v", turnLimit, g.Position())
			}
			moves := g.Legal()
			if len(moves) == 0 {
				t.Fatalf("no legal moves in a running game: %+v", g.Position())
			}
			m := moves[r.IntN(len(moves))]
			before := g.Position()
			tr, err := g.Play(m)
			if err != nil {
				t.Fatalf("Legal offered %+v on %+v: %v", m, before, err)
			}
			after := g.Position()
			checkInvariant(t, after)
			checkReplay(t, before, after, tr)
			checkTurnWalksOneWay(t, tr, m.Dir)
			if after.Debt[SeatA] < before.Debt[SeatA] || after.Debt[SeatB] < before.Debt[SeatB] {
				t.Fatalf("debt fell during play: %+v to %+v", before, after)
			}
		}
		checkResult(t, g.Result())
		reasons[g.Result().Reason]++
	}
	if reasons[EndBothQuan] == 0 {
		t.Errorf("no game ended by capturing both quan stones: %v", reasons)
	}
}
