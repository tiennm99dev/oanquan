package rules

import (
	"math/rand/v2"
	"testing"
)

// checkResult fails the test unless r comes from a position holding all 70 points:
// the breakdown adds up, each net lies in 0 to 70, and with the uncounted stones
// the nets total 70.
func checkResult(t *testing.T, r Result) {
	t.Helper()
	for _, s := range []Seat{SeatA, SeatB} {
		o := s.opponent()
		if r.Net[s] != r.Captured[s]+r.Row[s]-r.Debt[s]+r.Debt[o] {
			t.Fatalf("net of seat %d does not add up: %+v", s, r)
		}
		if r.Net[s] < 0 || r.Net[s] > totalPoints {
			t.Fatalf("net of seat %d out of range: %+v", s, r)
		}
		if r.Debt[s] < 0 || r.Debt[s] > r.Captured[s]+r.Row[s] {
			t.Fatalf("seat %d pays more than it holds: %+v", s, r)
		}
	}
	if r.Net[SeatA]+r.Net[SeatB]+r.Uncounted != totalPoints {
		t.Fatalf("nets and uncounted do not total %d: %+v", totalPoints, r)
	}
	if r.Reason != EndForfeit {
		checkVerdict(t, r)
	}
}

func checkVerdict(t *testing.T, r Result) {
	t.Helper()
	switch {
	case r.Net[SeatA] == r.Net[SeatB]:
		if !r.Draw {
			t.Fatalf("equal nets without a draw: %+v", r)
		}
	case r.Draw:
		t.Fatalf("a draw with unequal nets: %+v", r)
	case r.Net[r.Winner] < r.Net[r.Winner.opponent()]:
		t.Fatalf("the lower net won: %+v", r)
	}
}

func TestSettleVectors(t *testing.T) {
	tests := []struct {
		name      string
		small     [12]uint8
		quan      [2]bool
		captured  [2]int16
		debt      [2]int32
		wantPaid  [2]int
		wantNet   [2]int
		uncounted int
		winner    Seat
		draw      bool
	}{
		{"debt above holdings", [12]uint8{7: 10}, noQuan, [2]int16{0, 60}, [2]int32{5, 0},
			[2]int{0, 0}, [2]int{0, 70}, 0, SeatB, false},
		{"debt above holdings with quan stones left", [12]uint8{7: 10}, bothQuan, [2]int16{0, 40}, [2]int32{5, 0},
			[2]int{0, 0}, [2]int{0, 50}, 20, SeatB, false},
		{"debt partly above holdings", [12]uint8{7: 10}, bothQuan, [2]int16{3, 37}, [2]int32{5, 0},
			[2]int{3, 0}, [2]int{0, 50}, 20, SeatB, false},
		{"debt within holdings", [12]uint8{7: 10}, bothQuan, [2]int16{10, 30}, [2]int32{5, 0},
			[2]int{5, 0}, [2]int{5, 45}, 20, SeatB, false},
		{"mutual debts net off", [12]uint8{1: 5, 7: 5}, bothQuan, [2]int16{20, 20}, [2]int32{7, 4},
			[2]int{3, 0}, [2]int{22, 28}, 20, SeatB, false},
		{"equal mutual debts cancel", [12]uint8{1: 5, 7: 5}, bothQuan, [2]int16{20, 20}, [2]int32{9, 9},
			[2]int{0, 0}, [2]int{25, 25}, 20, 0, true},
		{"win below 36", [12]uint8{0: 7, 6: 5}, noQuan, [2]int16{30, 28}, [2]int32{},
			[2]int{}, [2]int{30, 28}, 12, SeatA, false},
		{"draw below 35", [12]uint8{}, noQuan6, [2]int16{30, 30}, [2]int32{},
			[2]int{}, [2]int{30, 30}, 10, 0, true},
		{"draw at 35", [12]uint8{}, noQuan, [2]int16{35, 35}, [2]int32{},
			[2]int{}, [2]int{35, 35}, 0, 0, true},
		{"one-point lead with an odd leftover", [12]uint8{0: 5}, noQuan, [2]int16{33, 32}, [2]int32{},
			[2]int{}, [2]int{33, 32}, 5, SeatA, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			p := Position{Small: tc.small, HasQuan: tc.quan, Captured: tc.captured, Debt: tc.debt}
			checkInvariant(t, p)
			before := p
			r := p.Settle(EndNoProgress)
			if p != before {
				t.Errorf("Settle changed the position to %+v", p)
			}
			checkResult(t, r)
			if r.Debt != tc.wantPaid || r.Net != tc.wantNet || r.Uncounted != tc.uncounted {
				t.Errorf("paid %v, net %v, uncounted %d; want %v, %v, %d",
					r.Debt, r.Net, r.Uncounted, tc.wantPaid, tc.wantNet, tc.uncounted)
			}
			if r.Draw != tc.draw || (!tc.draw && r.Winner != tc.winner) {
				t.Errorf("winner %d draw %v, want %d %v", r.Winner, r.Draw, tc.winner, tc.draw)
			}
			if r.Reason != EndNoProgress {
				t.Errorf("reason = %d", r.Reason)
			}
		})
	}
}

func TestSettleSupplyEndLeavesStonesUncounted(t *testing.T) {
	p := Position{Small: [12]uint8{6: 3, 7: 2}, HasQuan: bothQuan, Captured: [2]int16{1, 3}}
	r := p.Settle(EndNoSupply)
	if r.Net != [2]int{1, 5} || r.Uncounted != 23 || r.Draw || r.Winner != SeatB {
		t.Errorf("got %+v", r)
	}
	if r.Row != [2]int{0, 2} || r.Captured != [2]int{1, 3} {
		t.Errorf("breakdown %+v", r)
	}
}

func TestSettleOfTwoPlayersHoldingNothingIsADraw(t *testing.T) {
	p := Position{Small: [12]uint8{0: 30, 6: 40}, Debt: [2]int32{5, 0}}
	r := p.Settle(EndRepetition)
	if r.Net != [2]int{0, 0} || !r.Draw || r.Uncounted != 70 {
		t.Errorf("got %+v", r)
	}
}

func TestSettleTotalsSeventyFromEveryFullPosition(t *testing.T) {
	r := rand.New(rand.NewPCG(11, 12))
	data := make([]byte, 15)
	for range 50_000 {
		for i := range data {
			data[i] = byte(r.IntN(14))
		}
		p := fullPosition(uint8(r.IntN(8)), data)
		checkInvariant(t, p)
		checkResult(t, p.Settle(EndNoProgress))
	}
}
