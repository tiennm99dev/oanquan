// Package bot chooses moves for the computer opponent.
//
// The bot is a player like any other: it picks a move, and that move goes through
// the same rules.Game validation a human's would. Every turn it simulates runs
// through the rules package, so no rule exists here.
//
// Choose is pure apart from the injected random source. The pause that makes the
// bot feel human is a duration this package reports and the caller schedules, so
// tests never wait in real time.
package bot

import (
	"errors"
	"math/rand/v2"
	"time"

	"github.com/tiennm99dev/oanquan/server/internal/rules"
)

// Difficulty selects a strategy.
type Difficulty int

// The difficulties, labelled Dễ, Vừa and Khó in the game.
const (
	Easy Difficulty = iota + 1
	Medium
	Hard
)

func (d Difficulty) String() string {
	switch d {
	case Easy:
		return "easy"
	case Medium:
		return "medium"
	case Hard:
		return "hard"
	}
	return "unknown"
}

// Strategy picks moves for one bot. It uses the random source given to New
// without locking, so one strategy must not be used concurrently.
type Strategy interface {
	// Choose returns a legal move for the player to move in p. It panics when
	// there is none, which means the caller passed a finished game or skipped
	// BeginTurn, because a returned move would be rejected and hang a game that
	// has no clock.
	Choose(p rules.Position) rules.Move
	Difficulty() Difficulty
	// ThinkingDelay is how long the caller should wait before playing the chosen
	// move, on top of any animation time.
	ThinkingDelay() time.Duration
}

// The bounds of ThinkingDelay.
const (
	minThinkingDelay = 400 * time.Millisecond
	maxThinkingDelay = 800 * time.Millisecond
)

// New returns the strategy for d, drawing from rng.
//
// The rng is injected so a test can replay an identical game, and so two
// concurrent rooms never share a source.
func New(d Difficulty, rng *rand.Rand) (Strategy, error) {
	if rng == nil {
		return nil, errors.New("bot: nil rng")
	}
	base := player{difficulty: d, rng: rng}
	switch d {
	case Easy:
		return &greedy{player: base}, nil
	case Medium:
		return &search{player: base, depth: mediumDepth}, nil
	case Hard:
		return &search{player: base, depth: hardDepth}, nil
	}
	return nil, errors.New("bot: unknown difficulty")
}

// player holds what every strategy shares.
type player struct {
	difficulty Difficulty
	rng        *rand.Rand
}

func (b *player) Difficulty() Difficulty { return b.difficulty }

func (b *player) ThinkingDelay() time.Duration {
	return minThinkingDelay + time.Duration(b.rng.Int64N(int64(maxThinkingDelay-minThinkingDelay)))
}

// legalMoves returns the moves open to the player to move, or panics when there
// are none. The caller's buf keeps the result off the heap.
func legalMoves(p *rules.Position, buf *[10]rules.Move) []rules.Move {
	moves := p.LegalMoves(buf)
	if len(moves) == 0 {
		panic("bot: no legal move; the game is over or BeginTurn was skipped")
	}
	return moves
}

// opponent returns the other seat. Seats are the array indices 0 and 1.
func opponent(s rules.Seat) rules.Seat { return s ^ 1 }
