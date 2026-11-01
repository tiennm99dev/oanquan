package bot

import (
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/tiennm99dev/oanquan/server/internal/rules"
)

var bothQuan = [2]bool{true, true}

func seeded(seed uint64) *rand.Rand { return rand.New(rand.NewPCG(seed, 0x6f616e7175616e)) }

func mustNew(t testing.TB, d Difficulty, rng *rand.Rand) Strategy {
	t.Helper()
	s, err := New(d, rng)
	if err != nil {
		t.Fatalf("New(%v): %v", d, err)
	}
	return s
}

// randomPositions returns count positions, each with a move to play, from games of
// uniformly random moves.
func randomPositions(count int, rng *rand.Rand) []rules.Position {
	positions := make([]rules.Position, 0, count)
	for len(positions) < count {
		g := rules.NewGame(rules.Seat(rng.IntN(2)))
		for !g.Over() && len(positions) < count {
			positions = append(positions, g.Position())
			legal := g.Legal()
			if _, err := g.Play(legal[rng.IntN(len(legal))]); err != nil {
				panic(err)
			}
		}
	}
	return positions
}

// playedPositions returns count positions, each with a move to play, from games of
// a and b choosing every move.
func playedPositions(t testing.TB, count int, a, b Strategy, rng *rand.Rand) []rules.Position {
	t.Helper()
	positions := make([]rules.Position, 0, count)
	for len(positions) < count {
		g := rules.NewGame(rules.Seat(rng.IntN(2)))
		seats := [2]Strategy{a, b}
		for !g.Over() && len(positions) < count {
			p := g.Position()
			positions = append(positions, p)
			if _, err := g.Play(seats[p.ToMove].Choose(p)); err != nil {
				t.Fatalf("playing from %+v: %v", p, err)
			}
		}
	}
	return positions
}

func requireLegal(t *testing.T, p rules.Position, m rules.Move) {
	t.Helper()
	var buf [10]rules.Move
	if !slices.Contains(p.LegalMoves(&buf), m) {
		t.Fatalf("%+v is not legal in %+v", m, p)
	}
}

// board builds a position with seat A to move.
func board(small [12]uint8, quan [2]bool) rules.Position {
	return rules.Position{Small: small, HasQuan: quan, ToMove: rules.SeatA}
}
