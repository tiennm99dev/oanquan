package rules

import "testing"

func TestBeginTurnDoesNothingWithStonesInTheRow(t *testing.T) {
	p := Position{Small: [12]uint8{3: 1}, HasQuan: bothQuan, Captured: [2]int16{9, 9}}
	before := p
	var tr Trace
	if !p.BeginTurn(&tr) {
		t.Fatal("BeginTurn reported no supply")
	}
	if p != before || len(tr) != 0 {
		t.Errorf("BeginTurn changed the position to %+v with trace %+v", p, tr)
	}
}

func TestBeginTurnSpreadsAndBorrows(t *testing.T) {
	aRow := [12]uint8{1: 1, 2: 1, 3: 1, 4: 1, 5: 1}
	bRow := [12]uint8{7: 1, 8: 1, 9: 1, 10: 1, 11: 1}
	tests := []struct {
		name         string
		mover        Seat
		captured     [2]int16
		debt         [2]int32
		wantSmall    [12]uint8
		wantCaptured [2]int16
		wantDebt     [2]int32
		wantBorrowed int
	}{
		{"own stones are enough", SeatA, [2]int16{7, 3}, [2]int32{}, aRow, [2]int16{2, 3}, [2]int32{}, 0},
		{"exactly five own stones", SeatB, [2]int16{0, 5}, [2]int32{}, bRow, [2]int16{0, 0}, [2]int32{}, 0},
		{"borrow", SeatA, [2]int16{2, 10}, [2]int32{}, aRow, [2]int16{0, 7}, [2]int32{3, 0}, 3},
		{"borrow by B adds to existing debt", SeatB, [2]int16{20, 1}, [2]int32{1, 2}, bRow, [2]int16{16, 0}, [2]int32{1, 6}, 4},
		{"everything borrowed", SeatA, [2]int16{0, 59}, [2]int32{}, aRow, [2]int16{0, 54}, [2]int32{5, 0}, 5},
		{"combined stock of exactly five", SeatA, [2]int16{1, 4}, [2]int32{}, aRow, [2]int16{0, 0}, [2]int32{4, 0}, 4},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			before := Position{HasQuan: bothQuan, Captured: tc.captured, Debt: tc.debt, ToMove: tc.mover}
			p := before
			var tr Trace
			if !p.BeginTurn(&tr) {
				t.Fatal("BeginTurn reported no supply")
			}
			want := Position{Small: tc.wantSmall, HasQuan: bothQuan, Captured: tc.wantCaptured, Debt: tc.wantDebt, ToMove: tc.mover}
			if p != want {
				t.Errorf("got %+v, want %+v", p, want)
			}
			if len(tr) != rowSize {
				t.Fatalf("trace has %d steps, want %d: %+v", len(tr), rowSize, tr)
			}
			checkReplay(t, before, p, tr)
			for i, s := range tr {
				if s.Kind != StepSpread || s.Seat != tc.mover || s.Count != 1 {
					t.Errorf("step %d = %+v", i, s)
				}
				// The spreader's own stones go first, so borrowed steps come last.
				wantBorrowed := uint8(0)
				if i >= rowSize-tc.wantBorrowed {
					wantBorrowed = 1
				}
				if s.Borrowed != wantBorrowed {
					t.Errorf("step %d Borrowed = %d, want %d", i, s.Borrowed, wantBorrowed)
				}
			}
		})
	}
}

func TestBeginTurnWithoutSupplyChangesNothing(t *testing.T) {
	p := Position{Small: [12]uint8{6: 3, 7: 2}, HasQuan: bothQuan, Captured: [2]int16{1, 3}}
	before := p
	var tr Trace
	if p.BeginTurn(&tr) {
		t.Fatal("BeginTurn spread with a combined stock of 4")
	}
	if p != before || len(tr) != 0 {
		t.Errorf("BeginTurn changed the position to %+v with trace %+v", p, tr)
	}
}

func TestBeginTurnWithNilTraceDoesNotAllocate(t *testing.T) {
	board := Position{HasQuan: bothQuan, Captured: [2]int16{2, 10}}
	var p Position
	allocs := testing.AllocsPerRun(1000, func() {
		p = board
		p.BeginTurn(nil)
	})
	if allocs != 0 {
		t.Errorf("BeginTurn allocated %v times per run", allocs)
	}
}
