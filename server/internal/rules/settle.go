package rules

// EndReason says why a game ended.
type EndReason uint8

// The ways a game ends. All but EndForfeit go to the normal count.
const (
	EndBothQuan   EndReason = iota // both quan stones were captured
	EndNoSupply                    // an empty row and too few captured stones to spread
	EndRepetition                  // a position occurred for the third time
	EndNoProgress                  // 60 consecutive turns with no capture and no spread
	EndTurnLimit                   // 500 total turns
	EndForfeit                     // a player left a running game
)

// Result is the final count.
//
// Debt[p] is what p actually pays: mutual debts net off first, and the amount is
// capped at what p holds. Net[p] = Captured[p] + Row[p] - Debt[p] + Debt[opponent],
// so the breakdown adds up. Each net lies in 0 to 70 for a position that satisfies
// the play invariant, and Net[A] + Net[B] + Uncounted = 70.
//
// Winner means nothing when Draw is true.
type Result struct {
	Reason                   EndReason
	Winner                   Seat
	Draw                     bool
	Captured, Row, Debt, Net [2]int
	Uncounted                int // small stones in quan squares plus 10 per quan stone on the board
}

// Settle runs the final count: rows go to their owners, stones left in quan
// squares and quan stones on the board go to nobody, debts are repaid, the higher
// net wins and equal nets draw. It does not change p.
func (p *Position) Settle(reason EndReason) Result {
	r := Result{Reason: reason}
	var holds [2]int
	for _, s := range [2]Seat{SeatA, SeatB} {
		r.Captured[s] = int(p.Captured[s])
		first := rowStart(s)
		for sq := first; sq < first+rowSize; sq++ {
			r.Row[s] += int(p.Small[sq])
		}
		holds[s] = r.Captured[s] + r.Row[s]
	}
	for _, s := range [2]Seat{SeatA, SeatB} {
		owed := int(p.Debt[s]) - int(p.Debt[s.opponent()])
		r.Debt[s] = min(max(owed, 0), holds[s])
	}
	for _, s := range [2]Seat{SeatA, SeatB} {
		r.Net[s] = holds[s] - r.Debt[s] + r.Debt[s.opponent()]
	}

	for i, quanSquare := range [2]uint8{0, rowSize + 1} {
		r.Uncounted += int(p.Small[quanSquare])
		if p.HasQuan[i] {
			r.Uncounted += quanPoints
		}
	}

	switch {
	case r.Net[SeatA] > r.Net[SeatB]:
		r.Winner = SeatA
	case r.Net[SeatB] > r.Net[SeatA]:
		r.Winner = SeatB
	default:
		r.Draw = true
	}
	return r
}
