package wsapi

import (
	"errors"
	"log/slog"
	"time"

	pb "github.com/tiennm99dev/oanquan/server/gen/oanquan/v1"
	"github.com/tiennm99dev/oanquan/server/internal/bot"
)

// The protocol half of a connection: routing one decoded ClientMessage to whatever
// it means, and the handshake and resume flow that has to run before anything else
// is meaningful.

// dispatch routes one client message.
//
// Hello must come first: everything else needs a sanitized nickname and a
// registered resume token, and accepting them before the handshake would mean
// carrying "maybe not greeted yet" through every branch below.
func (s *session) dispatch(msg *pb.ClientMessage) error {
	if _, isHello := msg.GetPayload().(*pb.ClientMessage_Hello); !isHello && !s.greeted {
		s.send(errorMsg(codeHandshakeRequired))
		return errHandshake
	}

	switch p := msg.GetPayload().(type) {
	case *pb.ClientMessage_Hello:
		return s.handleHello(p.Hello)

	case *pb.ClientMessage_StartBotGame:
		if s.refuseMidGame() {
			return nil
		}
		// The limiter is charged before the payload is inspected, so a bad
		// difficulty costs the same as a good one and cannot be used to probe for
		// free.
		if !s.allowRoom() {
			return nil
		}
		d, ok := difficulty(p.StartBotGame.GetDifficulty())
		if !ok {
			s.send(errorMsg(codeUnknownDifficulty))
			return nil
		}
		if err := s.hub.startBotRoom(s, d); err != nil {
			s.send(roomCreateError(s.id, err))
		}

	case *pb.ClientMessage_StartLocalGame:
		if s.refuseMidGame() {
			return nil
		}
		if !s.allowRoom() {
			return nil
		}
		if err := s.hub.startLocalRoom(s); err != nil {
			s.send(roomCreateError(s.id, err))
		}

	case *pb.ClientMessage_CreateRoom:
		if s.refuseMidGame() {
			return nil
		}
		// Creating a room allocates a goroutine and a game, so one connection must
		// not be able to mint them without limit.
		if !s.allowRoom() {
			return nil
		}
		if err := s.hub.createRoom(s); err != nil {
			s.send(roomCreateError(s.id, err))
		}

	case *pb.ClientMessage_JoinRoom:
		if s.refuseMidGame() {
			return nil
		}
		if !s.hub.joinLimiter.allow(s.remoteIP, time.Now()) {
			metrics.joinsRefused.Add(string(codeTooManyAttempts), 1)
			s.send(errorMsg(codeTooManyAttempts))
			return nil
		}
		if err := s.hub.joinRoom(p.JoinRoom.GetRoomCode(), s); err != nil {
			metrics.joinsRefused.Add(string(codeRoomNotFound), 1)
			s.send(errorMsg(codeRoomNotFound))
		}

	case *pb.ClientMessage_QuickMatch:
		if s.refuseMidGame() {
			return nil
		}
		if r, _ := s.currentRoom(); r != nil {
			s.send(errorMsg(codeAlreadyInARoom))
			return nil
		}
		// A match mints a room exactly as CreateRoom does, so it is charged the
		// same way and for the same reason.
		if !s.allowRoom() {
			return nil
		}
		if err := s.hub.quickMatch(s); err != nil {
			switch {
			case errors.Is(err, errAlreadyQueued):
				s.send(errorMsg(codeAlreadyQueued))
			case errors.Is(err, errAlreadySeated):
				s.send(errorMsg(codeAlreadyInARoom))
			default:
				s.send(roomCreateError(s.id, err))
			}
		}

	case *pb.ClientMessage_CancelQuickMatch:
		// Idempotent by design: a cancel that finds nothing queued is not an error,
		// it is the answer the player wanted.
		s.hub.cancelQuickMatch(s)
		s.send(quickMatchStatusMsg(false))

	case *pb.ClientMessage_PlayMove:
		// A dropped move would otherwise leave the player waiting out the turn clock
		// with no idea it never arrived.
		move := moveInput{
			sess:      s,
			square:    p.PlayMove.GetSquare(),
			direction: p.PlayMove.GetDirection(),
			turnSeq:   p.PlayMove.GetTurnSeq(),
		}
		s.toRoom(s.submitLimiter, codeNotInAGame, codeBusy, func(playerID) any { return move })

	case *pb.ClientMessage_SetReady:
		s.toLobby(lobbyInput{action: lobbyReady, ready: p.SetReady.GetReady()})

	case *pb.ClientMessage_StartGame:
		s.toLobby(lobbyInput{action: lobbyStart})

	case *pb.ClientMessage_LeaveRoom:
		s.toLobby(lobbyInput{action: lobbyLeave})

	case *pb.ClientMessage_SendChat:
		// Its own budget, so a talkative player never runs out of moves. The seat
		// itself is checked by the room, which is the only place that knows whether
		// this connection still holds one. A dropped line would leave the player
		// watching their own message fail to appear with no reason given.
		text := p.SendChat.GetText()
		s.toRoom(s.chatLimiter, codeNotInARoom, codeBusy, func(id playerID) any {
			return chatInput{sess: s, player: id, text: text}
		})

	case *pb.ClientMessage_Ping:
		s.send(pongMsg(p.Ping.GetClientTimeMs(), time.Now().UnixMilli()))

	default:
		// An empty payload, or one from a client newer than this server. Saying
		// nothing leaves the sender waiting on an answer that is not coming.
		s.send(errorMsg(codeUnknownMessage))
	}
	return nil
}

