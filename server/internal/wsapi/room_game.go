package wsapi

import (
	"errors"
	"log/slog"
	"math/rand/v2"
	"runtime/debug"
	"time"

	pb "github.com/tiennm99dev/oanquan/server/gen/oanquan/v1"
	"github.com/tiennm99dev/oanquan/server/internal/bot"
	"github.com/tiennm99dev/oanquan/server/internal/rules"
	"github.com/tiennm99dev/oanquan/server/internal/wire"
)

// Everything that touches a running game: starting one, applying a move, the
// clock, the bot, and reporting the result.

// The names a same-device room shows for its two sides. One person's nickname
// would be wrong for at least one of them.
const (
	botNickname    = "Máy"
	localNicknameA = "Người chơi 1"
	localNicknameB = "Người chơi 2"
)

// botSeat is the side the bot plays. The human sits in seats[0].
const botSeat = rules.SeatB

// handleStartBot seats a bot opposite the player and begins immediately.
func (r *room) handleStartBot(m startBotInput) {
	strategy, err := r.hub.newStrategy(m.difficulty, rand.New(rand.NewPCG(rand.Uint64(), rand.Uint64())))
	if err != nil {
		slog.Error("could not build bot", "room", r.code, "err", err)
		m.sess.send(errorMsg(codeRoomStartFailed))
		r.cancel()
		return
	}

	r.strategy = strategy
	s := r.takeSeat(int(rules.SeatA), m.sess.nickname(), m.sess)
	r.seats[botSeat] = &seat{id: botPlayerID, nickname: botNickname}
	r.owner = s.id
	r.startSolo(s)
}

// handleStartLocal seats the one connection that plays both sides and begins
// immediately. The second seat stays empty.
func (r *room) handleStartLocal(m startLocalInput) {
	s := r.takeSeat(int(rules.SeatA), m.sess.nickname(), m.sess)
	r.owner = s.id
	r.startSolo(s)
}

// startSolo begins a solo room's only game. A connection that died before it was
// seated ends the room now, the same way a failed start does: there is no lobby
// to fall back to and nobody else who could use the room.
func (r *room) startSolo(s *seat) {
	if s.sess.ctx.Err() != nil {
		r.cancel()
		return
	}
	r.beginGame()
}

// beginGame builds the game and tells the seats it is on.
//
// Who moves first is never who created the room: a new room draws it at random
// and an online room's later games alternate, so the same person is not favourite
// in every game of a series.
func (r *room) beginGame() {
	first := r.nextFirst
	r.nextFirst = rules.SeatB
	if first == rules.SeatB {
		r.nextFirst = rules.SeatA
	}
	r.game = r.hub.newGame(first)

	now := time.Now()
	r.animEnd = now
	r.deadline = time.Time{}
	if r.mode == roomModePvP {
		r.deadline = now.Add(r.turnLimit)
	}
	// Never restarts at 1. A rematch reuses the same connections, so a move still
	// in flight from the previous game would otherwise be able to match a turn in
	// this one and be applied to it.
	r.turnSeq++
	// Every game is agreed on its own. The readiness that started this one is
	// spent, so the lobby they come back to asks again.
	for _, s := range r.seats {
		if s != nil {
			s.ready = false
			s.resultReplay = nil
		}
	}

	metrics.gamesStarted.Add(r.mode, 1)
	r.hub.gameStarted()
	r.liveCounted.Store(true)

	for s := range r.connected() {
		r.sendGameStarted(s)
	}
	r.maybeScheduleBot()
}

// sendGameStarted renders the position for one connected seat. It is the opening
// of a game and also the snapshot on resume: your_seat and is_me are
// per-recipient, which is why this is built per seat rather than broadcast.
func (r *room) sendGameStarted(s *seat) {
	s.sess.send(r.gameStartedMsg(s))
}

func (r *room) gameStartedMsg(s *seat) *pb.ServerMessage {
	yourSeat := pb.Seat_SEAT_UNSPECIFIED
	if r.mode != roomModeLocal {
		yourSeat = wire.SeatMsg(r.rulesSeat(s))
	}
	var turnLimit time.Duration
	if r.mode == roomModePvP {
		turnLimit = r.turnLimit
	}
	return &pb.ServerMessage{Payload: &pb.ServerMessage_GameStarted{
		GameStarted: wire.GameStarted(r.wireMode(), yourSeat, r.game.Position(), r.game.Legal(),
			r.turnSeq, r.deadline, turnLimit, r.playerInfos(s)),
	}}
}

