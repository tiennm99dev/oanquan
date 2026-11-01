package rules

import "errors"

// The errors Game.Play returns.
var (
	ErrIllegalMove = errors.New("rules: illegal move")
	ErrGameOver    = errors.New("rules: game over")
)

// Game wraps a Position with what only a whole game knows: the occurrences of
// each position, the no-progress counter, the turn count and the result. It is
// not safe for concurrent use.
type Game struct {
	pos        Position
	seen       map[Position]uint8
	noProgress int
	turns      int
	over       bool
	result     Result
}

// NewGame starts a game from the setup position with first to move.
func NewGame(first Seat) *Game {
	return Resume(Start(first))
}

// Resume starts a game from p, counting p as its first occurrence. It is meant
// for tests, fixtures and room tests. It panics when the mover's row is empty,
// because that mover would have no legal moves and the game would not be over;
// call BeginTurn on the position first.
func Resume(p Position) *Game {
	if p.rowEmpty(p.ToMove) {
		panic("rules: Resume needs a mover with stones in their row")
	}
	g := &Game{pos: p, seen: make(map[Position]uint8)}
	g.countPosition()
	return g
}

// Position returns a copy of the current position.
func (g *Game) Position() Position { return g.pos }

// Legal returns the moves open to the player to move, in a slice the caller
// owns. It is empty once the game is over.
func (g *Game) Legal() []Move {
	if g.over {
		return nil
	}
	var buf [10]Move
	return append([]Move(nil), g.pos.LegalMoves(&buf)...)
}

// Play validates and plays m for the player to move, then applies every end
// check. The trace covers the move and any spread by the next player. It returns
// ErrGameOver or ErrIllegalMove, changing nothing, when m cannot be played.
func (g *Game) Play(m Move) (Trace, error) {
	if g.over {
		return nil, ErrGameOver
	}
	if !g.pos.isLegal(m) {
		return nil, ErrIllegalMove
	}

	var tr Trace
	mover := g.pos.ToMove
	capturedBefore := g.pos.Captured[mover]
	g.pos.Apply(m, &tr)
	g.turns++
	g.noProgress++
	if g.pos.Captured[mover] != capturedBefore {
		g.noProgress = 0
	}
	if g.pos.BothQuanCaptured() {
		g.finish(EndBothQuan)
		return tr, nil
	}

	stepsBefore := len(tr)
	if !g.pos.BeginTurn(&tr) {
		g.finish(EndNoSupply)
		return tr, nil
	}
	if len(tr) != stepsBefore {
		g.noProgress = 0
	}

	switch {
	case g.countPosition() >= repetitionLimit:
		g.finish(EndRepetition)
	case g.noProgress >= noProgressLimit:
		g.finish(EndNoProgress)
	case g.turns >= turnLimit:
		g.finish(EndTurnLimit)
	}
	return tr, nil
}

// Forfeit ends a running game because loser left. Leaving always loses, so the
// opponent wins whatever the count says, and the nets stay as counted. Once the
// game is over it changes nothing and returns the existing result.
func (g *Game) Forfeit(loser Seat) Result {
	if g.over {
		return g.result
	}
	g.finish(EndForfeit)
	g.result.Winner = loser.opponent()
	g.result.Draw = false
	return g.result
}

// Over reports whether the game has ended.
func (g *Game) Over() bool { return g.over }

// Result returns the final count. It is meaningful only once Over is true.
func (g *Game) Result() Result { return g.result }

func (g *Game) finish(reason EndReason) {
	g.over = true
	g.result = g.pos.Settle(reason)
}

// countPosition records one more occurrence of the current position and returns
// its total. Debt is left out of the key because it only grows, so including it
// would stop a repeating line with a spread from ever matching.
func (g *Game) countPosition() uint8 {
	key := g.pos
	key.Debt = [2]int32{}
	g.seen[key]++
	return g.seen[key]
}
