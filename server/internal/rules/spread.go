package rules

// BeginTurn prepares the turn for the player to move. When that player's row is
// empty it places one stone on each of their squares, from their own Captured
// first, with any shortfall taken from the opponent's Captured and added to
// their Debt. A nil tr records nothing and allocates nothing.
//
// It returns false, changing nothing, when the two Captured stocks together
// cannot fill the row, which ends the game.
func (p *Position) BeginTurn(tr *Trace) bool {
	mover := p.ToMove
	if !p.rowEmpty(mover) {
		return true
	}
	opponent := mover.opponent()
	if p.Captured[mover]+p.Captured[opponent] < rowSize {
		return false
	}

	own := min(p.Captured[mover], rowSize)
	borrowed := rowSize - own
	p.Captured[mover] -= own
	p.Captured[opponent] -= borrowed
	p.Debt[mover] += int32(borrowed)

	first := rowStart(mover)
	for i := range uint8(rowSize) {
		p.Small[first+i] = 1
		step := Step{Kind: StepSpread, Square: first + i, Count: 1, Seat: mover}
		if int16(i) >= own {
			step.Borrowed = 1
		}
		tr.add(step)
	}
	return true
}