func (r *room) wireMode() pb.GameMode {
	switch r.mode {
	case roomModeBot:
		return pb.GameMode_GAME_MODE_BOT
	case roomModeLocal:
		return pb.GameMode_GAME_MODE_LOCAL
	}
	return pb.GameMode_GAME_MODE_ONLINE
}

// playerInfos renders both sides of the board for one recipient. In a same-device
// room the one recipient is both of them.
func (r *room) playerInfos(me *seat) []*pb.PlayerInfo {
	if r.mode == roomModeLocal {
		connected := me.sess != nil
		return []*pb.PlayerInfo{
			{Seat: pb.Seat_SEAT_A, Name: localNicknameA, IsMe: true, Connected: connected},
			{Seat: pb.Seat_SEAT_B, Name: localNicknameB, IsMe: true, Connected: connected},
		}
	}
	infos := make([]*pb.PlayerInfo, 0, maxPlayers)
	for _, s := range r.seats {
		if s == nil {
			continue
		}
		infos = append(infos, &pb.PlayerInfo{
			Seat: wire.SeatMsg(r.rulesSeat(s)),
			Name: s.nickname,
			IsMe: s == me,
			// The bot has no socket to lose, so it is never the one keeping the
			// room waiting.
			Connected: s.sess != nil || s.id == botPlayerID,
		})
	}
	return infos
}

// handleMove runs one human move through the game.
func (r *room) handleMove(m moveInput) {
	actor, seated := r.actorFor(m.sess)
	if !seated {
		m.sess.send(errorMsg(codeNotYourSeat))
		return
	}
	if r.game == nil {
		m.sess.send(errorMsg(codeGameNotStarted))
		return
	}
	metrics.movesSubmitted.Add(1)

	reject := func(reason pb.RejectReason) {
		metrics.movesRejected.Add(reason.String(), 1)
		m.sess.send(moveRejectedMsg(reason, r.turnSeq))
	}
	switch {
	case r.game.Over():
		reject(pb.RejectReason_REJECT_REASON_GAME_OVER)
		return
	// A move stamped with an old turn is answering a position that no longer
	// exists: a double-submit, or a move racing the clock. Applying it to the
	// current turn would play something the player never chose for this position.
	case m.turnSeq != r.turnSeq:
		reject(pb.RejectReason_REJECT_REASON_STALE_TURN)
		return
	case actor != r.game.Position().ToMove:
		reject(pb.RejectReason_REJECT_REASON_NOT_YOUR_TURN)
		return
	}

	move, ok := wire.MoveFromWire(m.square, m.direction)
	if !ok {
		reject(pb.RejectReason_REJECT_REASON_ILLEGAL_MOVE)
		return
	}
	switch err := r.applyMove(move, false); {
	case err == nil:
	case errors.Is(err, rules.ErrGameOver):
		reject(pb.RejectReason_REJECT_REASON_GAME_OVER)
	default:
		reject(pb.RejectReason_REJECT_REASON_ILLEGAL_MOVE)
	}
}

// handleClock plays for the player on turn when the deadline passes. A move is
// uniformly random among the legal ones, and it takes the same path as any other.
//
// The guards are what let a stale deadline do nothing. Without them it would pick
// from an empty list after the game ended, panic, and close the room a next game
// needs.
func (r *room) handleClock() {
	if r.game == nil || r.game.Over() {
		r.deadline = time.Time{}
		return
	}
	legal := r.game.Legal()
	if len(legal) == 0 {
		slog.Error("no legal move for the clock in a running game", "room", r.code)
		r.closeOnFailure()
		return
	}
	move := legal[r.rng.IntN(len(legal))]
	if err := r.applyMove(move, true); err != nil {
		slog.Error("clock move refused", "room", r.code, "move", move, "err", err)
		r.closeOnFailure()
	}
}

// handleBotMove applies what the worker chose.
func (r *room) handleBotMove(m botMoveInput) {
	if r.game == nil || r.game.Over() {
		return
	}
	// The position moved on while it was thinking, so the chosen move answers a
	// board that no longer exists.
	if m.turnSeq != r.turnSeq || r.game.Position().ToMove != botSeat {
		return
	}
	metrics.botMoves.Add(r.strategy.Difficulty().String(), 1)
	if err := r.applyMove(m.move, false); err != nil {
		// The bot searched with the same rules that validate its move, so this
		// means the two disagree. There is no clock to rescue a game the bot
		// cannot move in.
		slog.Error("bot move refused", "room", r.code, "move", m.move, "err", err)
		r.closeOnFailure()
	}
}

