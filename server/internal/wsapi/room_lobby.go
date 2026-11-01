package wsapi

import (
	pb "github.com/tiennm99dev/oanquan/server/gen/oanquan/v1"
)

// Seating and the lobby between games: who is in the room, whether they may
// start, and what happens when one of them leaves.

// handleCreate seats the room's creator, who owns it, and opens the lobby.
//
// The code goes out in the RoomState the run loop broadcasts, so a client can
// never be handed a code before the seat behind it exists.
func (r *room) handleCreate(m createInput) {
	s := r.takeSeat(0, m.sess.nickname(), m.sess)
	r.owner = s.id
	r.autoStart = m.autoStart
	r.lobbyChanged = true

	if s.sess.ctx.Err() != nil {
		r.holdSeat(s)
		return
	}
	// Deliberately sent to a brand-new room's creator, where it is always empty:
	// it is what replaces the conversation a client may still be holding from a
	// room it was in before this one.
	r.sendChatHistory(s)
}

// handleJoin seats another human in the lobby. It does not start anything: the
// owner does that, once the guest has said they are ready.
//
// The seat is bound here, on the room goroutine, and only on success. Binding it
// in the hub before this decision would leave a refused joiner still holding a
// seat, and every later move it sent would be applied to the real player sitting
// there.
func (r *room) handleJoin(m joinInput) {
	// The first join a quick-matched room handles is the pairing itself, so it
	// consumes the flag whatever comes of it.
	autoStart := r.autoStart
	r.autoStart = false
	// One of the pair has already gone. Nobody could ever find this room, so the
	// one still here goes back to waiting rather than sitting in it alone.
	if autoStart && (m.sess.ctx.Err() != nil || !r.allConnected()) {
		r.abandonPairing(m.sess)
		return
	}

	// A solo room has one person in it whatever its seats look like. A same-device
	// room's second seat is empty, and it is not for anybody.
	if r.solo() {
		metrics.joinsRefused.Add(string(codeRoomFull), 1)
		m.sess.send(errorMsg(codeRoomFull))
		return
	}
	// Checked before the seats, so somebody holding the code of a room mid-game
	// is told why they cannot come in, rather than that it is merely full.
	if !r.inLobby() {
		m.sess.send(errorMsg(codeGameInProgress))
		return
	}
	free := r.freeSeat()
	if free < 0 || !r.occupied() {
		metrics.joinsRefused.Add(string(codeRoomFull), 1)
		m.sess.send(errorMsg(codeRoomFull))
		return
	}
	for s := range r.connected() {
		if s.sess == m.sess {
			m.sess.send(errorMsg(codeCannotJoinOwnRoom))
			return
		}
	}

	s := r.takeSeat(free, distinguish(m.sess.nickname(), r.takenNicknames()), m.sess)
	r.lobbyChanged = true

	if s.sess.ctx.Err() != nil {
		r.holdSeat(s)
		return
	}
	r.sendChatHistory(s)

	// A quick match seats both players itself rather than waiting on readiness and
	// StartGame: there is no owner here to press it, only two strangers who both
	// already asked to be matched. The lobby is shown first, with both seats
	// filled, so the wait ends on an ordinary room a beat before GameStarted rather
	// than jumping straight into one with no seating frame behind it.
	if autoStart && r.seatedCount() >= minPlayers && r.allConnected() {
		if r.hub.isDraining() {
			// The second seat filled after the drain decision. There is no owner
			// here to answer with server_restarting the way lobbyStart does, so
			// both seats are told directly; the lobby view they are left in still
			// shows each other, via lobbyChanged above.
			r.broadcastError(codeServerRestarting)
			return
		}
		r.lobbyChanged = false
		r.broadcastRoomState()
		r.beginGame()
	}
}

// abandonPairing closes a quick-match room whose pair did not both make it and
// returns whichever of them is still connected to the queue.
func (r *room) abandonPairing(joiner *session) {
	var survivors []*session
	for s := range r.connected() {
		s.sess.release(r)
		survivors = append(survivors, s.sess)
	}
	survivors = append(survivors, joiner)
	for _, sess := range survivors {
		if sess.ctx.Err() == nil {
			r.hub.requeue(sess)
		}
	}
	r.cancel()
}

// handleLobby applies one lobby action.
//
// Every refusal answers with a reason. A lobby button that silently does nothing
// is indistinguishable from one that is broken, and the player cannot see the
// state that refused them.
func (r *room) handleLobby(m lobbyInput) {
	if !r.occupies(m.sess, m.player) {
		m.sess.send(errorMsg(codeNotYourSeat))
		return
	}
	if r.solo() {
		// A solo room has no lobby: no readiness and nobody to start for. Leaving
		// is still open, or a player who walks away from a game with no clock
		// could not open another room until its idle window ran out.
		if m.action == lobbyLeave {
			r.leaveSolo(m.sess)
			return
		}
		m.sess.send(errorMsg(codeNotInARoom))
		return
	}
	// Leaving is the exception: a player may want out of a running game. Readying
	// and starting belong to a room between games.
	if !r.inLobby() && m.action != lobbyLeave {
		m.sess.send(errorMsg(codeGameInProgress))
		return
	}

	mine := r.seatOf(m.player)
	isOwner := m.player == r.owner

	switch m.action {
	case lobbyReady:
		if isOwner {
			// The owner's readiness is StartGame. A flag of their own would only be
			// something they had to set before every single start.
			m.sess.send(errorMsg(codeOwnerNeedsNoReady))
			return
		}
		mine.ready = m.ready
		r.lobbyChanged = true

	case lobbyStart:
		if !isOwner {
			m.sess.send(errorMsg(codeNotTheOwner))
			return
		}
		switch {
		case r.hub.isDraining():
			// newRegisteredRoom already refuses a brand-new room once draining
			// starts; this lobby existed before that point, and starting its game
			// now would raise hub.liveGames after the drain decided how long to
			// wait for exactly that number to reach zero.
			m.sess.send(errorMsg(codeServerRestarting))
			return
		case r.seatedCount() < minPlayers:
			m.sess.send(errorMsg(codeNeedMorePlayers))
			return
		case !r.allConnected():
			m.sess.send(errorMsg(codePlayerOffline))
			return
		case !r.guestsReady():
			m.sess.send(errorMsg(codeNotEveryoneReady))
			return
		}
		r.beginGame()

	case lobbyLeave:
		if r.inLobby() {
			// Unreadying first is deliberate friction: a player the other one is
			// waiting on should have to take that back before walking away.
			if mine.ready {
				m.sess.send(errorMsg(codeMustUnreadyFirst))
				return
			}
		} else {
			// Out of a running game, which is a forfeit. The game goes first, while
			// the seat is still here to receive the result.
			r.forfeit(r.rulesSeat(mine))
		}
		r.vacate(mine)
		r.lobbyChanged = true
	}
}

