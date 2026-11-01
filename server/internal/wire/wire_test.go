package wire

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"
	"time"

	pb "github.com/tiennm99dev/oanquan/server/gen/oanquan/v1"
	"github.com/tiennm99dev/oanquan/server/internal/rules"
	"google.golang.org/protobuf/proto"
)

// replayStep applies one step with the plain arithmetic the JavaScript replay
// uses, with no rule decisions. Only the board and the stocks change, because
// to_move and legal_squares arrive in the snapshot.
func replayStep(t *testing.T, p *pb.Position, s *pb.Step) {
	t.Helper()
	switch s.GetKind() {
	case pb.StepKind_STEP_KIND_LIFT:
		p.Small[s.GetSquare()] = 0
	case pb.StepKind_STEP_KIND_DROP:
		p.Small[s.GetSquare()]++
	case pb.StepKind_STEP_KIND_CAPTURE:
		p.Small[s.GetSquare()] = 0
		taker := seatIndex(t, s.GetSeat())
		p.Captured[taker] += s.GetCount()
		if s.GetQuan() {
			p.HasQuan[s.GetSquare()/6] = false
			p.Captured[taker] += 10
		}
	case pb.StepKind_STEP_KIND_SPREAD:
		p.Small[s.GetSquare()]++
		spreader := seatIndex(t, s.GetSeat())
		p.Captured[spreader] -= 1 - s.GetBorrowed()
		p.Captured[1-spreader] -= s.GetBorrowed()
		p.Debt[spreader] += s.GetBorrowed()
	default:
		t.Fatalf("step has kind %v", s.GetKind())
	}
}

func seatIndex(t *testing.T, s pb.Seat) int {
	t.Helper()
	switch s {
	case pb.Seat_SEAT_A:
		return 0
	case pb.Seat_SEAT_B:
		return 1
	}
	t.Fatalf("step has seat %v", s)
	return 0
}

// checkReplay replays tp's steps over the snapshot before them and requires the
// result to match tp's own snapshot. It returns that snapshot for the next turn.
func checkReplay(t *testing.T, before *pb.Position, tp *pb.TurnPlayed) *pb.Position {
	t.Helper()
	p := proto.Clone(before).(*pb.Position)
	for _, s := range tp.GetSteps() {
		replayStep(t, p, s)
	}
	want := tp.GetPosition()
	if !slices.Equal(p.GetSmall(), want.GetSmall()) ||
		!slices.Equal(p.GetHasQuan(), want.GetHasQuan()) ||
		!slices.Equal(p.GetCaptured(), want.GetCaptured()) ||
		!slices.Equal(p.GetDebt(), want.GetDebt()) {
		t.Fatalf("turn %d replays to %v, want %v", tp.GetTurnSeq(), p, want)
	}
	return want
}

// randomGame plays a seeded random game to its end, handing each turn to visit.
func randomGame(t *testing.T, seed uint64, visit func(before *pb.Position, tr rules.Trace, tp *pb.TurnPlayed)) *rules.Game {
	t.Helper()
	rng := rand.New(rand.NewPCG(seed, 1))
	g := rules.NewGame(rules.Seat(rng.IntN(2)))
	before := PositionMsg(g.Position(), g.Legal())
	for seq := uint32(1); !g.Over(); seq++ {
		legal := g.Legal()
		seat := g.Position().ToMove
		m := legal[rng.IntN(len(legal))]
		tr, err := g.Play(m)
		if err != nil {
			t.Fatalf("seed %d: play %+v: %v", seed, m, err)
		}
		tp := TurnPlayed(seat, m, false, tr, g.Position(), g.Legal(), seq, time.Time{}, 1)
		visit(before, tr, tp)
		before = tp.GetPosition()
	}
	return g
}

