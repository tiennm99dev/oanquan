package wire

import (
	"bytes"
	"flag"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	pb "github.com/tiennm99dev/oanquan/server/gen/oanquan/v1"
	"github.com/tiennm99dev/oanquan/server/internal/rules"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
)

// -update rewrites the committed cross-language fixtures. The JS suite decodes
// the same bytes, so regenerating them is the deliberate act of changing the
// wire contract, not a side effect of running the Go tests.
var update = flag.Bool("update", false, "rewrite the cross-language fixtures in proto/testdata")

const (
	fixtureDir = "../../../proto/testdata"
	goldenDir  = fixtureDir + "/golden"

	// fixtureProtocolVersion is only a value to encode. The version the server
	// actually speaks belongs to the WebSocket layer.
	fixtureProtocolVersion = 1

	// goldenClockStartMs is the fixed time a golden game with a clock starts at,
	// so that regenerating it produces the same bytes.
	goldenClockStartMs = 1756998000000
	goldenTurnLimit    = 30 * time.Second

	realGameSeed = 20261101
)

func marshal(t *testing.T, m proto.Message) []byte {
	t.Helper()
	raw, err := proto.MarshalOptions{Deterministic: true}.Marshal(m)
	if err != nil {
		t.Fatalf("marshal %T: %v", m, err)
	}
	return raw
}

// clientVariants covers every arm of ClientMessage.payload.
//
// The values are not minimal on purpose: Vietnamese text with diacritics, a large
// turn_seq and a real millisecond timestamp all exercise encodings a zero value
// would skip: UTF-8, varint width, and int64, which the JavaScript runtime
// surfaces as a bigint.
func clientVariants() map[string]*pb.ClientMessage {
	return map[string]*pb.ClientMessage{
		"client_hello": {Payload: &pb.ClientMessage_Hello{Hello: &pb.Hello{
			ProtocolVersion: fixtureProtocolVersion,
			ResumeToken:     "r-8f2c",
			Nickname:        "Người chơi ẩn danh",
		}}},
		"client_start_bot_game": {Payload: &pb.ClientMessage_StartBotGame{StartBotGame: &pb.StartBotGame{
			Difficulty: pb.Difficulty_DIFFICULTY_HARD,
		}}},
		"client_start_local_game": {Payload: &pb.ClientMessage_StartLocalGame{StartLocalGame: &pb.StartLocalGame{}}},
		"client_create_room":      {Payload: &pb.ClientMessage_CreateRoom{CreateRoom: &pb.CreateRoom{}}},
		"client_join_room": {Payload: &pb.ClientMessage_JoinRoom{JoinRoom: &pb.JoinRoom{
			RoomCode: "K7QX",
		}}},
		"client_play_move": {Payload: &pb.ClientMessage_PlayMove{PlayMove: &pb.PlayMove{
			Square:    9,
			Direction: pb.Direction_DIRECTION_CW,
			TurnSeq:   4242,
		}}},
		"client_ping": {Payload: &pb.ClientMessage_Ping{Ping: &pb.Ping{
			ClientTimeMs: 1756998000123,
		}}},
		"client_set_ready": {Payload: &pb.ClientMessage_SetReady{SetReady: &pb.SetReady{
			Ready: true,
		}}},
		"client_start_game": {Payload: &pb.ClientMessage_StartGame{StartGame: &pb.StartGame{}}},
		"client_leave_room": {Payload: &pb.ClientMessage_LeaveRoom{LeaveRoom: &pb.LeaveRoom{}}},
		"client_send_chat": {Payload: &pb.ClientMessage_SendChat{SendChat: &pb.SendChat{
			Text: "Chào bạn, ván này khó thật!",
		}}},
		"client_quick_match":        {Payload: &pb.ClientMessage_QuickMatch{QuickMatch: &pb.QuickMatch{}}},
		"client_cancel_quick_match": {Payload: &pb.ClientMessage_CancelQuickMatch{CancelQuickMatch: &pb.CancelQuickMatch{}}},
	}
}

