package rules

import "testing"

// applyVector is one row of the move table. Captured starts at zero on both sides
// and many boards are partial, so only the transition is tested here.
type applyVector struct {
	name      string
	small     [12]uint8
	quan      [2]bool
	mover     Seat
	move      Move
	wantSmall [12]uint8
	wantQuan  [2]bool
	gain      int16
}

var applyVectors = []applyVector{
	{"opening capture through two quan squares", setupBoard, bothQuan, SeatA, Move{1, DirCCW},
		[12]uint8{1, 0, 0, 6, 6, 6, 1, 0, 6, 6, 6, 6}, bothQuan, 6},
	{"opening with no capture", setupBoard, bothQuan, SeatA, Move{5, DirCCW},
		[12]uint8{1, 6, 6, 6, 6, 0, 1, 6, 6, 6, 6, 0}, bothQuan, 0},
	{"opening where a protected quan ends the turn", setupBoard, bothQuan, SeatA, Move{1, DirCW},
		[12]uint8{1, 0, 6, 6, 6, 6, 1, 0, 6, 6, 6, 6}, bothQuan, 0},
	{"chain into a quan square", [12]uint8{1: 1, 4: 3, 6: 7, 7: 1}, bothQuan, SeatA, Move{1, DirCCW},
		[12]uint8{2: 1, 7: 1}, noQuan6, 20},
	{"quan non", [12]uint8{3: 1, 6: 4}, bothQuan, SeatA, Move{3, DirCCW},
		[12]uint8{4: 1, 6: 4}, bothQuan, 0},
	{"quan non on a captured quan square", [12]uint8{3: 1, 6: 4}, noQuan6, SeatA, Move{3, DirCCW},
		[12]uint8{4: 1, 6: 4}, noQuan6, 0},
	{"captured quan square capturable at 5", [12]uint8{3: 1, 6: 5}, noQuan6, SeatA, Move{3, DirCCW},
		[12]uint8{4: 1}, noQuan6, 5},
	{"gap then an empty target", [12]uint8{1: 2, 4: 1}, noQuan6, SeatA, Move{4, DirCCW},
		[12]uint8{1: 2, 5: 1}, noQuan6, 0},
	{"gap after sowing", [12]uint8{4: 1, 7: 3}, noQuan6, SeatA, Move{4, DirCCW},
		[12]uint8{5: 1}, noQuan6, 3},
	{"gap after a capture", [12]uint8{2: 1, 5: 2, 7: 3}, noQuan6, SeatA, Move{2, DirCCW},
		[12]uint8{3: 1}, noQuan6, 5},
	{"gap after sowing, direction -1, B moves", [12]uint8{5: 3, 8: 1}, noQuan6, SeatB, Move{8, DirCW},
		[12]uint8{7: 1}, noQuan6, 3},
	{"gap after sowing, square 0", [12]uint8{2: 1, 11: 2}, noQuan0, SeatA, Move{2, DirCW},
		[12]uint8{1: 1}, noQuan0, 2},
	{"gap after a capture, direction -1, B moves", [12]uint8{5: 3, 7: 2, 10: 1}, noQuan6, SeatB, Move{10, DirCW},
		[12]uint8{9: 1}, noQuan6, 5},
	{"gap after a capture, square 0", [12]uint8{1: 2, 4: 1, 11: 3}, noQuan0, SeatA, Move{4, DirCW},
		[12]uint8{3: 1}, noQuan0, 5},
	{"not a gap: quan stone with no small stones", [12]uint8{4: 1, 7: 3}, bothQuan, SeatA, Move{4, DirCCW},
		[12]uint8{5: 1, 7: 3}, bothQuan, 0},
	{"not a gap: captured square holding a stone", [12]uint8{4: 1, 6: 1, 7: 3}, noQuan6, SeatA, Move{4, DirCCW},
		[12]uint8{5: 1, 6: 1, 7: 3}, noQuan6, 0},
	{"not a gap after a capture: quan stone", [12]uint8{2: 1, 5: 2, 7: 3}, bothQuan, SeatA, Move{2, DirCCW},
		[12]uint8{3: 1, 7: 3}, bothQuan, 2},
	{"not a gap after a capture: holding a stone", [12]uint8{2: 1, 5: 2, 6: 1, 7: 3}, noQuan6, SeatA, Move{2, DirCCW},
		[12]uint8{3: 1, 6: 1, 7: 3}, noQuan6, 2},
	{"last stone inside a quan square", [12]uint8{1: 1, 5: 1, 7: 2}, bothQuan, SeatA, Move{5, DirCCW},
		[12]uint8{0, 1, 0, 0, 0, 0, 1, 0, 1, 1, 0, 0}, bothQuan, 0},
	{"last stone fills an empty quan square", [12]uint8{5: 1, 7: 2}, noQuan6, SeatA, Move{5, DirCCW},
		[12]uint8{0, 0, 0, 0, 0, 0, 1, 0, 1, 1, 0, 0}, noQuan6, 0},
	{"capture in the mover's own row", [12]uint8{1: 1, 4: 2}, bothQuan, SeatA, Move{1, DirCCW},
		[12]uint8{2: 1}, bothQuan, 2},
	{"sowing twelve stones also drops into the origin", [12]uint8{1: 12}, bothQuan, SeatA, Move{1, DirCCW},
		[12]uint8{1, 1, 0, 2, 0, 2, 1, 1, 1, 1, 1, 1}, bothQuan, 0},
	{"a captured quan square receives stones and stays without its quan stone", [12]uint8{5: 2}, noQuan6, SeatA, Move{5, DirCCW},
		[12]uint8{6: 1, 7: 1}, noQuan6, 0},
	{"a capture never relays", [12]uint8{1: 1, 4: 2, 5: 3}, bothQuan, SeatA, Move{1, DirCCW},
		[12]uint8{2: 1, 5: 3}, bothQuan, 2},
	{"direction -1 relays across the quan square", [12]uint8{7: 1, 5: 2}, bothQuan, SeatB, Move{7, DirCW},
		[12]uint8{3: 1, 4: 1, 6: 1}, bothQuan, 0},
}

