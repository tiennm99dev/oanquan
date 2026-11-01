package wsapi

import (
	"context"
	"iter"
	"log/slog"
	"math/rand/v2"
	"runtime/debug"
	"sync/atomic"
	"time"

	pb "github.com/tiennm99dev/oanquan/server/gen/oanquan/v1"
	"github.com/tiennm99dev/oanquan/server/internal/bot"
	"github.com/tiennm99dev/oanquan/server/internal/rules"
)

// This file holds the room's core type, its constructor, its input loop, and the
// small seat helpers every other file in this package reads. The handlers are
// split by topic (room_lobby.go, room_game.go, room_presence.go, room_chat.go):
// a file boundary, not a change to who may touch a *room. All of it runs on the
// room goroutine.

// The values a room's mode takes. They double as the label under which every
// mode-keyed metric groups its counts.
const (
	roomModeBot   = "bot"
	roomModeLocal = "local"
	roomModePvP   = "pvp"
)

// playerID names a seat in a room, as the lobby and chat messages show it.
type playerID string

// botPlayerID is the seat the bot occupies. The bot's moves go through the same
// rules.Game validation as a human's, so there is one rule implementation.
const botPlayerID playerID = "bot"

// maxPlayers is how many seats a room has, and minPlayers how many it takes to
// start a game. Both are sent to the client in RoomState rather than compiled
// into it, so the lobby draws whatever the server allows.
const (
	maxPlayers = 2
	minPlayers = 2
)

// seatIDs are the seat names, indexed by position. A seat's position is also its
// rules.Seat: seats[0] plays SeatA and seats[1] plays SeatB. An id says nothing
// about a player's role: an owner who leaves hands that on, and the seat they
// vacate is refilled by an ordinary guest.
var seatIDs = [maxPlayers]playerID{"p1", "p2"}

// chatHistoryLimit is how many messages a room keeps, and the same window the
// client holds. Enough to catch up on after a reload, few enough that a room
// that lives all day cannot grow.
const chatHistoryLimit = 20

// maxChatRunes caps one message, counted in runes for the reason
// maxNicknameRunes is.
const maxChatRunes = 200

// maxChatMarks caps mark stacking in a message, as maxNicknameMarks does for a
// name. A message is ten times longer, so the same stack does ten times more
// damage.
const maxChatMarks = 2

// roomInputCap buffers the room's inbox. A sender that finds it full is either
// flooding past the rate limiter or racing a room that is shutting down; neither
// is worth blocking a session goroutine for.
const roomInputCap = 32

// defaultIdleWindow is how long a lobby nobody starts a game in stays open when
// nothing else is configured.
//
// A room outlives its games, so something has to bound it: without this one open
// tab holds a goroutine and a room code for the life of the process. Long enough
// to read an invite and talk about it, short enough that abandoned rooms do not
// accumulate. A running online game needs no such bound, because the turn clock
// already ends it.
const defaultIdleWindow = 10 * time.Minute

// defaultSoloIdleWindow is the same bound for a bot or same-device room when
// nothing else is configured. These rooms have no clock, so a connected tab left
// open would otherwise hold a goroutine for the life of the process. A person
// thinking about a move takes far less than this.
const defaultSoloIdleWindow = 30 * time.Minute

// seat is one side of a game.
type seat struct {
	id       playerID
	nickname string
	sess     *session // nil for the bot, or while a human is disconnected
	// ready is this seat's declaration that it wants the next game to start.
	// Only ever set on the guest's seat: the owner's readiness is StartGame
	// itself. Cleared whenever a game begins, so every game is agreed again.
	ready bool
	// chatFrom is where the room's conversation stood when this seat was filled.
	// A replay starts there, which is what keeps a stranger who walks in with the
	// code from being handed what the last two people said.
	chatFrom uint64
	// graceUntil is when this seat stops being held for the player who dropped
	// out of it, and zero while they are connected.
	graceUntil time.Time
	// heldFor is the connection whose drop opened graceUntil. A resume is
	// honoured only for that connection's token: seat ids are reused, and a seat
	// that was vacated and refilled is a new *seat, so a token from the player
	// who used to hold the id can never match it.
	heldFor *session
	// resultReplay is how the last game ended, rendered for this seat: the final
	// position, then the GameOver. Every resume into the room after that game is
	// sent it, whether or not this seat had a connection when it ended, because
	// a frame queued to a socket says nothing about the player having read it. It
	// is dropped when the next game begins.
	resultReplay []*pb.ServerMessage
}

