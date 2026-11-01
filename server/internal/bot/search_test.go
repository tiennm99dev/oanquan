package bot

import (
	"testing"
	"time"

	"github.com/tiennm99dev/oanquan/server/internal/rules"
)

const seeds = uint64(20)

// after plays m and any spread that follows, as the game loop would.
func after(t *testing.T, p rules.Position, m rules.Move) rules.Position {
	t.Helper()
	p.Apply(m, nil)
	if !p.BeginTurn(nil) {
		t.Fatalf("no supply after %+v in %+v", m, p)
	}
	return p
}

func TestSearchTakesAForcedQuanCapture(t *testing.T) {
	p := board([12]uint8{2: 1, 6: 5, 10: 1}, bothQuan)
	want := rules.Move{Square: 2, Dir: rules.DirCCW}

	// No move captures yet, and whatever B replies to want, A can take the quan.
	var rootBuf, replyBuf, finalBuf [10]rules.Move
	for _, m := range p.LegalMoves(&rootBuf) {
		if gain := gainOf(p, m); gain != 0 {
			t.Fatalf("%+v captures %d at once, so nothing here needs search", m, gain)
		}
	}
	reached := after(t, p, want)
	for _, reply := range reached.LegalMoves(&replyBuf) {
		next := after(t, reached, reply)
		took := false
		for _, m := range next.LegalMoves(&finalBuf) {
			if gainOf(next, m) >= 15 {
				took = true
			}
		}
		if !took {
			t.Fatalf("after B plays %+v, A cannot take the quan from %+v", reply, next)
		}
	}

	for seed := range seeds {
		if got := mustNew(t, Medium, seeded(seed)).Choose(p); got != want {
			t.Fatalf("seed %d chose %+v, want %+v", seed, got, want)
		}
	}
}

func TestSearchTakesAQuanCaptureOnTheBoard(t *testing.T) {
	p := board([12]uint8{1: 1, 3: 1, 6: 7, 8: 1}, bothQuan)
	want := rules.Move{Square: 3, Dir: rules.DirCCW}
	if gain := gainOf(p, want); gain != 18 { // the quan square, then square 8 after a gap
		t.Fatalf("gain = %d, want 18", gain)
	}
	for seed := range seeds {
		if got := mustNew(t, Medium, seeded(seed)).Choose(p); got != want {
			t.Fatalf("seed %d chose %+v, want %+v", seed, got, want)
		}
	}
}

func TestSearchAvoidsACaptureThatHandsOverMore(t *testing.T) {
	p := board([12]uint8{1: 1, 2: 3, 6: 5, 7: 3, 11: 3}, bothQuan)
	bait := rules.Move{Square: 1, Dir: rules.DirCW}

	// The bait is the largest capture, but B then takes a quan worth more.
	for seed := range seeds {
		if got := mustNew(t, Easy, seeded(seed)).Choose(p); got != bait {
			t.Fatalf("seed %d: greedy chose %+v, so this board has no bait", seed, got)
		}
	}
	gain := gainOf(p, bait)
	reached := after(t, p, bait)
	var buf [10]rules.Move
	var handedOver int16
	for _, reply := range reached.LegalMoves(&buf) {
		handedOver = max(handedOver, gainOf(reached, reply))
	}
	if gain <= 0 || handedOver <= gain {
		t.Fatalf("the bait gains %d and hands over %d", gain, handedOver)
	}

	for seed := range seeds {
		if got := mustNew(t, Medium, seeded(seed)).Choose(p); got == bait {
			t.Fatalf("seed %d took the bait", seed)
		}
	}
}

func TestSearchDeclinesACaptureThatEndsTheGameInALoss(t *testing.T) {
	// Taking the last quan stone gains 15 and ends the game behind on the count.
	p := board([12]uint8{2: 2, 4: 2, 6: 5}, [2]bool{false, true})
	p.Captured = [2]int16{8, 43}
	finish := rules.Move{Square: 2, Dir: rules.DirCCW}
	ended := p
	ended.Apply(finish, nil)
	if !ended.BothQuanCaptured() {
		t.Fatalf("%+v does not end the game: %+v", finish, ended)
	}
	if r := ended.Settle(rules.EndBothQuan); r.Draw || r.Winner != rules.SeatB {
		t.Fatalf("the finish should lose the count: %+v", r)
	}

	for seed := range seeds {
		if got := mustNew(t, Easy, seeded(seed)).Choose(p); got != finish {
			t.Fatalf("seed %d: greedy chose %+v, so the finish is not the largest capture", seed, got)
		}
		if got := mustNew(t, Medium, seeded(seed)).Choose(p); got == finish {
			t.Fatalf("seed %d ended the game in a loss", seed)
		}
	}
}