func runApplyVector(t *testing.T, v applyVector) {
	t.Helper()
	before := Position{Small: v.small, HasQuan: v.quan, ToMove: v.mover}

	traced := before
	var tr Trace
	traced.Apply(v.move, &tr)

	untraced := before
	untraced.Apply(v.move, nil)
	if traced != untraced {
		t.Errorf("a nil trace changed the result: %+v against %+v", untraced, traced)
	}

	want := Position{Small: v.wantSmall, HasQuan: v.wantQuan, ToMove: v.mover.opponent()}
	want.Captured[v.mover] = v.gain
	if traced != want {
		t.Errorf("Apply(%+v) on %+v\n got %+v\nwant %+v", v.move, before, traced, want)
	}
	checkReplay(t, before, traced, tr)
	checkTurnWalksOneWay(t, tr, v.move.Dir)
}

func TestApplyVectors(t *testing.T) {
	for _, v := range applyVectors {
		t.Run(v.name, func(t *testing.T) { runApplyVector(t, v) })
	}
}

// rotated is v from the other side of the board: same direction, seats swapped.
func rotated(v applyVector) applyVector {
	spin := func(sq int) int { return (sq + 6) % 12 }
	v.small, v.wantSmall = remap(v.small, spin), remap(v.wantSmall, spin)
	v.quan, v.wantQuan = swapped(v.quan), swapped(v.wantQuan)
	v.mover = v.mover.opponent()
	v.move.Square = uint8(spin(int(v.move.Square)))
	return v
}

// mirrored is v reflected across the axis through the middle of each row: the
// quan squares trade places, each seat keeps its row and the direction reverses.
func mirrored(v applyVector) applyVector {
	flip := func(sq int) int { return (6 - sq + 12) % 12 }
	v.small, v.wantSmall = remap(v.small, flip), remap(v.wantSmall, flip)
	v.quan, v.wantQuan = swapped(v.quan), swapped(v.wantQuan)
	v.move.Square = uint8(flip(int(v.move.Square)))
	v.move.Dir = -v.move.Dir
	return v
}

func remap(board [12]uint8, to func(int) int) [12]uint8 {
	var out [12]uint8
	for sq, n := range board {
		out[to(sq)] = n
	}
	return out
}

func swapped(quan [2]bool) [2]bool { return [2]bool{quan[1], quan[0]} }

// The rules have no favourite side or direction, so every row of the table must
// hold for both seats, both directions and both quan squares.
func TestApplyVectorsHoldUnderBoardSymmetry(t *testing.T) {
	for _, v := range applyVectors {
		t.Run(v.name, func(t *testing.T) {
			t.Run("rotated", func(t *testing.T) { runApplyVector(t, rotated(v)) })
			t.Run("mirrored", func(t *testing.T) { runApplyVector(t, mirrored(v)) })
			t.Run("rotated and mirrored", func(t *testing.T) { runApplyVector(t, mirrored(rotated(v))) })
		})
	}
}

func TestSowingPutsAStoneInTheOriginOnlyFromTwelveStones(t *testing.T) {
	dropsOnOrigin := func(stones uint8) int {
		p := Position{Small: [12]uint8{1: stones}, HasQuan: bothQuan}
		var tr Trace
		p.sow(1, DirCCW, &tr)
		n := 0
		for _, s := range tr {
			if s.Kind == StepDrop && s.Square == 1 {
				n++
			}
		}
		return n
	}
	for stones, want := range map[uint8]int{11: 0, 12: 1, 23: 1, 24: 2} {
		if got := dropsOnOrigin(stones); got != want {
			t.Errorf("sowing %d stones dropped %d into the origin, want %d", stones, got, want)
		}
	}
}

