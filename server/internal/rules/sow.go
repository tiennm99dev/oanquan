package rules

import "fmt"

// Apply plays m and leaves the opponent to move. A nil tr records nothing and
// allocates nothing.
//
// m must be legal: it must come from LegalMoves, or have been checked as
// Game.Play does. Apply panics when a turn exceeds the proved bound on lifts,
// which only an impossible state can cause.
func (p *Position) Apply(m Move, tr *Trace) {
	last := m.Square
	for lifts := 1; ; lifts++ {
		if lifts > maxLifts {
			panic(fmt.Sprintf("rules: move %+v exceeded %d lifts at %+v", m, maxLifts, *p))
		}
		last = p.sow(last, m.Dir, tr)

		next := m.Dir.from(last)
		if p.isEmpty(next) {
			p.captureChain(next, m.Dir, tr)
			break
		}
		if isQuanSquare(next) { // a quan square is never relayed
			break
		}
		last = next
	}
	p.ToMove = p.ToMove.opponent()
}

// sow lifts every stone from sq, drops one into each following square and
// returns the square of the last drop. Twelve or more stones also drop into sq.
func (p *Position) sow(sq uint8, d Dir, tr *Trace) uint8 {
	hand := p.Small[sq]
	p.Small[sq] = 0
	tr.add(Step{Kind: StepLift, Square: sq, Count: hand})
	for ; hand > 0; hand-- {
		sq = d.from(sq)
		p.Small[sq]++
		tr.add(Step{Kind: StepDrop, Square: sq, Count: 1})
	}
	return sq
}

// captureChain runs from gap, an empty square, for the player to move. Each
// capture empties a square, so the chain ends. A capture never relays.
func (p *Position) captureChain(gap uint8, d Dir, tr *Trace) {
	for p.isEmpty(gap) {
		target := d.from(gap)
		if !p.isCapturable(target) {
			return
		}
		p.capture(target, tr)
		gap = d.from(target)
	}
}

func (p *Position) isCapturable(sq uint8) bool {
	if isQuanSquare(sq) {
		return p.Small[sq] >= quanCaptureMin
	}
	return p.Small[sq] > 0
}

// capture takes everything on sq for the player to move. A quan stone never
// returns to the board once taken.
func (p *Position) capture(sq uint8, tr *Trace) {
	taker := p.ToMove
	count := p.Small[sq]
	points := int16(count)
	p.Small[sq] = 0

	tookQuan := isQuanSquare(sq) && p.HasQuan[quanIndex(sq)]
	if tookQuan {
		p.HasQuan[quanIndex(sq)] = false
		points += quanPoints
	}
	p.Captured[taker] += points
	tr.add(Step{Kind: StepCapture, Square: sq, Count: count, Quan: tookQuan, Seat: taker})
}