func TestSearchRootShuffleVariesTiedMoves(t *testing.T) {
	// The board mirrors onto itself through squares 3 and 9, so A's two moves tie.
	p := board([12]uint8{3: 1, 9: 1}, bothQuan)
	seen := map[rules.Move]bool{}
	for seed := range seeds {
		seen[mustNew(t, Medium, seeded(seed)).Choose(p)] = true
	}
	if len(seen) != 2 {
		t.Errorf("%d seeds chose only %v", seeds, seen)
	}
}

func TestEvaluateScoresCapturesAndDoubleDebtForTheMover(t *testing.T) {
	p := rules.Position{Captured: [2]int16{10, 4}, Debt: [2]int32{1, 3}, ToMove: rules.SeatA}
	if got := evaluate(&p); got != 10 {
		t.Errorf("for A: %d, want 10", got)
	}
	p.ToMove = rules.SeatB
	if got := evaluate(&p); got != -10 {
		t.Errorf("for B: %d, want -10", got)
	}
}

func TestTerminalValueGivesTheHigherNetTheBonus(t *testing.T) {
	const margin = 8
	p := board([12]uint8{}, [2]bool{})
	p.Captured = [2]int16{39, 31}
	if got, want := terminalValue(&p, rules.EndBothQuan), winBonus+margin; got != want {
		t.Errorf("winner: %d, want %d", got, want)
	}
	p.ToMove = rules.SeatB
	if got, want := terminalValue(&p, rules.EndBothQuan), -winBonus-margin; got != want {
		t.Errorf("loser: %d, want %d", got, want)
	}
}

func TestTerminalValueScoresStonesInQuanSquaresForNobody(t *testing.T) {
	p := board([12]uint8{0: 4, 6: 2}, [2]bool{})
	p.Captured = [2]int16{32, 32}
	if got := terminalValue(&p, rules.EndBothQuan); got != 0 {
		t.Errorf("equal nets with uncounted stones: %d, want 0", got)
	}

	// A win well below 36 is still a win.
	p.Small = [12]uint8{0: 40}
	p.Captured = [2]int16{20, 10}
	if got, want := terminalValue(&p, rules.EndBothQuan), winBonus+10; got != want {
		t.Errorf("a win on a low count: %d, want %d", got, want)
	}
}

func TestTerminalValueRepaysDebtBeforeComparing(t *testing.T) {
	p := board([12]uint8{}, [2]bool{})
	p.Captured = [2]int16{38, 32}
	p.Debt = [2]int32{4, 0}
	if got, want := terminalValue(&p, rules.EndBothQuan), -winBonus-2; got != want {
		t.Errorf("A repays 4 from 38 against 32: %d, want %d", got, want)
	}
}

func TestSearchAllocatesNothing(t *testing.T) {
	p := rules.Start(rules.SeatA)
	cases := []struct {
		d    Difficulty
		runs int
	}{{Medium, 200}, {Hard, 3}}
	for _, c := range cases {
		s := mustNew(t, c.d, seeded(9))
		if allocs := testing.AllocsPerRun(c.runs, func() { s.Choose(p) }); allocs != 0 {
			t.Errorf("%v allocated %v times per Choose", c.d, allocs)
		}
	}
}

// BenchmarkChooseHard plays one pass over positions from real games against a
// depth-4 opponent for each op, so a short run still covers whole games rather
// than only their openings.
func BenchmarkChooseHard(b *testing.B) {
	hard := mustNew(b, Hard, seeded(21))
	positions := playedPositions(b, 150, hard, mustNew(b, Medium, seeded(22)), seeded(23))

	var total, worst time.Duration
	moves := 0
	for b.Loop() {
		for _, p := range positions {
			start := time.Now()
			hard.Choose(p)
			elapsed := time.Since(start)
			total += elapsed
			worst = max(worst, elapsed)
			moves++
		}
	}
	b.ReportMetric(0, "ns/op")
	b.ReportMetric(float64(total.Microseconds())/1000/float64(moves), "avg-ms/move")
	b.ReportMetric(float64(worst.Microseconds())/1000, "worst-ms/move")
}