// leaveSolo ends a solo room's game, if one is still running, and closes the room.
// The player on the way out still gets the result, and asking to leave is the
// proof that nobody is coming back to read it again.
func (r *room) leaveSolo(sess *session) {
	actor, _ := r.actorFor(sess)
	r.forfeit(actor)
	r.cancel()
}

// guestsReady reports whether every seat but the owner's has said yes. The
// owner's readiness is StartGame itself, which is why it is not counted.
func (r *room) guestsReady() bool {
	for _, s := range r.seats {
		if s != nil && s.id != r.owner && !s.ready {
			return false
		}
	}
	return true
}

// takenNicknames is every name already in this room, so a joiner can be told
// apart from all of them.
func (r *room) takenNicknames() []string {
	names := make([]string, 0, maxPlayers)
	for _, s := range r.seats {
		if s != nil {
			names = append(names, s.nickname)
		}
	}
	return names
}

// canStart reports whether StartGame would be accepted. The server answers this
// rather than the client because it owns every condition that feeds it.
func (r *room) canStart() bool {
	if r.solo() || !r.inLobby() {
		return false
	}
	return r.seatedCount() >= minPlayers && r.allConnected() && r.guestsReady()
}

// vacate frees a seat for good, because the player left or never came back, and
// hands the room on when the seat was the owner's.
func (r *room) vacate(s *seat) {
	if s == nil {
		return
	}
	if s.sess != nil {
		// The connection stays open; it is simply no longer in this room, so
		// anything else it sends here is refused rather than applied to a seat
		// somebody else may now be sitting in.
		s.sess.release(r)
		s.sess = nil
	}
	for i, existing := range r.seats {
		if existing == s {
			r.seats[i] = nil
		}
	}
	// The words stay; the attribution goes. Both fields, not just the id: a
	// retained name lets the next person to ask for that nickname inherit these
	// messages, because distinguish only compares against the seat that is
	// occupied.
	scrubbed := false
	for i := range r.chat {
		if r.chat[i].author == s.id {
			r.chat[i].author = ""
			r.chat[i].name = ""
			scrubbed = true
		}
	}
	// Clearing the store is only half of it: the player who stayed is holding
	// frames that still carry the departed name, and RoomState carries no chat.
	// Without this re-sync they keep that attribution until they happen to reload,
	// long enough for somebody to join under the same nickname and inherit a
	// stranger's words.
	if scrubbed {
		// The loop above has already emptied this seat out of r.seats, so what is
		// left is exactly the players who need correcting.
		for _, other := range r.seats {
			r.sendChatHistory(other)
		}
	}
	if r.owner == s.id {
		r.promote()
	}
}

// promote hands the room to whoever is left.
func (r *room) promote() {
	for _, s := range r.seats {
		if s != nil {
			r.owner = s.id
			// The new owner starts games, and starting is their readiness. A flag
			// they set as a guest would sit there meaning nothing.
			s.ready = false
			return
		}
	}
	r.owner = ""
}

// broadcastRoomState sends the whole room to each occupant.
//
// Built per recipient because the field that matters most in it, which of these
// players is you, is relative to who is being told. One snapshot rather than a
// stream of deltas is what lets a client that missed a frame, or has just
// reconnected, be correct again from the next one.
func (r *room) broadcastRoomState() {
	canStart := r.canStart()

	for s := range r.connected() {
		s.sess.send(&pb.ServerMessage{Payload: &pb.ServerMessage_RoomState{
			RoomState: &pb.RoomState{
				RoomCode:       r.code,
				CanStart:       canStart,
				Players:        r.playerSlots(s.id),
				MaxPlayers:     maxPlayers,
				MinPlayers:     minPlayers,
				GraceMs:        uint32(r.graceFor.Milliseconds()),
				GameInProgress: !r.inLobby(),
			},
		}})
	}
}

// playerSlots renders the seating for one recipient, in seat order. That is the
// side of the board each will play, but not who plays first: that is decided when
// the game starts.
func (r *room) playerSlots(me playerID) []*pb.PlayerSlot {
	slots := make([]*pb.PlayerSlot, 0, maxPlayers)
	for _, s := range r.seats {
		if s == nil {
			continue
		}
		slots = append(slots, &pb.PlayerSlot{
			PlayerId:  string(s.id),
			Name:      s.nickname,
			IsMe:      s.id == me,
			IsOwner:   s.id == r.owner,
			Ready:     s.ready,
			Connected: s.sess != nil,
		})
	}
	return slots
}
