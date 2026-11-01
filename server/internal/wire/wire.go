// Package wire converts between the rules engine and the generated protobuf
// messages. It holds every per-step animation duration, so no client needs a
// table of them. It lives apart from the room code because the cross-language
// fixtures need the rules and this conversion but not rooms.
package wire

import (
	"math"
	"time"

	pb "github.com/tiennm99dev/oanquan/server/gen/oanquan/v1"
	"github.com/tiennm99dev/oanquan/server/internal/rules"
)

// Every animation duration lives in this block, in milliseconds at scale 1.
const (
	liftMs    uint32 = 300
	dropMs    uint32 = 220
	captureMs uint32 = 450
	spreadMs  uint32 = 90 // per square, so a whole spread takes 450

	// animationCapMs bounds one turn's replay. A longer turn plays faster.
	animationCapMs uint32 = 15000
)

// squareCount is the size of the board, taken from the rules so it cannot drift.
const squareCount = len(rules.Position{}.Small)

// SeatMsg converts a seat for the wire.
func SeatMsg(s rules.Seat) pb.Seat {
	if s == rules.SeatB {
		return pb.Seat_SEAT_B
	}
	return pb.Seat_SEAT_A
}

// PositionMsg converts p. legal must be what the game currently allows, so it is
// empty once the game is over; a Position alone cannot say that the game has
// ended by repetition or a limit.
func PositionMsg(p rules.Position, legal []rules.Move) *pb.Position {
	small := make([]uint32, len(p.Small))
	for i, n := range p.Small {
		small[i] = uint32(n)
	}
	return &pb.Position{
		Small:        small,
		HasQuan:      []bool{p.HasQuan[0], p.HasQuan[1]},
		Captured:     []uint32{uint32(p.Captured[rules.SeatA]), uint32(p.Captured[rules.SeatB])},
		Debt:         []uint32{uint32(p.Debt[rules.SeatA]), uint32(p.Debt[rules.SeatB])},
		ToMove:       SeatMsg(p.ToMove),
		LegalSquares: legalSquares(legal),
	}
}

// legalSquares lists each square of legal once, ascending, because a legal square
// is open in both directions.
func legalSquares(legal []rules.Move) []uint32 {
	var present [squareCount]bool
	for _, m := range legal {
		present[m.Square] = true
	}
	var squares []uint32
	for sq, ok := range present {
		if ok {
			squares = append(squares, uint32(sq))
		}
	}
	return squares
}

// GameStarted builds the opening message for one recipient, which is also the
// snapshot on resume. yourSeat is SEAT_UNSPECIFIED in same-device mode. A zero
// deadline and a zero turnLimit mean no clock runs.
func GameStarted(
	mode pb.GameMode,
	yourSeat pb.Seat,
	p rules.Position,
	legal []rules.Move,
	seq uint32,
	deadline time.Time,
	turnLimit time.Duration,
	players []*pb.PlayerInfo,
) *pb.GameStarted {
	return &pb.GameStarted{
		Mode:           mode,
		YourSeat:       yourSeat,
		Position:       PositionMsg(p, legal),
		TurnSeq:        seq,
		DeadlineUnixMs: unixMs(deadline),
		TurnLimitMs:    uint32(turnLimit.Milliseconds()),
		Players:        players,
	}
}

// TurnPlayed builds the message for one accepted move. p and legal describe the
// game after the move, as Game.Position and Game.Legal return them. A zero
// deadline means no clock runs or the game is over.
func TurnPlayed(
	seat rules.Seat,
	m rules.Move,
	auto bool,
	tr rules.Trace,
	p rules.Position,
	legal []rules.Move,
	seq uint32,
	deadline time.Time,
	animScale float64,
) *pb.TurnPlayed {
	offsets, total := AnimationPlan(tr, animScale)
	steps := make([]*pb.Step, len(tr))
	for i, s := range tr {
		steps[i] = stepMsg(s, offsets[i])
	}
	return &pb.TurnPlayed{
		Seat:           SeatMsg(seat),
		Square:         uint32(m.Square),
		Direction:      directionMsg(m.Dir),
		Auto:           auto,
		Steps:          steps,
		AnimationMs:    total,
		Position:       PositionMsg(p, legal),
		TurnSeq:        seq,
		DeadlineUnixMs: unixMs(deadline),
	}
}