// room owns one game at a time.
//
// Every field below is touched only by the room goroutine after start. The
// exceptions are inputs and ctx, which exist precisely to be used from outside.
type room struct {
	code string
	// addr is the client address that opened the room, which owns it until it is
	// evicted. Fixed before the goroutine starts.
	addr   string
	inputs chan any
	ctx    context.Context
	cancel context.CancelFunc

	hub       *hub
	strategy  bot.Strategy
	turnLimit time.Duration
	graceFor  time.Duration
	idleFor   time.Duration
	animScale float64

	// mode is one of the roomMode constants, fixed at creation. It is the label
	// every mode-keyed metric uses, and it answers solo().
	mode string

	// game is the current game, or nil before the first one. A finished game
	// stays here, so the room can answer for it until the next one begins.
	game *rules.Game
	// rng draws the first mover and the clock's random moves. It belongs to the
	// room goroutine; the bot has its own, because it runs elsewhere.
	rng *rand.Rand
	// nextFirst is who moves first in the next game. It starts at random and
	// alternates, so a series of games in one online room is fair.
	nextFirst rules.Seat
	// deadline is when the turn clock next plays for the player on turn. Zero
	// when no clock runs: in bot and same-device games, and once a game is over.
	deadline time.Time
	// animEnd is when clients finish replaying every turn sent so far. Clients
	// replay turns one after another, so a new turn's animation starts here and
	// not when its move arrived. Otherwise a fast opponent could eat the waiting
	// player's clock.
	animEnd time.Time

	// liveCounted mirrors whether this room's game is the one hub.liveGames is
	// currently counting. Atomic rather than plain, because drain reads
	// hub.liveGameCount(), and a seated session asks whether it is mid-game, from
	// outside the room goroutine while this flips on the goroutine itself; the
	// CompareAndSwap in run's teardown is what guarantees exactly one
	// hub.gameFinished() per hub.gameStarted() even when the room is cancelled
	// mid-game instead of finishing normally.
	liveCounted atomic.Bool

	// autoStart marks a room opened by a quick match. Once both seats are filled
	// and connected it begins its own first game (see handleJoin), and the first
	// join the room handles consumes it, whether or not a game started, so every
	// later game is agreed with readiness and StartGame like any other.
	autoStart bool

	seats [maxPlayers]*seat

	// owner is the seat that may start a game. It is a field rather than
	// "seats[0]" because the role outlives the player who held it: an owner who
	// leaves hands it to whoever is still here, and the seat they vacate is then
	// filled by an ordinary guest.
	owner playerID

	// turnSeq increments on every turn change and never restarts. A client stamps
	// its move with the sequence it was answering, so a move that crosses the
	// deadline is identifiable rather than silently applied to the next turn.
	turnSeq uint32

	// chat is the room's recent conversation, oldest first, capped at
	// chatHistoryLimit. It belongs to the room, so it outlives each game and dies
	// only with the room itself.
	chat []chatEntry
	// chatSeq counts every message the room has accepted, ever. It keeps rising
	// as the history is trimmed, which is what makes a seat's chatFrom meaningful
	// after the entry it pointed at has been dropped.
	chatSeq uint64

	// lobbyChanged marks that something a player can see about the room's
	// occupants has changed: a seat filled or freed, a readiness set, an owner
	// promoted, a game finished. The run loop turns it into exactly one RoomState
	// broadcast per input, which is why no handler has to remember to send one.
	lobbyChanged bool

	// moveAccepted marks that the last input played a move. It is what keeps a
	// solo room open, and a rejected move never sets it.
	moveAccepted bool
}