// fixturePosition has a different value in every entry that could be swapped with
// another, including the zero squares that a packed field must not drop.
func fixturePosition() *pb.Position {
	return &pb.Position{
		Small:        []uint32{3, 1, 0, 0, 2, 0, 7, 4, 0, 1, 0, 6},
		HasQuan:      []bool{false, true},
		Captured:     []uint32{17, 15},
		Debt:         []uint32{0, 4},
		ToMove:       pb.Seat_SEAT_B,
		LegalSquares: []uint32{7, 9, 11},
	}
}

// serverVariants covers every arm of ServerMessage.payload. They are written out
// rather than built by the conversion code, so a conversion bug cannot move a
// fixture along with it. The golden games are what comes from the real engine.
func serverVariants() map[string]*pb.ServerMessage {
	return map[string]*pb.ServerMessage{
		"server_welcome": {Payload: &pb.ServerMessage_Welcome{Welcome: &pb.Welcome{
			SessionId:        "s-1a2b3c",
			ResumeToken:      "r-8f2c",
			ProtocolVersion:  fixtureProtocolVersion,
			AcceptedNickname: "Người chơi ẩn danh",
		}}},
		"server_game_started": {Payload: &pb.ServerMessage_GameStarted{GameStarted: &pb.GameStarted{
			Mode:           pb.GameMode_GAME_MODE_ONLINE,
			YourSeat:       pb.Seat_SEAT_A,
			Position:       fixturePosition(),
			TurnSeq:        3,
			DeadlineUnixMs: 1756998020000,
			TurnLimitMs:    30000,
			Players: []*pb.PlayerInfo{
				{Seat: pb.Seat_SEAT_A, Name: "Người chơi", IsMe: true, Connected: true},
				{Seat: pb.Seat_SEAT_B, Name: "Khách mời"},
			},
		}}},
		// Same-device mode: no seat of its own, no clock, one socket for both.
		"server_game_started_local": {Payload: &pb.ServerMessage_GameStarted{GameStarted: &pb.GameStarted{
			Mode:     pb.GameMode_GAME_MODE_LOCAL,
			Position: fixturePosition(),
			TurnSeq:  1,
			Players: []*pb.PlayerInfo{
				{Seat: pb.Seat_SEAT_A, Name: "Người chơi 1", IsMe: true, Connected: true},
				{Seat: pb.Seat_SEAT_B, Name: "Người chơi 2", IsMe: true, Connected: true},
			},
		}}},
		// One of each step kind, with both a captured quan stone and a borrow.
		"server_turn_played": {Payload: &pb.ServerMessage_TurnPlayed{TurnPlayed: &pb.TurnPlayed{
			Seat:      pb.Seat_SEAT_A,
			Square:    3,
			Direction: pb.Direction_DIRECTION_CCW,
			Auto:      true,
			Steps: []*pb.Step{
				{Kind: pb.StepKind_STEP_KIND_LIFT, Square: 3, Count: 1, AtMs: 0},
				{Kind: pb.StepKind_STEP_KIND_DROP, Square: 4, Count: 1, AtMs: 300},
				{Kind: pb.StepKind_STEP_KIND_CAPTURE, Square: 6, Count: 7, Quan: true, Seat: pb.Seat_SEAT_A, AtMs: 520},
				{Kind: pb.StepKind_STEP_KIND_CAPTURE, Square: 8, Count: 2, Seat: pb.Seat_SEAT_A, AtMs: 970},
				{Kind: pb.StepKind_STEP_KIND_SPREAD, Square: 7, Count: 1, Seat: pb.Seat_SEAT_B, AtMs: 1420},
				{Kind: pb.StepKind_STEP_KIND_SPREAD, Square: 8, Count: 1, Seat: pb.Seat_SEAT_B, Borrowed: 1, AtMs: 1510},
			},
			AnimationMs:    1600,
			Position:       fixturePosition(),
			TurnSeq:        4242,
			DeadlineUnixMs: 1756998040000,
		}}},
		"server_move_rejected": {Payload: &pb.ServerMessage_MoveRejected{MoveRejected: &pb.MoveRejected{
			Reason:  pb.RejectReason_REJECT_REASON_STALE_TURN,
			TurnSeq: 2,
		}}},
		// Asymmetric on purpose, with quan stones left over, so that swapping the
		// two seats or dropping uncounted cannot still decode to something plausible.
		"server_game_over": {Payload: &pb.ServerMessage_GameOver{GameOver: &pb.GameOver{
			Reason:    pb.GameEndReason_GAME_END_REASON_REPETITION,
			Winner:    pb.Seat_SEAT_B,
			A:         &pb.SeatResult{Captured: 11, Row: 6, Debt: 4, Net: 13},
			B:         &pb.SeatResult{Captured: 20, Row: 9, Net: 33},
			Uncounted: 24,
		}}},
		// A draw below 35-35: the winner stays unspecified.
		"server_game_over_draw": {Payload: &pb.ServerMessage_GameOver{GameOver: &pb.GameOver{
			Reason:    pb.GameEndReason_GAME_END_REASON_NO_PROGRESS,
			A:         &pb.SeatResult{Captured: 30, Net: 30},
			B:         &pb.SeatResult{Captured: 28, Row: 2, Net: 30},
			Uncounted: 10,
		}}},
		// A forfeit whose winner has the lower net, which is why the verdict travels.
		"server_game_over_forfeit": {Payload: &pb.ServerMessage_GameOver{GameOver: &pb.GameOver{
			Reason:    pb.GameEndReason_GAME_END_REASON_OPPONENT_LEFT,
			Winner:    pb.Seat_SEAT_B,
			A:         &pb.SeatResult{Captured: 40, Row: 1, Net: 41},
			B:         &pb.SeatResult{Captured: 5, Row: 4, Net: 9},
			Uncounted: 20,
		}}},
		"server_error": {Payload: &pb.ServerMessage_Error{Error: &pb.ServerError{
			Code:    "room_not_found",
			Message: "room_not_found",
		}}},
		"server_pong": {Payload: &pb.ServerMessage_Pong{Pong: &pb.Pong{
			ClientTimeMs: 1756998000123,
			ServerTimeMs: 1756998000456,
		}}},
		// An owner looking at a guest who is ready but away.
		"server_room_state": {Payload: &pb.ServerMessage_RoomState{RoomState: &pb.RoomState{
			RoomCode:   "K7QX",
			CanStart:   true,
			MaxPlayers: 2,
			MinPlayers: 2,
			GraceMs:    30000,
			// Set so the fixture proves the field crosses to the JS decoder.
			GameInProgress: true,
			Players: []*pb.PlayerSlot{
				{PlayerId: "p1", Name: "Người chơi", IsMe: true, IsOwner: true, Connected: true},
				{PlayerId: "p2", Name: "Khách mời", Ready: true},
			},
		}}},
		"server_chat_message": {Payload: &pb.ServerMessage_ChatMessage{ChatMessage: &pb.ChatMessage{
			FromMe:     false,
			PlayerId:   "p2",
			Author:     "Khách mời",
			Text:       "Ván này “khó” thật.",
			SentUnixMs: 1756998000123,
		}}},
		// Two sides of a conversation plus a line whose author has left, which is
		// the one combination that exercises the repeated field, both from_me
		// values, and the empty-author convention at once.
		"server_chat_history": {Payload: &pb.ServerMessage_ChatHistory{ChatHistory: &pb.ChatHistory{
			Messages: []*pb.ChatMessage{
				{FromMe: true, PlayerId: "p1", Author: "Người chơi", Text: "Bắt đầu nhé", SentUnixMs: 1756998000000},
				{FromMe: false, PlayerId: "p2", Author: "Khách mời", Text: "Sẵn sàng", SentUnixMs: 1756998000456},
				{FromMe: false, Author: "", Text: "Tôi phải đi", SentUnixMs: 1756998000789},
			},
		}}},
		"server_quick_match_status": {Payload: &pb.ServerMessage_QuickMatchStatus{QuickMatchStatus: &pb.QuickMatchStatus{
			Queued: true,
		}}},
	}
}

