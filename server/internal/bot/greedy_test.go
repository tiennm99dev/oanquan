package bot

import (
	"testing"

	"github.com/tiennm99dev/oanquan/server/internal/rules"
)

// gainOf returns the points the player to move captures by playing m.
func gainOf(p rules.Position, m rules.Move) int16 {
	next := p
	next.Apply(m, nil)
	return next.Captured[p.ToMove] - p.Captured[p.ToMove]
}

func TestGreedyPicksTheBestCapture(t *testing.T) {
	cases := []struct {
		name string
		p    rules.Position
		want rules.Move
	}{
		{
			"chain through a quan beats a plain sow",
			board([12]uint8{1: 1, 4: 3, 6: 7, 7: 1}, bothQuan),
			rules.Move{Square: 1, Dir: rules.DirCCW},
		},
		{
			"seat B reads its own captures",
			rules.Position{Small: [12]uint8{0: 5, 7: 2, 9: 1}, HasQuan: bothQuan, Captured: [2]int16{30, 3}, ToMove: rules.SeatB},
			rules.Move{Square: 9, Dir: rules.DirCCW},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			// Every seed must agree, which also shows the choice is not a tie.
			for seed := range uint64(20) {
				if got := mustNew(t, Easy, seeded(seed)).Choose(c.p); got != c.want {
					t.Fatalf("seed %d chose %+v, want %+v", seed, got, c.want)
				}
			}
		})
	}
}

func TestGreedyMatchesTheLargestCaptureFromReachablePositions(t *testing.T) {
	s := mustNew(t, Easy, seeded(6))
	var buf [10]rules.Move
	for _, p := range randomPositions(5000, seeded(7)) {
		var best int16
		for _, m := range p.LegalMoves(&buf) {
			best = max(best, gainOf(p, m))
		}
		m := s.Choose(p)
		if got := gainOf(p, m); got != best {
			t.Fatalf("chose %+v for %d from %+v, want a capture of %d", m, got, p, best)
		}
	}
}

func TestGreedyBreaksTiesAtRandom(t *testing.T) {
	// Square 3 captures a quan square of 15 points in either direction.
	p := board([12]uint8{0: 5, 3: 1, 6: 5}, bothQuan)
	s := mustNew(t, Easy, seeded(8))
	const draws = 1000
	counts := map[rules.Move]int{}
	for range draws {
		counts[s.Choose(p)]++
	}
	for _, m := range []rules.Move{{Square: 3, Dir: rules.DirCCW}, {Square: 3, Dir: rules.DirCW}} {
		if counts[m] < draws/3 {
			t.Errorf("%+v was chosen %d times out of %d", m, counts[m], draws)
		}
	}

	// With no capture anywhere, all four moves tie.
	p = board([12]uint8{1: 1, 3: 1}, bothQuan)
	counts = map[rules.Move]int{}
	for range draws {
		counts[s.Choose(p)]++
	}
	var buf [10]rules.Move
	for _, m := range p.LegalMoves(&buf) {
		if gainOf(p, m) != 0 {
			t.Fatalf("%+v captures, so this board does not test a tie at zero", m)
		}
		if counts[m] < draws/6 {
			t.Errorf("%+v was chosen %d times out of %d", m, counts[m], draws)
		}
	}
}