func newRoom(h *hub, code, mode string) *room {
	ctx, cancel := context.WithCancel(h.ctx)
	rng := rand.New(rand.NewPCG(rand.Uint64(), rand.Uint64()))
	r := &room{
		code:      code,
		inputs:    make(chan any, roomInputCap),
		ctx:       ctx,
		cancel:    cancel,
		hub:       h,
		turnLimit: h.cfg.TurnLimit,
		graceFor:  h.cfg.GraceFor,
		idleFor:   h.cfg.IdleFor,
		animScale: h.cfg.AnimationScale,
		mode:      mode,
		rng:       rng,
		nextFirst: rules.SeatA,
	}
	if rng.IntN(2) == 1 {
		r.nextFirst = rules.SeatB
	}
	switch {
	case r.solo() && h.cfg.SoloIdleFor > 0:
		r.idleFor = h.cfg.SoloIdleFor
	case r.solo():
		r.idleFor = defaultSoloIdleWindow
	case r.idleFor <= 0:
		r.idleFor = defaultIdleWindow
	}
	return r
}

// solo reports whether this room has one person in it: a bot or same-device
// room. Such a room has no lobby and no conversation, closes soon after its game,
// and is bounded by the idle window instead of a clock.
func (r *room) solo() bool { return r.mode != roomModePvP }

// send hands a message to the room without ever blocking the caller.
//
// A session goroutine must not be able to stall on a room: that would let one
// wedged game hold a connection open with no way out. A dropped message is
// recoverable, because the client retries or the game times out, while a deadlock
// is not.
func (r *room) send(msg any) bool {
	// Check for a finished room first, on its own. Folding this into the select
	// below would make it a coin flip: the buffered channel and the done channel
	// are both ready, so select picks at random and half the sends into a dead
	// room report success. The caller then believes the message is on its way to
	// a goroutine that stopped reading, and whoever was waiting for the reply
	// waits forever.
	select {
	case <-r.ctx.Done():
		return false
	default:
	}

	select {
	case r.inputs <- msg:
		return true
	case <-r.ctx.Done():
		return false
	default:
		slog.Warn("room inbox full, dropping message", "room", r.code)
		return false
	}
}

// sendReliably hands a message to the room, waiting for space in its inbox.
//
// For the notices whose loss is never recoverable: a connection has gone, so its
// seat must start its reconnect window, or a bot has chosen in a game with no
// clock to rescue it. Only for callers that may block safely: a session goroutine
// that is ending, or one spawned for the purpose. It gives up when the room is
// finished, since nothing will read it then.
func (r *room) sendReliably(msg any) {
	select {
	case r.inputs <- msg:
	case <-r.ctx.Done():
	}
}