func allVariants() map[string]proto.Message {
	all := map[string]proto.Message{}
	for name, m := range clientVariants() {
		all[name] = m
	}
	for name, m := range serverVariants() {
		all[name] = m
	}
	return all
}

// TestVariantTablesCoverEveryOneofArm keeps the tables above honest: adding a
// message to either oneof without adding a case here fails the tests rather than
// shipping an untested arm. It reads which arm each sample actually set rather
// than a list of names, which would be updated in lockstep with the tables and so
// agree with them while both drift away from the schema.
func TestVariantTablesCoverEveryOneofArm(t *testing.T) {
	client := make([]proto.Message, 0, len(clientVariants()))
	for _, m := range clientVariants() {
		client = append(client, m)
	}
	server := make([]proto.Message, 0, len(serverVariants()))
	for _, m := range serverVariants() {
		server = append(server, m)
	}
	assertCoversOneof(t, "ClientMessage", client)
	assertCoversOneof(t, "ServerMessage", server)
}

func assertCoversOneof(t *testing.T, msg string, samples []proto.Message) {
	t.Helper()
	covered := map[protoreflect.Name]bool{}
	for _, s := range samples {
		m := s.ProtoReflect()
		set := m.WhichOneof(m.Descriptor().Oneofs().ByName("payload"))
		if set == nil {
			t.Errorf("%s sample %v sets no payload arm", msg, s)
			continue
		}
		covered[set.Name()] = true
	}
	fields := samples[0].ProtoReflect().Descriptor().Oneofs().ByName("payload").Fields()
	for i := range fields.Len() {
		if f := fields.Get(i).Name(); !covered[f] {
			t.Errorf("%s.payload arm %q is not in the variant table", msg, f)
		}
	}
}