func TestPositionMsgCarriesTheWholeBoard(t *testing.T) {
	p := rules.Position{
		Small:    [12]uint8{3, 1, 0, 0, 2, 0, 0, 4, 0, 0, 0, 1},
		HasQuan:  [2]bool{false, true},
		Captured: [2]int16{7, 42},
		Debt:     [2]int32{5, 2},
		ToMove:   rules.SeatB,
	}
	got := PositionMsg(p, []rules.Move{
		{Square: 7, Dir: rules.DirCCW}, {Square: 7, Dir: rules.DirCW},
		{Square: 11, Dir: rules.DirCCW}, {Square: 11, Dir: rules.DirCW},
	})
	want := &pb.Position{
		Small:        []uint32{3, 1, 0, 0, 2, 0, 0, 4, 0, 0, 0, 1},
		HasQuan:      []bool{false, true},
		Captured:     []uint32{7, 42},
		Debt:         []uint32{5, 2},
		ToMove:       pb.Seat_SEAT_B,
		LegalSquares: []uint32{7, 11},
	}
	if !proto.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestPositionMsgHasNoLegalSquaresOnceTheGameIsOver(t *testing.T) {
	g := rules.NewGame(rules.SeatA)
	g.Forfeit(rules.SeatA)
	got := PositionMsg(g.Position(), g.Legal())
	if len(got.GetLegalSquares()) != 0 {
		t.Fatalf("legal squares %v after the end", got.GetLegalSquares())
	}
	if len(got.GetSmall()) != 12 {
		t.Fatalf("small has %d entries", len(got.GetSmall()))
	}
}

func TestGameStarted(t *testing.T) {
	g := rules.NewGame(rules.SeatB)
	players := []*pb.PlayerInfo{
		{Seat: pb.Seat_SEAT_A, Name: "Người chơi", IsMe: true, Connected: true},
		{Seat: pb.Seat_SEAT_B, Name: "Khách mời"},
	}
	deadline := time.UnixMilli(1756998020000)

	got := GameStarted(pb.GameMode_GAME_MODE_ONLINE, SeatMsg(rules.SeatA), g.Position(), g.Legal(), 1, deadline, 30*time.Second, players)
	want := &pb.GameStarted{
		Mode:           pb.GameMode_GAME_MODE_ONLINE,
		YourSeat:       pb.Seat_SEAT_A,
		Position:       PositionMsg(g.Position(), g.Legal()),
		TurnSeq:        1,
		DeadlineUnixMs: 1756998020000,
		TurnLimitMs:    30000,
		Players:        players,
	}
	if !proto.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	if !slices.Equal(got.GetPosition().GetLegalSquares(), []uint32{7, 8, 9, 10, 11}) {
		t.Fatalf("legal squares %v", got.GetPosition().GetLegalSquares())
	}
}

func TestGameStartedWithoutAClockSendsZeros(t *testing.T) {
	g := rules.NewGame(rules.SeatA)
	got := GameStarted(pb.GameMode_GAME_MODE_LOCAL, pb.Seat_SEAT_UNSPECIFIED, g.Position(), g.Legal(), 1, time.Time{}, 0, nil)
	if got.GetDeadlineUnixMs() != 0 || got.GetTurnLimitMs() != 0 {
		t.Fatalf("deadline %d, limit %d, want zeros", got.GetDeadlineUnixMs(), got.GetTurnLimitMs())
	}
	if got.GetYourSeat() != pb.Seat_SEAT_UNSPECIFIED {
		t.Fatalf("your_seat %v", got.GetYourSeat())
	}
}

// The opening move 1 +1: it sows to square 6, relays from square 7 round to square
// 0, and then captures the 6 stones on square 2 across the gap on square 1.
func TestTurnPlayedBuildsStepsFromTheTrace(t *testing.T) {
	g := rules.NewGame(rules.SeatA)
	m := rules.Move{Square: 1, Dir: rules.DirCCW}
	tr, err := g.Play(m)
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.UnixMilli(1756998040000)
	got := TurnPlayed(rules.SeatA, m, true, tr, g.Position(), g.Legal(), 2, deadline, 1)

	want := &pb.TurnPlayed{
		Seat:      pb.Seat_SEAT_A,
		Square:    1,
		Direction: pb.Direction_DIRECTION_CCW,
		Auto:      true,
		Steps: []*pb.Step{
			{Kind: pb.StepKind_STEP_KIND_LIFT, Square: 1, Count: 5, AtMs: 0},
			{Kind: pb.StepKind_STEP_KIND_DROP, Square: 2, Count: 1, AtMs: 300},
			{Kind: pb.StepKind_STEP_KIND_DROP, Square: 3, Count: 1, AtMs: 520},
			{Kind: pb.StepKind_STEP_KIND_DROP, Square: 4, Count: 1, AtMs: 740},
			{Kind: pb.StepKind_STEP_KIND_DROP, Square: 5, Count: 1, AtMs: 960},
			{Kind: pb.StepKind_STEP_KIND_DROP, Square: 6, Count: 1, AtMs: 1180},
			{Kind: pb.StepKind_STEP_KIND_LIFT, Square: 7, Count: 5, AtMs: 1400},
			{Kind: pb.StepKind_STEP_KIND_DROP, Square: 8, Count: 1, AtMs: 1700},
			{Kind: pb.StepKind_STEP_KIND_DROP, Square: 9, Count: 1, AtMs: 1920},
			{Kind: pb.StepKind_STEP_KIND_DROP, Square: 10, Count: 1, AtMs: 2140},
			{Kind: pb.StepKind_STEP_KIND_DROP, Square: 11, Count: 1, AtMs: 2360},
			{Kind: pb.StepKind_STEP_KIND_DROP, Square: 0, Count: 1, AtMs: 2580},
			{Kind: pb.StepKind_STEP_KIND_CAPTURE, Square: 2, Count: 6, Seat: pb.Seat_SEAT_A, AtMs: 2800},
		},
		AnimationMs:    3250,
		Position:       PositionMsg(g.Position(), g.Legal()),
		TurnSeq:        2,
		DeadlineUnixMs: 1756998040000,
	}
	if !proto.Equal(got, want) {
		t.Fatalf("got %v\nwant %v", got, want)
	}
	if !slices.Equal(got.GetPosition().GetSmall(), []uint32{1, 0, 0, 6, 6, 6, 1, 0, 6, 6, 6, 6}) {
		t.Fatalf("board %v", got.GetPosition().GetSmall())
	}
}

func TestTurnPlayedWithoutADeadlineSendsZero(t *testing.T) {
	g := rules.NewGame(rules.SeatA)
	m := rules.Move{Square: 5, Dir: rules.DirCW}
	tr, err := g.Play(m)
	if err != nil {
		t.Fatal(err)
	}
	got := TurnPlayed(rules.SeatA, m, false, tr, g.Position(), g.Legal(), 2, time.Time{}, 1)
	if got.GetDeadlineUnixMs() != 0 {
		t.Fatalf("deadline %d", got.GetDeadlineUnixMs())
	}
	if got.GetDirection() != pb.Direction_DIRECTION_CW {
		t.Fatalf("direction %v", got.GetDirection())
	}
}

// A debtor's row-empty spread uses their own 2 stones and then borrows 3.
func TestSpreadBecomesFiveStepsWithBorrowedOnTheShortfall(t *testing.T) {
	g := rules.Resume(borrowPosition())
	m := rules.Move{Square: 2, Dir: rules.DirCCW}
	tr, err := g.Play(m)
	if err != nil {
		t.Fatal(err)
	}
	got := TurnPlayed(rules.SeatA, m, false, tr, g.Position(), g.Legal(), 2, time.Time{}, 1)

	var spread []*pb.Step
	for _, s := range got.GetSteps() {
		if s.GetKind() == pb.StepKind_STEP_KIND_SPREAD {
			spread = append(spread, s)
		}
	}
	if len(spread) != 5 {
		t.Fatalf("%d spread steps, want 5", len(spread))
	}
	wantBorrowed := []uint32{0, 0, 1, 1, 1}
	for i, s := range spread {
		if s.GetSquare() != uint32(7+i) || s.GetCount() != 1 || s.GetSeat() != pb.Seat_SEAT_B || s.GetBorrowed() != wantBorrowed[i] {
			t.Errorf("spread step %d is %v", i, s)
		}
		if i > 0 && s.GetAtMs()-spread[i-1].GetAtMs() != spreadMs {
			t.Errorf("spread step %d at %d after %d", i, s.GetAtMs(), spread[i-1].GetAtMs())
		}
	}
	if got.GetAnimationMs()-spread[0].GetAtMs() != 5*spreadMs {
		t.Errorf("spread takes %d ms", got.GetAnimationMs()-spread[0].GetAtMs())
	}
	if !slices.Equal(got.GetPosition().GetDebt(), []uint32{0, 3}) {
		t.Errorf("debt %v", got.GetPosition().GetDebt())
	}
}

func TestStepsLeaveSeatUnspecifiedOnLiftAndDrop(t *testing.T) {
	// Seat B lifts and drops here; a seat on those steps would read as SEAT_A,
	// the rules' zero value.
	g := rules.NewGame(rules.SeatB)
	m := rules.Move{Square: 11, Dir: rules.DirCCW}
	tr, err := g.Play(m)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range TurnPlayed(rules.SeatB, m, false, tr, g.Position(), g.Legal(), 2, time.Time{}, 1).GetSteps() {
		kind := s.GetKind()
		if (kind == pb.StepKind_STEP_KIND_LIFT || kind == pb.StepKind_STEP_KIND_DROP) && s.GetSeat() != pb.Seat_SEAT_UNSPECIFIED {
			t.Errorf("%v carries seat %v", kind, s.GetSeat())
		}
	}
}

func TestGameOverCountsQuanStonesOnTheBoardAsUncounted(t *testing.T) {
	p := rules.Position{HasQuan: [2]bool{true, false}, Captured: [2]int16{33, 22}}
	p.Small[6] = 5
	got := GameOver(p.Settle(rules.EndRepetition))
	want := &pb.GameOver{
		Reason:    pb.GameEndReason_GAME_END_REASON_REPETITION,
		Winner:    pb.Seat_SEAT_A,
		A:         &pb.SeatResult{Captured: 33, Net: 33},
		B:         &pb.SeatResult{Captured: 22, Net: 22},
		Uncounted: 15,
	}
	if !proto.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	if got.GetA().GetNet()+got.GetB().GetNet()+got.GetUncounted() != 70 {
		t.Fatalf("total is not 70: %v", got)
	}
}

func TestGameOverDrawHasNoWinner(t *testing.T) {
	p := rules.Position{HasQuan: [2]bool{true, false}, Captured: [2]int16{30, 30}}
	got := GameOver(p.Settle(rules.EndNoProgress))
	if got.GetWinner() != pb.Seat_SEAT_UNSPECIFIED {
		t.Fatalf("winner %v in a 30-30 draw", got.GetWinner())
	}
	if got.GetUncounted() != 10 {
		t.Fatalf("uncounted %d", got.GetUncounted())
	}
}

func TestGameOverCarriesWhatEachSeatActuallyPays(t *testing.T) {
	p := rules.Position{
		HasQuan:  [2]bool{true, true},
		Captured: [2]int16{20, 20},
		Debt:     [2]int32{7, 4},
	}
	p.Small[1], p.Small[7] = 5, 5
	got := GameOver(p.Settle(rules.EndTurnLimit))
	want := &pb.GameOver{
		Reason:    pb.GameEndReason_GAME_END_REASON_TURN_LIMIT,
		Winner:    pb.Seat_SEAT_B,
		A:         &pb.SeatResult{Captured: 20, Row: 5, Debt: 3, Net: 22},
		B:         &pb.SeatResult{Captured: 20, Row: 5, Net: 28},
		Uncounted: 20,
	}
	if !proto.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

// Leaving loses whatever the count says, so the winner here has the lower net.
func TestGameOverForfeitKeepsTheStayersWin(t *testing.T) {
	p := rules.Position{
		HasQuan:  [2]bool{true, true},
		Captured: [2]int16{40, 5},
		ToMove:   rules.SeatB,
	}
	p.Small[1], p.Small[8] = 1, 4
	got := GameOver(rules.Resume(p).Forfeit(rules.SeatA))
	want := &pb.GameOver{
		Reason:    pb.GameEndReason_GAME_END_REASON_OPPONENT_LEFT,
		Winner:    pb.Seat_SEAT_B,
		A:         &pb.SeatResult{Captured: 40, Row: 1, Net: 41},
		B:         &pb.SeatResult{Captured: 5, Row: 4, Net: 9},
		Uncounted: 20,
	}
	if !proto.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestEveryEndReasonHasItsOwnWireValue(t *testing.T) {
	want := map[rules.EndReason]pb.GameEndReason{
		rules.EndBothQuan:   pb.GameEndReason_GAME_END_REASON_BOTH_QUAN_CAPTURED,
		rules.EndNoSupply:   pb.GameEndReason_GAME_END_REASON_NO_SUPPLY,
		rules.EndRepetition: pb.GameEndReason_GAME_END_REASON_REPETITION,
		rules.EndNoProgress: pb.GameEndReason_GAME_END_REASON_NO_PROGRESS,
		rules.EndTurnLimit:  pb.GameEndReason_GAME_END_REASON_TURN_LIMIT,
		rules.EndForfeit:    pb.GameEndReason_GAME_END_REASON_OPPONENT_LEFT,
	}
	// Every named value on the wire except UNSPECIFIED has one source.
	if len(want) != len(pb.GameEndReason_name)-1 {
		t.Fatalf("%d reasons mapped, %d on the wire", len(want), len(pb.GameEndReason_name)-1)
	}
	for reason, wire := range want {
		if got := GameOver(rules.Result{Reason: reason}).GetReason(); got != wire {
			t.Errorf("reason %d maps to %v, want %v", reason, got, wire)
		}
	}
}

func TestMoveFromWire(t *testing.T) {
	cases := []struct {
		name   string
		square uint32
		dir    pb.Direction
		want   rules.Move
		ok     bool
	}{
		{"lowest square", 0, pb.Direction_DIRECTION_CCW, rules.Move{Square: 0, Dir: rules.DirCCW}, true},
		{"highest square", 11, pb.Direction_DIRECTION_CW, rules.Move{Square: 11, Dir: rules.DirCW}, true},
		{"just off the board", 12, pb.Direction_DIRECTION_CCW, rules.Move{}, false},
		{"would wrap to square 1 as a uint8", 257, pb.Direction_DIRECTION_CCW, rules.Move{}, false},
		{"largest value", math.MaxUint32, pb.Direction_DIRECTION_CW, rules.Move{}, false},
		{"unspecified direction", 3, pb.Direction_DIRECTION_UNSPECIFIED, rules.Move{}, false},
		{"unknown direction", 3, pb.Direction(99), rules.Move{}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, ok := MoveFromWire(c.square, c.dir)
			if ok != c.ok || got != c.want {
				t.Fatalf("got %+v, %v; want %+v, %v", got, ok, c.want, c.ok)
			}
		})
	}
}

func TestAnimationPlanUsesTheDurationOfEachKind(t *testing.T) {
	tr := rules.Trace{
		{Kind: rules.StepLift},
		{Kind: rules.StepDrop},
		{Kind: rules.StepCapture},
		{Kind: rules.StepSpread},
		{Kind: rules.StepSpread},
	}
	offsets, total := AnimationPlan(tr, 1)
	if want := []uint32{0, 300, 520, 970, 1060}; !slices.Equal(offsets, want) {
		t.Fatalf("offsets %v, want %v", offsets, want)
	}
	if total != 1150 {
		t.Fatalf("total %d", total)
	}
}

func TestAnimationPlanOfNothingIsEmpty(t *testing.T) {
	offsets, total := AnimationPlan(nil, 1)
	if len(offsets) != 0 || total != 0 {
		t.Fatalf("offsets %v, total %d", offsets, total)
	}
}

// longestTrace finds the longest trace in a set of seeded random games.
func longestTrace(t *testing.T) rules.Trace {
	t.Helper()
	var longest rules.Trace
	for seed := range uint64(2000) {
		randomGame(t, seed, func(_ *pb.Position, tr rules.Trace, _ *pb.TurnPlayed) {
			if len(tr) > len(longest) {
				longest = tr
			}
		})
	}
	return longest
}

func TestAnimationPlanHoldsTheCapOnTheLongestSimulatedTrace(t *testing.T) {
	tr := longestTrace(t)
	var uncapped uint32
	for _, s := range tr {
		uncapped += stepMs(s.Kind)
	}
	if uncapped <= animationCapMs {
		t.Fatalf("longest trace takes only %d ms, so the cap was not tested", uncapped)
	}

	offsets, total := AnimationPlan(tr, 1)
	if total != animationCapMs {
		t.Fatalf("total %d, want the cap %d", total, animationCapMs)
	}
	if len(offsets) != len(tr) {
		t.Fatalf("%d offsets for %d steps", len(offsets), len(tr))
	}
	for i := 1; i < len(offsets); i++ {
		if offsets[i] <= offsets[i-1] {
			t.Fatalf("offset %d is %d after %d", i, offsets[i], offsets[i-1])
		}
	}
	if last := offsets[len(offsets)-1]; last >= total {
		t.Fatalf("last offset %d reaches the total %d", last, total)
	}
}

func TestAnimationPlanScaleMultipliesOffsetsAndTotal(t *testing.T) {
	long := longestTrace(t)
	short := long[:3]
	for name, tr := range map[string]rules.Trace{"under the cap": short, "over the cap": long} {
		t.Run(name, func(t *testing.T) {
			base, baseTotal := AnimationPlan(tr, 1)
			offsets, total := AnimationPlan(tr, 0.25)
			if want := uint32(float64(baseTotal) * 0.25); total != want {
				t.Errorf("total %d, want %d", total, want)
			}
			for i := range base {
				if want := uint32(float64(base[i]) * 0.25); offsets[i] != want {
					t.Errorf("offset %d is %d, want %d", i, offsets[i], want)
				}
				if i > 0 && offsets[i] < offsets[i-1] {
					t.Errorf("offset %d falls from %d to %d", i, offsets[i-1], offsets[i])
				}
			}
		})
	}
}

func TestAnimationPlanScaleReachesTheMessage(t *testing.T) {
	g := rules.NewGame(rules.SeatA)
	m := rules.Move{Square: 1, Dir: rules.DirCCW}
	tr, err := g.Play(m)
	if err != nil {
		t.Fatal(err)
	}
	got := TurnPlayed(rules.SeatA, m, false, tr, g.Position(), g.Legal(), 2, time.Time{}, 0.5)
	if got.GetAnimationMs() != 3250/2 {
		t.Errorf("animation %d", got.GetAnimationMs())
	}
	if at := got.GetSteps()[1].GetAtMs(); at != 150 {
		t.Errorf("second step at %d, want 150", at)
	}
}

func TestAnimationPlanClampsScale(t *testing.T) {
	tr := rules.Trace{{Kind: rules.StepLift}, {Kind: rules.StepDrop}}
	for name, c := range map[string]struct {
		scale float64
		total uint32
	}{
		"zero":     {0, 0},
		"negative": {-1, 0},
		"nan":      {math.NaN(), 0},
		"above 1":  {2, 520},
	} {
		t.Run(name, func(t *testing.T) {
			if _, total := AnimationPlan(tr, c.scale); total != c.total {
				t.Fatalf("total %d, want %d", total, c.total)
			}
		})
	}
}

// Replaying every turn of many games lands on each turn's own snapshot, which is
// what the JavaScript replay has to do with the same steps.
func TestReplayingStepsLandsOnThePosition(t *testing.T) {
	for seed := range uint64(500) {
		randomGame(t, seed, func(before *pb.Position, _ rules.Trace, tp *pb.TurnPlayed) {
			checkReplay(t, before, tp)
		})
	}
}

func TestFinalCountAlwaysTotalsSeventy(t *testing.T) {
	for seed := range uint64(500) {
		g := randomGame(t, seed, func(*pb.Position, rules.Trace, *pb.TurnPlayed) {})
		got := GameOver(g.Result())
		if sum := got.GetA().GetNet() + got.GetB().GetNet() + got.GetUncounted(); sum != 70 {
			t.Fatalf("seed %d: total %d: %v", seed, sum, got)
		}
	}
}