// run is the room goroutine. It is the only place the game is touched.
func (r *room) run() {
	// Registered first, so it runs last: after cancel, when nothing new can be
	// accepted, it answers whatever was still queued behind the final input.
	defer r.refusePending()
	defer r.hub.evict(r)
	defer metrics.roomsLive.Add(r.mode, -1)
	// Catches a room cancelled with a game still running, which never reaches
	// broadcastGameOver's own call.
	defer r.stopCountingLive()
	// Whatever ended the room (everybody leaving, the idle window, a server
	// shutdown), the connections still seated in it must stop pointing here. A
	// session that keeps a dead room would answer every later action with "not in
	// a room" and could never be seated anywhere else cleanly.
	defer r.detachAll()
	// From here on send refuses, and the queue refusePending drains can only
	// shrink.
	defer r.cancel()
	// Registered last among these, so it runs first, while the teardown above is
	// still ahead of it and the seats can be told.
	defer r.recoverPanic()

	var turnTimer, graceTimer, idleTimer, replayTimer *time.Timer
	stop := func(t *time.Timer) {
		if t != nil {
			t.Stop()
		}
	}
	defer func() {
		stop(turnTimer)
		stop(graceTimer)
		stop(idleTimer)
		stop(replayTimer)
	}()

	// resetTurnTimer rebuilds the deadline timer after anything that changes whose
	// turn it is. Recreating rather than resetting sidesteps the drain problem
	// entirely: a stopped timer's stale fire can never reach the select because
	// that channel is no longer the one being read.
	resetTurnTimer := func() {
		stop(turnTimer)
		turnTimer = nil
		if r.deadline.IsZero() {
			return
		}
		turnTimer = time.NewTimer(time.Until(r.deadline))
	}

	// resetGraceTimer arms one timer for the earliest reconnect window still open.
	// One wakeup at the nearest deadline settles every window that has passed by
	// the time it fires.
	resetGraceTimer := func() {
		stop(graceTimer)
		graceTimer = nil
		next, waiting := r.nextGraceExpiry()
		if !waiting {
			return
		}
		graceTimer = time.NewTimer(time.Until(next))
	}

	// resetIdleTimer restarts the room's own deadline. It runs in a lobby, and for
	// the whole life of a solo room. A running online game is bounded by its turn
	// clock.
	resetIdleTimer := func() {
		stop(idleTimer)
		idleTimer = nil
		if !r.solo() && !r.inLobby() {
			return
		}
		idleTimer = time.NewTimer(r.idleFor)
	}

	for {
		var turnC, graceC, idleC, replayC <-chan time.Time
		if turnTimer != nil {
			turnC = turnTimer.C
		}
		if graceTimer != nil {
			graceC = graceTimer.C
		}
		if idleTimer != nil {
			idleC = idleTimer.C
		}
		if replayTimer != nil {
			replayC = replayTimer.C
		}

		select {
		case <-r.ctx.Done():
			return

		case msg := <-r.inputs:
			switch m := msg.(type) {
			case createInput:
				r.handleCreate(m)
			case startBotInput:
				r.handleStartBot(m)
			case startLocalInput:
				r.handleStartLocal(m)
			case joinInput:
				r.handleJoin(m)
			case moveInput:
				r.handleMove(m)
			case botMoveInput:
				r.handleBotMove(m)
			case botFailedInput:
				r.closeOnFailure()
			case lobbyInput:
				r.handleLobby(m)
			case chatInput:
				r.handleChat(m)
			case disconnectInput:
				// A dropped connection is not a player leaving: the seat is held
				// for the reconnect window whether a game is running or the room
				// is sitting in its lobby, so a refresh does not cost somebody
				// their room.
				r.handleDisconnect(m)
			case resumeInput:
				r.handleResume(m)
			}
			// Every input can move the turn, open or close a reconnect window, or
			// both. Recomputing both timers here rather than in each arm is what
			// keeps a new input type from silently forgetting one.
			resetTurnTimer()
			resetGraceTimer()

		case <-turnC:
			// The timer and every message land on the same select, so a move that
			// arrives at the deadline is either strictly before or strictly after
			// it. There is no window where both apply.
			r.handleClock()
			resetTurnTimer()

		case <-graceC:
			graceTimer = nil
			r.handleGraceExpiry()
			resetTurnTimer()
			resetGraceTimer()

		case <-idleC:
			// A room nobody is using. Whoever is still sitting in it is told why it
			// closed rather than watching their buttons stop working.
			r.broadcastError(codeRoomIdleClosed)
			return

		case <-replayC:
			// The last replay has finished on screen. The check below decides.
			replayTimer = nil
		}

		// A handler ended the room. Whatever else is queued goes to refusePending.
		if r.ctx.Err() != nil {
			return
		}

		// What keeps a room alive is read before the broadcast below clears it. A
		// lobby stays open while its occupants change. A solo room stays open only
		// through accepted moves: its presence changes do not count, or a reconnect
		// followed by rejected moves could hold it open for good. An input that
		// was refused, or that only talked, changed nothing and leaves the window
		// running.
		changed := r.moveAccepted || (!r.solo() && r.lobbyChanged)
		r.moveAccepted = false

		// One broadcast per input, from the one place that knows the input is
		// finished. A solo room has no lobby to show, so it clears the flag and
		// skips only the broadcast.
		if r.lobbyChanged {
			r.lobbyChanged = false
			if !r.solo() {
				r.broadcastRoomState()
			}
		}

		// A solo room is its game, so it closes once the result can no longer be
		// asked for again: not while the last move is still replaying on screen,
		// when a reload would otherwise land in a room that has gone, and not
		// while a dropped player's reconnect window is open.
		if r.solo() && r.game != nil && r.game.Over() {
			_, holding := r.nextGraceExpiry()
			replaying := time.Until(r.animEnd)
			if !holding && replaying <= 0 {
				return
			}
			if replaying > 0 && replayTimer == nil {
				replayTimer = time.NewTimer(replaying)
			}
		}
		// Everyone has left, or the last reconnect window ran out. Nothing is
		// coming that could fill the room again, because a joiner needs a code the
		// hub is about to forget.
		if !r.occupied() {
			return
		}
		// The window also has to start or stop when the room crosses between lobby
		// and game, which a game beginning does without marking the lobby changed.
		if wantIdle := r.solo() || r.inLobby(); changed || wantIdle != (idleTimer != nil) {
			resetIdleTimer()
		}
	}
}

