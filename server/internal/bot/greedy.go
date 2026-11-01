package bot

import "github.com/tiennm99dev/oanquan/server/internal/rules"

// greedy takes the largest capture this turn and looks no further, picking
// uniformly at random among ties.
type greedy struct {
	player
}

func (g *greedy) Choose(p rules.Position) rules.Move {
	var buf [10]rules.Move
	moves := legalMoves(&p, &buf)

	mover := p.ToMove
	best := moves[0]
	bestGain := int16(-1)
	ties := 0
	for _, m := range moves {
		next := p
		next.Apply(m, nil)
		gain := next.Captured[mover] - p.Captured[mover]
		switch {
		case gain > bestGain:
			best, bestGain, ties = m, gain, 1
		case gain == bestGain:
			ties++
			// Keeping the n-th tie with chance 1/n leaves each one equally likely.
			if g.rng.IntN(ties) == 0 {
				best = m
			}
		}
	}
	return best
}
