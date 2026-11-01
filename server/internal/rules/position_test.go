package rules

import (
	"slices"
	"testing"
)

var (
	bothQuan = [2]bool{true, true}
	noQuan   = [2]bool{false, false}
	noQuan0  = [2]bool{false, true} // the quan stone on square 0 is gone
	noQuan6  = [2]bool{true, false} // the quan stone on square 6 is gone

	setupBoard = [12]uint8{0, 5, 5, 5, 5, 5, 0, 5, 5, 5, 5, 5}
)

// checkInvariant fails the test unless p holds exactly the 70 points of a game.
func checkInvariant(t *testing.T, p Position) {
	t.Helper()
	total := int(p.Captured[SeatA]) + int(p.Captured[SeatB])
	for _, n := range p.Small {
		total += int(n)
	}
	for _, has := range p.HasQuan {
		if has {
			total += quanPoints
		}
	}
	if total != totalPoints {
		t.Fatalf("position holds %d points, want %d: %+v", total, totalPoints, p)
	}
	for _, s := range []Seat{SeatA, SeatB} {
		if p.Captured[s] < 0 || p.Debt[s] < 0 {
			t.Fatalf("negative stock for seat %d: %+v", s, p)
		}
	}
}

// fullPosition turns arbitrary input into a position that satisfies the play
// invariant. Debt is left to the caller's input as well, because any debt is
// reachable through a repeating line.
func fullPosition(flags uint8, data []byte) Position {
	at := func(i int) int {
		if i < len(data) {
			return int(data[i])
		}
		return 0
	}
	p := Position{
		ToMove:  Seat(flags & 1),
		HasQuan: [2]bool{flags&2 != 0, flags&4 != 0},
		Debt:    [2]int32{int32(at(13)), int32(at(14))},
	}
	left := totalPoints
	for _, has := range p.HasQuan {
		if has {
			left -= quanPoints
		}
	}
	for sq := range p.Small {
		n := min(at(sq), left)
		p.Small[sq] = uint8(n)
		left -= n
	}
	p.Captured[SeatA] = int16(min(at(12), left))
	p.Captured[SeatB] = int16(left) - p.Captured[SeatA]
	return p
}

func TestStartHoldsTheSetup(t *testing.T) {
	for _, first := range []Seat{SeatA, SeatB} {
		p := Start(first)
		checkInvariant(t, p)
		want := Position{Small: setupBoard, HasQuan: bothQuan, ToMove: first}
		if p != want {
			t.Errorf("Start(%d) = %+v, want %+v", first, p, want)
		}
	}
}

func TestLegalMoves(t *testing.T) {
	tests := []struct {
		name  string
		small [12]uint8
		seat  Seat
		want  []Move
	}{
		{"both directions on each stocked square of A", [12]uint8{0: 9, 2: 1, 5: 2, 7: 3}, SeatA,
			[]Move{{2, DirCCW}, {2, DirCW}, {5, DirCCW}, {5, DirCW}}},
		{"both directions on each stocked square of B", [12]uint8{6: 9, 1: 3, 7: 1, 11: 2}, SeatB,
			[]Move{{7, DirCCW}, {7, DirCW}, {11, DirCCW}, {11, DirCW}}},
		{"an empty row has none", [12]uint8{0: 9, 6: 9, 7: 3}, SeatA, []Move{}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			p := Position{Small: tc.small, HasQuan: bothQuan, ToMove: tc.seat}
			var buf [10]Move
			if got := p.LegalMoves(&buf); !slices.Equal(got, tc.want) {
				t.Errorf("LegalMoves = %v, want %v", got, tc.want)
			}
		})
	}

	start := Start(SeatA)
	var buf [10]Move
	if got := len(start.LegalMoves(&buf)); got != 10 {
		t.Errorf("setup has %d legal moves, want 10", got)
	}
}

func TestBothQuanCaptured(t *testing.T) {
	for _, tc := range []struct {
		quan [2]bool
		want bool
	}{{bothQuan, false}, {noQuan0, false}, {noQuan6, false}, {noQuan, true}} {
		p := Position{HasQuan: tc.quan}
		if got := p.BothQuanCaptured(); got != tc.want {
			t.Errorf("BothQuanCaptured with %v = %v, want %v", tc.quan, got, tc.want)
		}
	}
}