// applyMove plays a move for the side on turn and tells the room. Every move goes
// through here: a human's, the clock's and the bot's. It changes nothing and returns
// the rules' error when the move cannot be played.
func (r *room) applyMove(m rules.Move, auto bool) error {
	mover := r.game.Position().ToMove
	trace, err := r.game.Play(m)
	if err != nil {
		return err
	}
	metrics.movesAccepted.Add(1)
	r.moveAccepted = true

	_, totalMs := wire.AnimationPlan(trace, r.animScale)
	if now := time.Now(); r.animEnd.Before(now) {
		r.animEnd = now
	}
	r.animEnd = r.animEnd.Add(time.Duration(totalMs) * time.Millisecond)

	over := r.game.Over()
	r.deadline = time.Time{}
	if !over && r.mode == roomModePvP {
		r.deadline = r.animEnd.Add(r.turnLimit)
	}
	r.turnSeq++

	played := &pb.ServerMessage{Payload: &pb.ServerMessage_TurnPlayed{
		TurnPlayed: wire.TurnPlayed(mover, m, auto, trace, r.game.Position(), r.game.Legal(),
			r.turnSeq, r.deadline, r.animScale),
	}}
	for s := range r.connected() {
		s.sess.send(played)
	}

	if over {
		r.broadcastGameOver()
		return nil
	}
	r.maybeScheduleBot()
	return nil
}

// forfeit ends a running game because loser left. Leaving always loses, whatever
// the count says. It does nothing when no game is running.
func (r *room) forfeit(loser rules.Seat) {
	if r.game == nil || r.game.Over() {
		return
	}
	r.game.Forfeit(loser)
	r.deadline = time.Time{}
	r.broadcastGameOver()
}

// broadcastGameOver reports the final count, and leaves every seat able to show it
// again to the connection that resumes into the room next.
//
// The replay is rendered now, while both seats are still here: a forfeit vacates
// the leaver's seat straight after this, and the result has to go on naming them.
func (r *room) broadcastGameOver() {
	metrics.gamesFinished.Add(r.mode, 1)
	r.stopCountingLive()

	result := &pb.ServerMessage{Payload: &pb.ServerMessage_GameOver{
		GameOver: wire.GameOver(r.game.Result()),
	}}
	for _, s := range r.seats {
		if s == nil || s.id == botPlayerID {
			continue
		}
		s.resultReplay = []*pb.ServerMessage{r.gameStartedMsg(s), result}
		if s.sess != nil {
			s.sess.send(result)
		}
	}
	// A finished game is a return to the lobby, and the run loop reports the state
	// they are returning to.
	r.lobbyChanged = true
}

// maybeScheduleBot starts the bot thinking if it is now its turn.
func (r *room) maybeScheduleBot() {
	if r.strategy == nil || r.game.Over() || r.game.Position().ToMove != botSeat {
		return
	}
	// The board is copied here, on the room goroutine, before the worker exists.
	// A Position is a plain value, so the worker can search it freely while the
	// room carries on.
	go r.botWorker(r.strategy, r.game.Position(), r.turnSeq, r.animEnd)
}

// botWorker chooses a move off the room goroutine and posts it when the animation
// in front of it has had its time.
//
// The search slot is held only for the search: it bounds CPU, and a waiting bot
// uses none. Every wait gives up when the room closes, or each abandoned game
// would leak a goroutine.
func (r *room) botWorker(strategy bot.Strategy, pos rules.Position, seq uint32, animEnd time.Time) {
	defer func() {
		if v := recover(); v != nil {
			slog.Error("bot panicked", "room", r.code, "panic", v, "stack", string(debug.Stack()))
			r.sendReliably(botFailedInput{})
		}
	}()

	select {
	case r.hub.searchSlots <- struct{}{}:
	case <-r.ctx.Done():
		return
	}
	move := r.search(strategy, pos)

	wait := time.NewTimer(time.Until(animEnd) + strategy.ThinkingDelay())
	defer wait.Stop()
	select {
	case <-wait.C:
	case <-r.ctx.Done():
		return
	}
	// Not room.send, which drops on a full inbox. These games have no clock, so a
	// lost bot move would hang the game for good.
	r.sendReliably(botMoveInput{move: move, turnSeq: seq})
}

// search runs Choose holding a slot the caller acquired, and releases it even
// when Choose panics.
func (r *room) search(strategy bot.Strategy, pos rules.Position) rules.Move {
	defer func() { <-r.hub.searchSlots }()
	return strategy.Choose(pos)
}