// TestRoundTripEveryVariant checks that the case survives as well as the value:
// an empty arm such as CreateRoom encodes to a payload of zero bytes, so this is
// what proves the arm is distinguishable on the wire at all.
func TestRoundTripEveryVariant(t *testing.T) {
	for name, msg := range allVariants() {
		t.Run(name, func(t *testing.T) {
			got := msg.ProtoReflect().New().Interface()
			if err := proto.Unmarshal(marshal(t, msg), got); err != nil {
				t.Fatal(err)
			}
			if !proto.Equal(got, msg) {
				t.Fatalf("round trip changed the message:\n got %v\nwant %v", got, msg)
			}
			m := got.ProtoReflect()
			if m.WhichOneof(m.Descriptor().Oneofs().ByName("payload")) == nil {
				t.Fatal("payload case lost in round trip")
			}
		})
	}
}

// TestCrossLanguageFixtures requires the committed bytes to be exactly what the
// tables above marshal to, and every fixture to have a variant and the reverse.
// The JavaScript suite reads the same files, so both languages are checked against
// one artifact rather than against each other's assumptions.
func TestCrossLanguageFixtures(t *testing.T) {
	if *update {
		writeFlatFixtures(t)
	}
	want := allVariants()
	files, err := filepath.Glob(filepath.Join(fixtureDir, "*.bin"))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		name := strings.TrimSuffix(filepath.Base(f), ".bin")
		expect, ok := want[name]
		if !ok {
			t.Errorf("stale fixture %s has no matching variant", f)
			continue
		}
		delete(want, name)

		raw, err := os.ReadFile(f)
		if err != nil {
			t.Errorf("read %s: %v", f, err)
			continue
		}
		if !bytes.Equal(raw, marshal(t, expect)) {
			t.Errorf("%s differs from its variant; run: go test ./internal/wire -update", f)
		}
	}
	for name := range want {
		t.Errorf("no fixture for variant %q; run: go test ./internal/wire -update", name)
	}
}