// AnimationPlan returns when each step of tr starts, as offsets from the start of
// the replay, and how long the whole replay lasts. A turn longer than the cap is
// compressed to fit it. scale then multiplies every offset and the total, so the
// steps, the deadline and the bot's wait stay consistent: production uses 1, and
// tests use a small value because the server waits out the animation whatever the
// client's motion setting. scale is clamped to 0 to 1, with NaN treated as 0, so
// no value can break the cap.
func AnimationPlan(tr rules.Trace, scale float64) (offsets []uint32, totalMs uint32) {
	if len(tr) == 0 {
		return nil, 0
	}
	if math.IsNaN(scale) {
		scale = 0
	}
	scale = min(max(scale, 0), 1)

	offsets = make([]uint32, len(tr))
	for i, s := range tr {
		offsets[i] = totalMs
		totalMs += stepMs(s.Kind)
	}
	if totalMs > animationCapMs {
		for i, at := range offsets {
			offsets[i] = uint32(uint64(at) * uint64(animationCapMs) / uint64(totalMs))
		}
		totalMs = animationCapMs
	}
	for i, at := range offsets {
		offsets[i] = uint32(float64(at) * scale)
	}
	return offsets, uint32(float64(totalMs) * scale)
}

// GameOver converts the final count. The winner comes from the result and is not
// recomputed from the nets, because a forfeit's winner can have the lower net.
func GameOver(r rules.Result) *pb.GameOver {
	msg := &pb.GameOver{
		Reason:    endReasonMsg(r.Reason),
		A:         seatResultMsg(r, rules.SeatA),
		B:         seatResultMsg(r, rules.SeatB),
		Uncounted: uint32(r.Uncounted),
	}
	if !r.Draw {
		msg.Winner = SeatMsg(r.Winner)
	}
	return msg
}

// MoveFromWire converts a PlayMove's square and direction, and reports false for a
// square off the board or a direction that is not one of the two. Whether the move
// is legal stays with the rules.
func MoveFromWire(square uint32, d pb.Direction) (rules.Move, bool) {
	if square >= uint32(squareCount) {
		return rules.Move{}, false
	}
	var dir rules.Dir
	switch d {
	case pb.Direction_DIRECTION_CCW:
		dir = rules.DirCCW
	case pb.Direction_DIRECTION_CW:
		dir = rules.DirCW
	default:
		return rules.Move{}, false
	}
	return rules.Move{Square: uint8(square), Dir: dir}, true
}

func stepMsg(s rules.Step, atMs uint32) *pb.Step {
	msg := &pb.Step{
		Kind:     stepKindMsg(s.Kind),
		Square:   uint32(s.Square),
		Count:    uint32(s.Count),
		Quan:     s.Quan,
		Borrowed: uint32(s.Borrowed),
		AtMs:     atMs,
	}
	// The rules leave Seat at its zero value on the other kinds, and on the wire
	// that value would read as a real seat.
	if s.Kind == rules.StepCapture || s.Kind == rules.StepSpread {
		msg.Seat = SeatMsg(s.Seat)
	}
	return msg
}

func stepMs(k rules.StepKind) uint32 {
	switch k {
	case rules.StepLift:
		return liftMs
	case rules.StepDrop:
		return dropMs
	case rules.StepCapture:
		return captureMs
	case rules.StepSpread:
		return spreadMs
	}
	return 0
}

func stepKindMsg(k rules.StepKind) pb.StepKind {
	switch k {
	case rules.StepLift:
		return pb.StepKind_STEP_KIND_LIFT
	case rules.StepDrop:
		return pb.StepKind_STEP_KIND_DROP
	case rules.StepCapture:
		return pb.StepKind_STEP_KIND_CAPTURE
	case rules.StepSpread:
		return pb.StepKind_STEP_KIND_SPREAD
	}
	return pb.StepKind_STEP_KIND_UNSPECIFIED
}

func directionMsg(d rules.Dir) pb.Direction {
	switch d {
	case rules.DirCCW:
		return pb.Direction_DIRECTION_CCW
	case rules.DirCW:
		return pb.Direction_DIRECTION_CW
	}
	return pb.Direction_DIRECTION_UNSPECIFIED
}

func endReasonMsg(r rules.EndReason) pb.GameEndReason {
	switch r {
	case rules.EndBothQuan:
		return pb.GameEndReason_GAME_END_REASON_BOTH_QUAN_CAPTURED
	case rules.EndNoSupply:
		return pb.GameEndReason_GAME_END_REASON_NO_SUPPLY
	case rules.EndRepetition:
		return pb.GameEndReason_GAME_END_REASON_REPETITION
	case rules.EndNoProgress:
		return pb.GameEndReason_GAME_END_REASON_NO_PROGRESS
	case rules.EndTurnLimit:
		return pb.GameEndReason_GAME_END_REASON_TURN_LIMIT
	case rules.EndForfeit:
		return pb.GameEndReason_GAME_END_REASON_OPPONENT_LEFT
	}
	return pb.GameEndReason_GAME_END_REASON_UNSPECIFIED
}

func seatResultMsg(r rules.Result, s rules.Seat) *pb.SeatResult {
	return &pb.SeatResult{
		Captured: uint32(r.Captured[s]),
		Row:      uint32(r.Row[s]),
		Debt:     uint32(r.Debt[s]),
		Net:      uint32(r.Net[s]),
	}
}

// unixMs maps the zero time to 0, which on the wire means no deadline.
func unixMs(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.UnixMilli()
}