// recoverPanic keeps a panic in this room from taking down every other room. It
// is deferred directly by run, because recover works only there. The remaining
// defers in run then tear the room down as usual.
func (r *room) recoverPanic() {
	v := recover()
	if v == nil {
		return
	}
	slog.Error("room panicked", "room", r.code, "panic", v, "stack", string(debug.Stack()))
	if r.game == nil {
		r.broadcastError(codeGameStartFailed)
		return
	}
	r.broadcastError(codeInternalError)
}

// closeOnFailure ends the room after something that should be impossible: a move
// the server chose itself was refused, or the bot worker panicked. The game cannot
// continue, and only this one room pays for it.
func (r *room) closeOnFailure() {
	r.broadcastError(codeInternalError)
	r.cancel()
}

// refusePending answers every input still queued as the room exits. Each one came
// from a caller waiting on a reply (a join that lost the race with the last player
// leaving, a resume behind the last grace timer), and without an answer that caller
// waits forever. Called once the room is cancelled, so send already refuses new
// input and the drain is finite.
func (r *room) refusePending() {
	for {
		select {
		case msg := <-r.inputs:
			switch m := msg.(type) {
			case createInput:
				m.sess.send(errorMsg(codeRoomStartFailed))
			case startBotInput:
				m.sess.send(errorMsg(codeRoomStartFailed))
			case startLocalInput:
				m.sess.send(errorMsg(codeRoomStartFailed))
			case joinInput:
				m.sess.send(errorMsg(codeRoomNotFound))
			case resumeInput:
				m.sess.send(errorMsg(codeSessionNotResumable))
			case moveInput:
				m.sess.send(errorMsg(codeNotInAGame))
			case lobbyInput:
				m.sess.send(errorMsg(codeNotInARoom))
			case chatInput:
				m.sess.send(errorMsg(codeNotInARoom))
			}
		default:
			return
		}
	}
}

// occupies reports whether this connection is the one seated at p.
//
// The seat, not the claimed id, is the authority: a session that was never seated
// here, or was replaced by a reconnect, must not be able to act.
func (r *room) occupies(sess *session, p playerID) bool {
	s := r.seatOf(p)
	return s != nil && s.sess != nil && s.sess == sess
}