func writeFlatFixtures(t *testing.T) {
	t.Helper()
	if err := os.MkdirAll(fixtureDir, 0o755); err != nil {
		t.Fatalf("create fixture dir: %v", err)
	}
	// Remove first, so a renamed variant leaves no orphan behind for the JS suite
	// to decode against a schema that no longer describes it.
	stale, err := filepath.Glob(filepath.Join(fixtureDir, "*.bin"))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range stale {
		if err := os.Remove(f); err != nil {
			t.Fatalf("remove %s: %v", f, err)
		}
	}
	for name, m := range allVariants() {
		if err := os.WriteFile(filepath.Join(fixtureDir, name+".bin"), marshal(t, m), 0o644); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
}

// borrowPosition is set up so that A's first move, 2 +1, takes the quan stone on
// square 6 and B's last two stones. B then holds only 2 captured and must borrow 3
// inside Play. Two moves later A takes the other quan stone and the game ends with
// a stone B sowed still in square 6, so the final count has an uncounted stone and
// a debt to repay.
func borrowPosition() rules.Position {
	p := rules.Position{
		HasQuan:  [2]bool{true, true},
		Captured: [2]int16{34, 2},
		ToMove:   rules.SeatA,
	}
	p.Small[0] = 5
	p.Small[2] = 2
	p.Small[6] = 5
	p.Small[8] = 2
	return p
}

// goldenBorrow plays borrowPosition out in same-device mode, with no clock.
func goldenBorrow(t *testing.T) []*pb.ServerMessage {
	t.Helper()
	g := rules.Resume(borrowPosition())
	frames := []*pb.ServerMessage{gameStartedFrame(GameStarted(
		pb.GameMode_GAME_MODE_LOCAL, pb.Seat_SEAT_UNSPECIFIED, g.Position(), g.Legal(), 1, time.Time{}, 0, goldenPlayers(pb.GameMode_GAME_MODE_LOCAL),
	))}
	seq := uint32(1)
	for _, m := range []rules.Move{
		{Square: 2, Dir: rules.DirCCW},
		{Square: 7, Dir: rules.DirCW},
		{Square: 3, Dir: rules.DirCW},
	} {
		seat := g.Position().ToMove
		tr, err := g.Play(m)
		if err != nil {
			t.Fatalf("play %+v from %+v: %v", m, g.Position(), err)
		}
		seq++
		frames = append(frames, turnPlayedFrame(TurnPlayed(seat, m, false, tr, g.Position(), g.Legal(), seq, time.Time{}, 1)))
	}
	if !g.Over() {
		t.Fatalf("scripted game did not end: %+v", g.Position())
	}
	return append(frames, gameOverFrame(GameOver(g.Result())))
}

// goldenRealGame plays a seeded random game from the setup position, as an online
// game with a running clock. Each move arrives a fixed time after the previous
// animation ended, and now and then the clock plays it.
func goldenRealGame(t *testing.T) []*pb.ServerMessage {
	t.Helper()
	const replyDelay = 1200 * time.Millisecond

	rng := rand.New(rand.NewPCG(realGameSeed, 0))
	g := rules.NewGame(rules.Seat(rng.IntN(2)))
	animEnd := time.UnixMilli(goldenClockStartMs)
	frames := []*pb.ServerMessage{gameStartedFrame(GameStarted(
		pb.GameMode_GAME_MODE_ONLINE, pb.Seat_SEAT_A, g.Position(), g.Legal(), 1, animEnd.Add(goldenTurnLimit), goldenTurnLimit, goldenPlayers(pb.GameMode_GAME_MODE_ONLINE),
	))}
	for seq := uint32(2); !g.Over(); seq++ {
		legal := g.Legal()
		seat := g.Position().ToMove
		m := legal[rng.IntN(len(legal))]
		auto := rng.IntN(10) == 0
		tr, err := g.Play(m)
		if err != nil {
			t.Fatalf("play %+v: %v", m, err)
		}
		_, totalMs := AnimationPlan(tr, 1)
		animEnd = animEnd.Add(replyDelay + time.Duration(totalMs)*time.Millisecond)
		var deadline time.Time
		if !g.Over() {
			deadline = animEnd.Add(goldenTurnLimit)
		}
		frames = append(frames, turnPlayedFrame(TurnPlayed(seat, m, auto, tr, g.Position(), g.Legal(), seq, deadline, 1)))
	}
	return append(frames, gameOverFrame(GameOver(g.Result())))
}

func goldenPlayers(mode pb.GameMode) []*pb.PlayerInfo {
	if mode == pb.GameMode_GAME_MODE_LOCAL {
		return []*pb.PlayerInfo{
			{Seat: pb.Seat_SEAT_A, Name: "Người chơi 1", IsMe: true, Connected: true},
			{Seat: pb.Seat_SEAT_B, Name: "Người chơi 2", IsMe: true, Connected: true},
		}
	}
	return []*pb.PlayerInfo{
		{Seat: pb.Seat_SEAT_A, Name: "Người chơi", IsMe: true, Connected: true},
		{Seat: pb.Seat_SEAT_B, Name: "Khách mời", Connected: true},
	}
}

func gameStartedFrame(m *pb.GameStarted) *pb.ServerMessage {
	return &pb.ServerMessage{Payload: &pb.ServerMessage_GameStarted{GameStarted: m}}
}

func turnPlayedFrame(m *pb.TurnPlayed) *pb.ServerMessage {
	return &pb.ServerMessage{Payload: &pb.ServerMessage_TurnPlayed{TurnPlayed: m}}
}

func gameOverFrame(m *pb.GameOver) *pb.ServerMessage {
	return &pb.ServerMessage{Payload: &pb.ServerMessage_GameOver{GameOver: m}}
}

func goldenScenarios(t *testing.T) map[string][]*pb.ServerMessage {
	t.Helper()
	return map[string][]*pb.ServerMessage{
		"real-game": goldenRealGame(t),
		"borrow":    goldenBorrow(t),
	}
}

func writeGolden(t *testing.T) {
	t.Helper()
	if err := os.RemoveAll(goldenDir); err != nil {
		t.Fatalf("clear %s: %v", goldenDir, err)
	}
	for name, frames := range goldenScenarios(t) {
		dir := filepath.Join(goldenDir, name)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("create %s: %v", dir, err)
		}
		for i, frame := range frames {
			path := filepath.Join(dir, fmt.Sprintf("%03d.bin", i))
			if err := os.WriteFile(path, marshal(t, frame), 0o644); err != nil {
				t.Fatalf("write %s: %v", path, err)
			}
		}
	}
}