// difficulty maps a wire difficulty onto a bot strategy selector. It lives here
// because the wire package has no path to the bot.
//
// This runs client to server, so an unrecognized value is untrusted input rather
// than a bug: it is not logged, and the caller decides what to do with the false.
func difficulty(d pb.Difficulty) (bot.Difficulty, bool) {
	switch d {
	case pb.Difficulty_DIFFICULTY_EASY:
		return bot.Easy, true
	case pb.Difficulty_DIFFICULTY_MEDIUM:
		return bot.Medium, true
	case pb.Difficulty_DIFFICULTY_HARD:
		return bot.Hard, true
	}
	return 0, false
}

// allowRoom charges the room budget, answering too_many_rooms when it is spent.
// Every path that mints a room holds a goroutine and a game, so all of them share
// it.
//
// Two budgets apply: the connection's own, and the client address's, which a
// reconnect does not reset.
func (s *session) allowRoom() bool {
	now := time.Now()
	if s.roomLimiter.allow(now) && s.hub.roomLimiter.allow(s.remoteIP, now) {
		return true
	}
	s.send(errorMsg(codeTooManyRooms))
	return false
}

// refuseMidGame answers already_in_a_game, and reports true, when this connection
// is seated in a room whose game is still being played.
//
// Opening or joining another room is what walks a player out of the one they are
// in, and mid-game that would be an abandonment the other player only learns of
// when the reconnect window runs out. Leaving is a deliberate act with its own
// message; a room change is not allowed to be a quiet way of doing it. A lobby or a
// finished game is left freely.
//
// Checked before any limiter is charged, so a refusal costs nothing. The flag is
// read outside the room goroutine, which makes it a snapshot: a game starting at
// the same instant is a race the grace window already settles.
func (s *session) refuseMidGame() bool {
	r, _ := s.currentRoom()
	if r == nil || !r.liveCounted.Load() {
		return false
	}
	s.send(errorMsg(codeAlreadyInAGame))
	return true
}

// roomCreateError names the refusal a room could not be opened for. A full server
// is the player's business, because they should wait rather than retry at once, and
// anything else is the server's, logged here because the client is only told that
// it failed.
func roomCreateError(sessionID string, err error) *pb.ServerMessage {
	if errors.Is(err, errServerFull) {
		return errorMsg(codeServerFull)
	}
	if errors.Is(err, errAddressFull) {
		return errorMsg(codeTooManyRooms)
	}
	if errors.Is(err, errDraining) {
		// The same key Shutdown sends to everyone already seated: a room refused
		// for this reason will not open a moment later the way a full one might, so
		// the client is told the same thing either way.
		return errorMsg(codeServerRestarting)
	}
	slog.Error("open room", "session", sessionID, "err", err)
	return errorMsg(codeRoomStartFailed)
}

