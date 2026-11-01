package rules

import "testing"

// replayTrace applies tr to from with plain arithmetic and no rule decisions, as
// a client does. It fails the test on a step the board cannot honour.
func replayTrace(t *testing.T, from Position, tr Trace) Position {
	t.Helper()
	p := from
	hand := 0
	for i, s := range tr {
		switch s.Kind {
		case StepLift:
			if hand != 0 {
				t.Fatalf("step %d lifts with %d stones still in hand", i, hand)
			}
			if p.Small[s.Square] != s.Count {
				t.Fatalf("step %d lifts %d from square %d holding %d", i, s.Count, s.Square, p.Small[s.Square])
			}
			p.Small[s.Square] = 0
			hand = int(s.Count)
		case StepDrop:
			if s.Count != 1 || hand == 0 {
				t.Fatalf("step %d drops %d with %d in hand", i, s.Count, hand)
			}
			p.Small[s.Square]++
			hand--
		case StepCapture:
			if p.Small[s.Square] != s.Count {
				t.Fatalf("step %d captures %d from square %d holding %d", i, s.Count, s.Square, p.Small[s.Square])
			}
			p.Small[s.Square] = 0
			p.Captured[s.Seat] += int16(s.Count)
			if s.Quan {
				if !isQuanSquare(s.Square) || !p.HasQuan[quanIndex(s.Square)] {
					t.Fatalf("step %d captures a quan stone that square %d does not have", i, s.Square)
				}
				p.HasQuan[quanIndex(s.Square)] = false
				p.Captured[s.Seat] += quanPoints
			}
		case StepSpread:
			if s.Count != 1 {
				t.Fatalf("step %d spreads %d stones", i, s.Count)
			}
			p.Small[s.Square]++
			if s.Borrowed == 1 {
				p.Captured[s.Seat.opponent()]--
				p.Debt[s.Seat]++
			} else {
				p.Captured[s.Seat]--
			}
		default:
			t.Fatalf("step %d has unknown kind %d", i, s.Kind)
		}
	}
	if hand != 0 {
		t.Fatalf("trace ends with %d stones in hand", hand)
	}
	return p
}

// checkReplay fails the test unless tr leads from one position to the other. The
// trace holds no turn change, so the mover is taken from the later position.
func checkReplay(t *testing.T, from, to Position, tr Trace) {
	t.Helper()
	got := replayTrace(t, from, tr)
	got.ToMove = to.ToMove
	if got != to {
		t.Fatalf("trace replay landed on %+v, want %+v\ntrace: %+v", got, to, tr)
	}
}

// checkTurnWalksOneWay fails the test unless the sowing steps of tr only ever move
// forward in direction d: one square for a drop or a relay lift, and two for a
// capture, across the gap before it.
func checkTurnWalksOneWay(t *testing.T, tr Trace, d Dir) {
	t.Helper()
	var prev *Step
	for i := range tr {
		s := &tr[i]
		if s.Kind == StepSpread {
			return
		}
		if prev != nil {
			want := d.from(prev.Square)
			if s.Kind == StepCapture {
				want = d.from(want)
			}
			if s.Square != want {
				t.Fatalf("step %d is on square %d after square %d in direction %d: %+v", i, s.Square, prev.Square, d, tr)
			}
		}
		prev = s
	}
}

func TestTraceStepFieldsFollowTheirKind(t *testing.T) {
	// A plays 1 +1: the last stone lands on 2, square 3 is the gap before square 4,
	// and square 5 is the gap before the quan square at 6.
	p := Position{Small: [12]uint8{1: 1, 4: 3, 6: 7, 7: 1}, HasQuan: bothQuan}
	var tr Trace
	p.Apply(Move{1, DirCCW}, &tr)
	want := Trace{
		{Kind: StepLift, Square: 1, Count: 1},
		{Kind: StepDrop, Square: 2, Count: 1},
		{Kind: StepCapture, Square: 4, Count: 3, Seat: SeatA},
		{Kind: StepCapture, Square: 6, Count: 7, Quan: true, Seat: SeatA},
	}
	if len(tr) != len(want) {
		t.Fatalf("trace = %+v, want %+v", tr, want)
	}
	for i := range want {
		if tr[i] != want[i] {
			t.Errorf("step %d = %+v, want %+v", i, tr[i], want[i])
		}
	}
}
