package bot

import (
	"testing"
	"time"

	"github.com/tiennm99dev/oanquan/server/internal/rules"
)

var allDifficulties = []Difficulty{Easy, Medium, Hard}

func TestNewRejectsAnUnknownDifficulty(t *testing.T) {
	for _, d := range []Difficulty{0, Hard + 1, -1} {
		if s, err := New(d, seeded(1)); err == nil {
			t.Errorf("New(%d) = %v, want an error", d, s)
		}
	}
}

func TestNewRejectsANilRandomSource(t *testing.T) {
	if s, err := New(Easy, nil); err == nil {
		t.Errorf("New with a nil rng = %v, want an error", s)
	}
}

func TestStrategiesReportTheirDifficulty(t *testing.T) {
	for _, d := range allDifficulties {
		if got := mustNew(t, d, seeded(1)).Difficulty(); got != d {
			t.Errorf("New(%v).Difficulty() = %v", d, got)
		}
	}
}

func TestDifficultyString(t *testing.T) {
	want := map[Difficulty]string{Easy: "easy", Medium: "medium", Hard: "hard", 0: "unknown"}
	for d, s := range want {
		if got := d.String(); got != s {
			t.Errorf("Difficulty(%d).String() = %q, want %q", d, got, s)
		}
	}
}

func TestThinkingDelayStaysInItsBounds(t *testing.T) {
	for _, d := range allDifficulties {
		s := mustNew(t, d, seeded(1))
		lowest, highest := time.Hour, time.Duration(0)
		for range 2000 {
			delay := s.ThinkingDelay()
			lowest, highest = min(lowest, delay), max(highest, delay)
		}
		if lowest < minThinkingDelay || highest >= maxThinkingDelay {
			t.Errorf("%v delays span %v to %v, want within [%v, %v)", d, lowest, highest, minThinkingDelay, maxThinkingDelay)
		}
		if highest-lowest < (maxThinkingDelay-minThinkingDelay)/2 {
			t.Errorf("%v delays span only %v to %v", d, lowest, highest)
		}
	}
}

func TestChooseReturnsALegalMoveFromReachablePositions(t *testing.T) {
	counts := map[Difficulty]int{Easy: 5000, Medium: 5000, Hard: 200}
	for _, d := range allDifficulties {
		t.Run(d.String(), func(t *testing.T) {
			s := mustNew(t, d, seeded(2))
			for _, p := range randomPositions(counts[d], seeded(3)) {
				requireLegal(t, p, s.Choose(p))
			}
		})
	}
}

func TestChooseLeavesTheCallersPositionAlone(t *testing.T) {
	for _, d := range allDifficulties {
		p := rules.Start(rules.SeatA)
		before := p
		mustNew(t, d, seeded(1)).Choose(p)
		if p != before {
			t.Errorf("%v changed the position to %+v", d, p)
		}
	}
}

func TestChoosePanicsWithNoLegalMove(t *testing.T) {
	for _, d := range allDifficulties {
		t.Run(d.String(), func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Error("Choose with an empty row did not panic")
				}
			}()
			mustNew(t, d, seeded(1)).Choose(board([12]uint8{7: 1}, bothQuan))
		})
	}
}

func TestSameSeedPlaysTheSameMoves(t *testing.T) {
	positions := randomPositions(200, seeded(4))
	for _, d := range []Difficulty{Easy, Medium} {
		a, b := mustNew(t, d, seeded(5)), mustNew(t, d, seeded(5))
		for _, p := range positions {
			if ma, mb := a.Choose(p), b.Choose(p); ma != mb {
				t.Fatalf("%v chose %+v and %+v from %+v", d, ma, mb, p)
			}
		}
	}
}

// The strength floors in percent, and enough seeded games to clear them clearly
// while the whole test stays under a minute.
func TestStrength(t *testing.T) {
	if testing.Short() {
		t.Skip("plays whole games at full depth")
	}
	cases := []struct {
		strong, weak Difficulty
		games        int
		floorPercent float64
	}{
		{Medium, Easy, 2000, 70},
		{Hard, Medium, 100, 60},
	}
	for _, c := range cases {
		t.Run(c.strong.String()+"-over-"+c.weak.String(), func(t *testing.T) {
			strong := mustNew(t, c.strong, seeded(11))
			weak := mustNew(t, c.weak, seeded(12))
			wins, draws := 0, 0
			for i := range c.games {
				// The strong side sits in seat A and moves first in every other game.
				g := rules.NewGame(rules.Seat(i % 2))
				seats := [2]Strategy{strong, weak}
				for !g.Over() {
					p := g.Position()
					if _, err := g.Play(seats[p.ToMove].Choose(p)); err != nil {
						t.Fatalf("game %d from %+v: %v", i, p, err)
					}
				}
				switch r := g.Result(); {
				case r.Draw:
					draws++
				case r.Winner == rules.SeatA:
					wins++
				}
			}
			score := (float64(wins) + float64(draws)/2) * 100 / float64(c.games)
			t.Logf("%v scored %.1f%% over %v: %d wins, %d draws, %d games",
				c.strong, score, c.weak, wins, draws, c.games)
			if score < c.floorPercent {
				t.Errorf("%v scored %.1f%% over %v, want at least %.0f%%", c.strong, score, c.weak, c.floorPercent)
			}
		})
	}
}