// readGolden loads each scenario's committed frames in order.
func readGolden(t *testing.T) map[string][][]byte {
	t.Helper()
	dirs, err := os.ReadDir(goldenDir)
	if err != nil {
		t.Fatalf("read %s: %v; run: go test ./internal/wire -update", goldenDir, err)
	}
	scenarios := map[string][][]byte{}
	for _, dir := range dirs {
		files, err := filepath.Glob(filepath.Join(goldenDir, dir.Name(), "*.bin"))
		if err != nil {
			t.Fatal(err)
		}
		slices.Sort(files)
		for i, f := range files {
			if want := fmt.Sprintf("%03d.bin", i); filepath.Base(f) != want {
				t.Fatalf("frame %s out of sequence, want %s", f, want)
			}
			raw, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			scenarios[dir.Name()] = append(scenarios[dir.Name()], raw)
		}
	}
	return scenarios
}

// TestGoldenGamesMatchTheEngine requires the committed frames to be byte for byte
// what the engine produces now, so that regenerating them leaves no diff.
func TestGoldenGamesMatchTheEngine(t *testing.T) {
	if *update {
		writeGolden(t)
	}
	committed := readGolden(t)
	want := goldenScenarios(t)
	if len(committed) != len(want) {
		t.Errorf("%d committed scenarios, want %d", len(committed), len(want))
	}
	for name, frames := range want {
		got := committed[name]
		if len(got) != len(frames) {
			t.Errorf("%s has %d committed frames, want %d; run: go test ./internal/wire -update", name, len(got), len(frames))
			continue
		}
		for i, frame := range frames {
			if !bytes.Equal(got[i], marshal(t, frame)) {
				t.Errorf("%s frame %d differs from the engine; run: go test ./internal/wire -update", name, i)
			}
		}
	}
}

// goldenGame is a committed game decoded back from its bytes, as a client sees it.
type goldenGame struct {
	started *pb.GameStarted
	turns   []*pb.TurnPlayed
	over    *pb.GameOver
}

func decodeGolden(t *testing.T, name string, frames [][]byte) goldenGame {
	t.Helper()
	var game goldenGame
	for i, raw := range frames {
		var msg pb.ServerMessage
		if err := proto.Unmarshal(raw, &msg); err != nil {
			t.Fatalf("%s frame %d: %v", name, i, err)
		}
		switch payload := msg.GetPayload().(type) {
		case *pb.ServerMessage_GameStarted:
			if i != 0 {
				t.Fatalf("%s frame %d is a second GameStarted", name, i)
			}
			game.started = payload.GameStarted
		case *pb.ServerMessage_TurnPlayed:
			if i == 0 || i == len(frames)-1 {
				t.Fatalf("%s frame %d is a TurnPlayed outside the game", name, i)
			}
			game.turns = append(game.turns, payload.TurnPlayed)
		case *pb.ServerMessage_GameOver:
			if i != len(frames)-1 {
				t.Fatalf("%s frame %d is a GameOver before the last frame", name, i)
			}
			game.over = payload.GameOver
		default:
			t.Fatalf("%s frame %d has payload %T", name, i, payload)
		}
	}
	if game.started == nil || game.over == nil || len(game.turns) == 0 {
		t.Fatalf("%s is not a whole game: %d frames", name, len(frames))
	}
	return game
}