// inLobby reports whether the room is between games. Everything a lobby allows is
// refused while a game is running, and the game is the authority on that.
func (r *room) inLobby() bool { return r.game == nil || r.game.Over() }

// occupied reports whether anybody still holds a seat, including a player inside
// their reconnect window. An empty room has nothing left to wait for.
func (r *room) occupied() bool { return r.seatedCount() > 0 }

// freeSeat returns the index a joiner would take, or -1 when the room is full.
func (r *room) freeSeat() int {
	for i, s := range r.seats {
		if s == nil {
			return i
		}
	}
	return -1
}

// seatedCount is how many seats are held, including by players inside their
// reconnect window.
func (r *room) seatedCount() int {
	n := 0
	for _, s := range r.seats {
		if s != nil {
			n++
		}
	}
	return n
}

// allConnected reports whether every seated player has a socket. A game cannot
// start without one, because the first thing it does is send everybody the board.
func (r *room) allConnected() bool {
	for _, s := range r.seats {
		if s != nil && s.sess == nil {
			return false
		}
	}
	return true
}

// connected yields every seat with a socket behind it, in seat order: the
// recipients of anything the room says. A seat inside its reconnect window is
// skipped, and is caught up by the resume that ends it.
func (r *room) connected() iter.Seq[*seat] {
	return func(yield func(*seat) bool) {
		for _, s := range r.seats {
			if s != nil && s.sess != nil && !yield(s) {
				return
			}
		}
	}
}

func (r *room) broadcastError(code errCode) {
	for s := range r.connected() {
		s.sess.send(errorMsg(code))
	}
}

func (r *room) seatOf(p playerID) *seat {
	for _, s := range r.seats {
		if s != nil && s.id == p {
			return s
		}
	}
	return nil
}

// rulesSeat is the side of the board a room seat plays.
func (r *room) rulesSeat(s *seat) rules.Seat {
	if r.seats[rules.SeatB] == s {
		return rules.SeatB
	}
	return rules.SeatA
}

// actorFor is the side this connection may move for. A same-device room has one
// seat and two sides, so its one connection acts for whichever side is on turn.
// Everywhere else a connection acts for the seat it holds. It reports false for a
// connection that holds no seat here.
func (r *room) actorFor(sess *session) (rules.Seat, bool) {
	for s := range r.connected() {
		if s.sess != sess {
			continue
		}
		if r.mode == roomModeLocal && r.game != nil {
			return r.game.Position().ToMove, true
		}
		return r.rulesSeat(s), true
	}
	return rules.SeatA, false
}

// takeSeat puts sess in seat index i and binds the connection to it.
//
// Every way into a room goes through here, so each is also where the connection
// stops waiting for a quick match: a plain CreateRoom might be seating somebody
// who was queued from another attempt, and one dequeue serves every entry path.
//
// The caller checks the connection is still alive afterwards. It can die between
// the hub handing this room the seating message and the room goroutine draining
// it, and nothing else would ever tell the room so.
func (r *room) takeSeat(i int, nickname string, sess *session) *seat {
	s := &seat{
		id:       seatIDs[i],
		nickname: nickname,
		sess:     sess,
		// Seated now, so the conversation up to this point is not theirs to read.
		// A room code is pasted into group chats by design.
		chatFrom: r.chatSeq,
	}
	r.seats[i] = s
	sess.attach(r, s.id)
	r.hub.cancelQuickMatch(sess)
	return s
}

// stopCountingLive ends this room's share of hub.liveGames, once. Both a game
// finishing and the room exiting mid-game reach here, and the CompareAndSwap is
// what keeps the pair from counting one game's end twice.
func (r *room) stopCountingLive() {
	if r.liveCounted.CompareAndSwap(true, false) {
		r.hub.gameFinished()
	}
}
