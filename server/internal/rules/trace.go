package rules

// StepKind says what one Step does.
type StepKind uint8

// The step kinds. The meaning of the other Step fields depends on the kind.
const (
	// StepLift lifts Count stones from Square.
	StepLift StepKind = iota
	// StepDrop drops one stone into Square, and Count is 1.
	StepDrop
	// StepCapture takes Count small stones from Square for Seat. Quan true adds
	// 10 points for the quan stone.
	StepCapture
	// StepSpread places one stone in Square for the spreader Seat, and Count is
	// 1. Borrowed is 1 when the stone came from the opponent's Captured and
	// otherwise 0. A whole spread is 5 steps, with the spreader's own stones
	// used first.
	StepSpread
)

// Step is one visible change to the board. Seat is set only on StepCapture and
// StepSpread.
type Step struct {
	Kind          StepKind
	Square, Count uint8
	Quan          bool
	Seat          Seat
	Borrowed      uint8
}

// Trace lists the steps of a turn in order. Replaying it from the earlier
// position lands exactly on the later one.
type Trace []Step

// add records s. A nil receiver records nothing and allocates nothing, which is
// what search relies on.
func (t *Trace) add(s Step) {
	if t != nil {
		*t = append(*t, s)
	}
}