// TestGoldenGamesReplayToEverySnapshot does in Go what the JavaScript suite does
// with the same files.
func TestGoldenGamesReplayToEverySnapshot(t *testing.T) {
	for name, frames := range readGolden(t) {
		t.Run(name, func(t *testing.T) {
			game := decodeGolden(t, name, frames)
			position := game.started.GetPosition()
			seq := game.started.GetTurnSeq()
			for _, tp := range game.turns {
				position = checkReplay(t, position, tp)
				seq++
				if tp.GetTurnSeq() != seq {
					t.Errorf("turn_seq %d, want %d", tp.GetTurnSeq(), seq)
				}
				if tp.GetAnimationMs() > animationCapMs {
					t.Errorf("turn %d animates for %d ms", seq, tp.GetAnimationMs())
				}
				last := uint32(0)
				for _, s := range tp.GetSteps() {
					if s.GetAtMs() < last || s.GetAtMs() >= tp.GetAnimationMs() {
						t.Errorf("turn %d step at %d after %d, animation %d", seq, s.GetAtMs(), last, tp.GetAnimationMs())
					}
					last = s.GetAtMs()
				}
			}
			if len(position.GetLegalSquares()) != 0 {
				t.Errorf("legal squares %v after the end", position.GetLegalSquares())
			}
			if sum := game.over.GetA().GetNet() + game.over.GetB().GetNet() + game.over.GetUncounted(); sum != 70 {
				t.Errorf("final count totals %d: %v", sum, game.over)
			}
		})
	}
}

// TestGoldenGamesCoverTheContract requires the union of the scenarios to contain
// everything the client must replay, so no case goes unexercised by the JS suite.
func TestGoldenGamesCoverTheContract(t *testing.T) {
	kinds := map[pb.StepKind]bool{}
	var borrowed, tookQuan bool
	for name, frames := range readGolden(t) {
		for _, tp := range decodeGolden(t, name, frames).turns {
			for _, s := range tp.GetSteps() {
				kinds[s.GetKind()] = true
				borrowed = borrowed || s.GetBorrowed() == 1
				tookQuan = tookQuan || s.GetQuan()
			}
		}
	}
	for _, k := range []pb.StepKind{
		pb.StepKind_STEP_KIND_LIFT,
		pb.StepKind_STEP_KIND_DROP,
		pb.StepKind_STEP_KIND_CAPTURE,
		pb.StepKind_STEP_KIND_SPREAD,
	} {
		if !kinds[k] {
			t.Errorf("no golden game has a %v step", k)
		}
	}
	if !borrowed {
		t.Error("no golden game borrows")
	}
	if !tookQuan {
		t.Error("no golden game captures a quan stone")
	}
}

// The borrow scenario has to spread and borrow inside Play, then end by taking the
// second quan stone, with one stone left uncounted and the debt repaid.
func TestBorrowScenarioPlaysOutAsDesigned(t *testing.T) {
	frames := goldenBorrow(t)
	if len(frames) != 5 {
		t.Fatalf("%d frames, want 5", len(frames))
	}
	first := frames[1].GetTurnPlayed()
	if !slices.Equal(first.GetPosition().GetDebt(), []uint32{0, 3}) {
		t.Errorf("debt after the first move is %v", first.GetPosition().GetDebt())
	}
	if !slices.Equal(first.GetPosition().GetHasQuan(), []bool{true, false}) {
		t.Errorf("quan stones after the first move are %v", first.GetPosition().GetHasQuan())
	}
	want := &pb.GameOver{
		Reason:    pb.GameEndReason_GAME_END_REASON_BOTH_QUAN_CAPTURED,
		Winner:    pb.Seat_SEAT_A,
		A:         &pb.SeatResult{Captured: 63, Row: 1, Net: 67},
		B:         &pb.SeatResult{Captured: 1, Row: 4, Debt: 3, Net: 2},
		Uncounted: 1,
	}
	if got := frames[4].GetGameOver(); !proto.Equal(got, want) {
		t.Errorf("result %v, want %v", got, want)
	}
}