func TestCapturedQuanSquareLifeCycle(t *testing.T) {
	// Protected at 4 with its quan stone, then fed to 5 and captured with the stone.
	p := Position{Small: [12]uint8{3: 1, 5: 1, 6: 4}, HasQuan: bothQuan}
	p.Apply(Move{5, DirCCW}, nil)
	if p.Small[6] != 5 || !p.HasQuan[1] {
		t.Fatalf("after feeding: %+v", p)
	}
	p.ToMove = SeatA
	p.Apply(Move{3, DirCCW}, nil)
	if p.Small[6] != 0 || p.HasQuan[1] || p.Captured[SeatA] != 15 {
		t.Fatalf("after capturing at 5: %+v", p)
	}

	// With the stone gone the square fills again, stays protected below 5, never
	// gets the stone back, and is capturable at 5 for its small stones alone.
	for stones, gain := range map[uint8]int16{4: 0, 5: 5} {
		q := Position{Small: [12]uint8{3: 1, 6: stones}, HasQuan: p.HasQuan}
		q.Apply(Move{3, DirCCW}, nil)
		if q.HasQuan[1] {
			t.Errorf("the quan stone came back with %d stones: %+v", stones, q)
		}
		if q.Captured[SeatA] != gain {
			t.Errorf("gain with %d stones = %d, want %d", stones, q.Captured[SeatA], gain)
		}
	}
}

func TestDirectionStaysFixedThroughATurn(t *testing.T) {
	for _, d := range []Dir{DirCCW, DirCW} {
		for sq := uint8(1); sq <= 5; sq++ {
			p := Start(SeatA)
			var tr Trace
			p.Apply(Move{sq, d}, &tr)
			checkTurnWalksOneWay(t, tr, d)
		}
	}
}

func TestApplyPanicsWhenTheLiftBoundIsExceeded(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("no panic from a turn that cannot end")
		}
	}()
	// A direction of zero is an impossible state: the stone relays onto itself.
	p := Position{Small: [12]uint8{1: 1}, HasQuan: bothQuan}
	p.Apply(Move{1, 0}, nil)
}

func TestApplyWithNilTraceDoesNotAllocate(t *testing.T) {
	boards := []Position{
		Start(SeatA),
		{Small: [12]uint8{1: 1, 4: 3, 6: 7, 7: 1}, HasQuan: bothQuan},
	}
	for _, board := range boards {
		var p Position
		allocs := testing.AllocsPerRun(1000, func() {
			p = board
			p.Apply(Move{1, DirCCW}, nil)
		})
		if allocs != 0 {
			t.Errorf("Apply allocated %v times per run on %+v", allocs, board)
		}
	}
}

func FuzzApply(f *testing.F) {
	f.Add(uint8(0b110), []byte{0, 5, 5, 5, 5, 5, 0, 5, 5, 5, 5, 5, 0, 0, 0})
	f.Add(uint8(0b111), []byte{0, 0, 0, 0, 0, 0, 0, 1, 2, 3, 4, 5, 0, 7, 4})
	f.Add(uint8(0b000), []byte{7, 1, 0, 2, 0, 3, 5, 0, 1, 0, 2, 0, 30, 50, 0})
	f.Add(uint8(0b010), []byte{0, 12, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 2, 0, 0})
	f.Add(uint8(0b100), []byte{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1, 0, 0, 5, 0})
	f.Fuzz(func(t *testing.T, flags uint8, data []byte) {
		p := fullPosition(flags, data)
		checkInvariant(t, p)
		checkResult(t, p.Settle(EndRepetition))

		spread := p
		var spreadTrace Trace
		if !spread.BeginTurn(&spreadTrace) {
			if spread != p || len(spreadTrace) != 0 {
				t.Fatalf("a failed BeginTurn changed the position: %+v", spread)
			}
			return
		}
		checkInvariant(t, spread)
		checkReplay(t, p, spread, spreadTrace)

		var buf [10]Move
		moves := spread.LegalMoves(&buf)
		if len(moves) == 0 {
			t.Fatalf("no legal moves after BeginTurn: %+v", spread)
		}
		for _, m := range moves {
			after := spread
			var tr Trace
			after.Apply(m, &tr)
			checkInvariant(t, after)
			checkReplay(t, spread, after, tr)
			checkTurnWalksOneWay(t, tr, m.Dir)
			checkResult(t, after.Settle(EndRepetition))

			untraced := spread
			untraced.Apply(m, nil)
			if untraced != after {
				t.Fatalf("a nil trace changed the result of %+v: %+v against %+v", m, untraced, after)
			}
		}
	})
}