// toRoom forwards one input to the room this connection is seated in.
//
// Every failure answers, because every input here is something the player is
// waiting to see the effect of: limiter, when set, is charged first and refuses with
// too_fast; notIn answers a connection seated nowhere; and dropped answers a room
// that would not take the input, because it has finished or its inbox is full.
// build receives the seat the connection holds, read at the same moment as the room
// so the two cannot disagree.
func (s *session) toRoom(limiter *bucket, notIn, dropped errCode, build func(playerID) any) {
	if limiter != nil && !limiter.allow(time.Now()) {
		s.send(errorMsg(codeTooFast))
		return
	}
	r, id := s.currentRoom()
	if r == nil {
		s.send(errorMsg(notIn))
		return
	}
	if !r.send(build(id)) {
		s.send(errorMsg(dropped))
	}
}

// toLobby forwards one lobby action.
//
// Rate-limited like a move: every accepted action is broadcast to every seat, so an
// unbounded one lets a player flood the other's outbox until their session is closed
// for falling behind.
func (s *session) toLobby(in lobbyInput) {
	s.toRoom(s.submitLimiter, codeNotInARoom, codeNotInARoom, func(id playerID) any {
		in.sess, in.player = s, id
		return in
	})
}

// handleHello completes the handshake, resuming a prior game when the client
// presents a token that is still live.
func (s *session) handleHello(h *pb.Hello) error {
	if v := h.GetProtocolVersion(); v != ProtocolVersion {
		s.send(errorMsg(codeProtocolVersionMismatch))
		return errors.New("wsapi: protocol version mismatch")
	}

	// The handshake is a one-shot transition. A second Hello would re-register the
	// session and rewrite the nickname of a player already seated in a game, which
	// nothing downstream expects.
	if s.greeted {
		s.send(errorMsg(codeAlreadyGreeted))
		return errors.New("wsapi: repeated hello")
	}
	s.greeted = true
	if s.helloTimer != nil {
		s.helloTimer.Stop()
	}

	s.setNickname(sanitizeNickname(h.GetNickname()))
	s.hub.register(s)
	s.send(welcomeMsg(s.id, s.resumeToken, s.nickname()))

	token := h.GetResumeToken()
	switch prior, ok := s.hub.resumable(token); {
	case ok && prior != s:
		s.resumeFrom(prior, token)
	case token != "" && !ok:
		// A token the server restarted since, or that outlived its grace window,
		// resolves to nothing. Silence here would leave the client's resume latch
		// waiting forever for a reply that was never coming. This connection is
		// answered and carries on as a fresh session instead of being closed, since
		// a fresh session is exactly what it is.
		s.send(errorMsg(codeSessionNotResumable))
	}
	return nil
}

// resumeFrom takes over the seat a previous connection held.
//
// Every failing branch has to say so. A token can outlive its room, and a client
// that got a Welcome and then silence has nothing to render and no reason to stop
// waiting.
func (s *session) resumeFrom(prior *session, token string) {
	metrics.resumesAttempted.Add(1)
	r, id := prior.currentRoom()
	if r == nil {
		s.send(errorMsg(codeSessionNotResumable))
		return
	}
	if !r.send(resumeInput{player: id, sess: s, prior: prior, token: token}) {
		// A room that has finished says so; one that is only busy is still there,
		// and calling it gone would be a false statement.
		if r.ctx.Err() != nil {
			s.send(errorMsg(codeSessionNotResumable))
		} else {
			s.send(errorMsg(codeBusy))
		}
		return
	}
	// Deliberately no attach and no close here. The room has not decided yet, and a
	// refused resume that had already closed the old connection would end the game
	// it was trying to rejoin.
}

// leaveRoom tells the room this connection is gone, so the seat enters its grace
// window rather than the game simply stalling.
//
// Delivered reliably: this runs as the session goroutine ends, where waiting for
// room is harmless, and a notice lost to a full inbox would leave a dead socket
// bound to the seat, counted as connected and never expiring.
func (s *session) leaveRoom() {
	r, id := s.currentRoom()
	if r == nil {
		return
	}
	r.sendReliably(disconnectInput{player: id, sess: s})
}
