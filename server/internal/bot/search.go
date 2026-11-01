package bot

import "github.com/tiennm99dev/oanquan/server/internal/rules"

// The search depths in plies. Depth is the one number to lower if a host turns
// out too slow.
const (
	mediumDepth = 4
	hardDepth   = 10
)

const (
	// winBonus puts every decided game above every evaluation. Evaluations stay
	// far below it: captures total at most 70, and debt grows by at most 5 per
	// turn in a game capped at 500 turns.
	winBonus int32 = 1_000_000
	// infinity bounds the search window, above winBonus plus any net difference.
	infinity int32 = 1 << 30
)

// search is fixed-depth negamax with alpha-beta pruning. It does not model the
// repetition, no-progress or turn limits, since the game loop applies them.
type search struct {
	player
	depth int
}

func (s *search) Choose(p rules.Position) rules.Move {
	var buf [10]rules.Move
	moves := legalMoves(&p, &buf)

	// Strong play otherwise repeats nearly the same game, because the first of the
	// tied best moves wins.
	s.rng.Shuffle(len(moves), func(i, j int) { moves[i], moves[j] = moves[j], moves[i] })

	best := moves[0]
	alpha := -infinity
	for _, m := range moves {
		if v := -valueAfter(&p, m, s.depth-1, -infinity, -alpha); v > alpha {
			best, alpha = m, v
		}
	}
	return best
}

// valueAfter plays m on a copy of p and returns the result for whoever moves next,
// searching depth more plies. A value outside the window is only a bound. The end
// checks run in the same order as rules.Game.Play.
func valueAfter(p *rules.Position, m rules.Move, depth int, alpha, beta int32) int32 {
	next := *p
	next.Apply(m, nil)
	if next.BothQuanCaptured() {
		return terminalValue(&next, rules.EndBothQuan)
	}
	if !next.BeginTurn(nil) {
		return terminalValue(&next, rules.EndNoSupply)
	}
	if depth == 0 {
		return evaluate(&next)
	}

	var buf [10]rules.Move
	for _, reply := range legalMoves(&next, &buf) {
		v := -valueAfter(&next, reply, depth-1, -beta, -alpha)
		if v >= beta {
			return beta
		}
		if v > alpha {
			alpha = v
		}
	}
	return alpha
}

// evaluate scores a game still in progress for the player to move. A debt counts
// twice because repaying it moves stones from one player to the other. Stones in
// quan squares count for neither side, and neither do stones in a row, which can
// still be captured.
func evaluate(p *rules.Position) int32 {
	me := p.ToMove
	opp := opponent(me)
	return int32(p.Captured[me]) - int32(p.Captured[opp]) - 2*p.Debt[me] + 2*p.Debt[opp]
}

// terminalValue scores a finished game for the player to move: a win or loss by
// the higher net, with the margin breaking ties among wins, and 0 for equal nets.
func terminalValue(p *rules.Position, reason rules.EndReason) int32 {
	r := p.Settle(reason)
	if r.Draw {
		return 0
	}
	me := p.ToMove
	margin := int32(r.Net[me] - r.Net[opponent(me)])
	if r.Winner == me {
		return winBonus + margin
	}
	return -winBonus + margin
}
