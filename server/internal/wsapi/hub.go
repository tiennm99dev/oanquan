package wsapi

import (
	"context"
	"crypto/rand"
	"errors"
	mathrand "math/rand/v2"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/tiennm99dev/oanquan/server/internal/bot"
	"github.com/tiennm99dev/oanquan/server/internal/rules"
)

// roomCodeAlphabet omits 0/O and 1/I/L. Players read these codes aloud and
// retype them from a screenshot, so the characters that get confused are worth
// more than the extra entropy they would add.
const roomCodeAlphabet = "23456789ABCDEFGHJKMNPQRSTUVWXYZ"

const roomCodeLen = 6

// codeAttempts bounds the retry loop on collision. With a 31-character
// alphabet over 6 places, exhausting this many draws means the room table is
// far past any load this server is built for.
const codeAttempts = 10

var (
	errRoomNotFound = errors.New("wsapi: no such room")
	errNoRoomCode   = errors.New("wsapi: could not allocate a room code")
	errServerFull   = errors.New("wsapi: room limit reached")
	// errAddressFull is the same refusal for one client address, which is theirs
	// to fix by finishing a game rather than something to wait out.
	errAddressFull = errors.New("wsapi: room limit reached for this address")
	// errDraining is returned instead of errServerFull once the process has
	// started shutting down, so the creator is told to come back rather than
	// to wait — a full room fills back up, a draining one never will.
	errDraining = errors.New("wsapi: server draining")
	// errAlreadyQueued answers a second QuickMatch from a session already
	// waiting in the pairing queue.
	errAlreadyQueued = errors.New("wsapi: already queued for quick match")
	// errAlreadySeated answers a QuickMatch from a session that holds a seat.
	errAlreadySeated = errors.New("wsapi: already seated")
)

// maxRoomsPerAddress bounds how many live rooms were opened from one client address,
// however long they live. A solo room can be kept open indefinitely with one move per
// idle window, so a rate limit alone would let one address fill the room ceiling
// given enough time.
const maxRoomsPerAddress = 100

// defaultMaxRooms bounds live rooms across the whole process when nothing else
// is configured. Each room is a goroutine, a game and a registry entry held for
// up to the idle window, so without a ceiling the per-connection limiter only
// sets the rate at which a fleet of connections can fill memory.
const defaultMaxRooms = 1000

// hub owns the registries and nothing else.
//
// It never touches a game: rooms are handed out as pointers whose channels are
// the only way in. Keeping game state out of the mutex is what stops the lock
// from becoming a bottleneck on every move, and what makes the
// one-goroutine-per-room rule enforceable by inspection.
type hub struct {
	ctx context.Context
	cfg Config

	maxRooms int

	// seatlessIdleFor is seatlessIdleWindow, as a field so a test can shorten it.
	seatlessIdleFor time.Duration

	// searchSlots bounds how many bot searches run at once, across every room.
	// The hardest bot can fill a core for a while, so without this a burst of bot
	// rooms would starve the rooms that only need to answer a socket.
	searchSlots chan struct{}

	// newStrategy and newGame build a room's bot and game. They are fields so a
	// test can use a scripted bot or start from a chosen position; production
	// always uses the defaults newHub sets.
	newStrategy func(bot.Difficulty, *mathrand.Rand) (bot.Strategy, error)
	newGame     func(first rules.Seat) *rules.Game

	// tuneSession, when set, adjusts each new session before it runs. Nil in
	// production; only tests set it, to take the rate limits out of a game played
	// at full speed.
	tuneSession func(*session)

	mu       sync.Mutex
	rooms    map[string]*room
	sessions map[string]*session // by resume token

	// roomsByAddr counts live rooms by the client address that opened them.
	roomsByAddr map[string]int

	// waiting is the FIFO of sessions queued for a quick match. No key and no
	// skill: the pool this server serves is small enough that "the next
	// stranger who also asked" is the whole matching policy. Guarded by mu
	// rather than a lock of its own — the hub is not a bottleneck any of this
	// adds meaningful contention to.
	waiting []*session

	joinLimiter *keyedLimiter
	// roomLimiter is the room-creation budget per client address, alongside
	// the per-connection one: reconnecting mints a fresh connection, and the
	// address is what it cannot shed.
	roomLimiter *keyedLimiter

	// helloTimeout overrides the package default for how long a socket may stay
	// silent before its Hello. Zero means the default; only tests set it.
	helloTimeout time.Duration

	// draining refuses every new room once set, so a creator is told to come
	// back rather than being seated in a room the shutdown below is about to
	// end anyway. Read and written from outside the hub's own goroutine (there
	// isn't one), so it is atomic rather than mutex-guarded.
	draining atomic.Bool

	// liveGames counts rooms with a game actually running, as opposed to
	// sitting in their lobby. Draining waits for this to reach zero rather
	// than for the room count to, because an empty lobby has nothing a
	// restart costs and waiting for it would make every deploy sit out
	// somebody's abandoned tab.
	liveGames atomic.Int64
}

func newHub(ctx context.Context, cfg Config) *hub {
	maxRooms := cfg.MaxRooms
	if maxRooms <= 0 {
		maxRooms = defaultMaxRooms
	}
	return &hub{
		ctx:             ctx,
		cfg:             cfg,
		maxRooms:        maxRooms,
		seatlessIdleFor: seatlessIdleWindow,
		// One fewer than the cores, so that sockets keep being answered with
		// every search slot full.
		searchSlots: make(chan struct{}, max(1, runtime.GOMAXPROCS(0)-1)),
		newStrategy: bot.New,
		newGame:     rules.NewGame,
		rooms:       map[string]*room{},
		sessions:    map[string]*session{},
		roomsByAddr: map[string]int{},
		joinLimiter: newKeyedLimiter(joinsPerSecond, joinBurst, limiterIdleFor),
		roomLimiter: newKeyedLimiter(addressRoomsPerSecond, addressRoomBurst, limiterIdleFor),
	}
}

// register records a session so a later Hello can resume it.
func (h *hub) register(s *session) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.sessions[s.resumeToken] = s
}

// forget drops every token that resolves to s, for a connection that ended with no
// seat: there is nothing to resume, and keeping it would let connection churn hold
// one closed session per connect for a whole grace window.
func (h *hub) forget(s *session) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.dropTokensLocked(s)
}

func (h *hub) dropTokensLocked(s *session) {
	for _, token := range []string{s.resumeToken, s.resumedWith} {
		if h.sessions[token] == s {
			delete(h.sessions, token)
		}
	}
}

// expireToken drops a resume entry once its grace window has passed, so a
// disconnected player can reclaim their seat until then and the map does not
// grow for every connection ever made. An entry that has since been handed to
// another connection is that connection's to keep.
func (h *hub) expireToken(token string, s *session, after time.Duration) {
	time.AfterFunc(after, func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		if h.sessions[token] == s {
			delete(h.sessions, token)
		}
	})
}

// handOverToken moves a seat's resume entries from prior to next, once a resume has
// been accepted.
//
// The token the client presented stays valid, now for next. The replacement exists
// only in a Welcome the client may never have received: spending the old one here
// would mean one connection lost right after Hello cost the seat. It lasts a grace
// window, the same as a dropped connection's own token.
//
// Everything else prior answered to goes, including its own token if that is not
// what was presented. Two tabs holding one token, from a duplicated tab, therefore
// settle: the one displaced holds a token that is now dead, and is refused rather
// than displacing the other in turn.
func (h *hub) handOverToken(presented string, prior, next *session, after time.Duration) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.dropTokensLocked(prior)
	if presented == "" {
		return
	}
	next.resumedWith = presented
	h.sessions[presented] = next
	h.expireToken(presented, next, after)
}

// resumable returns the prior session for a token, if it is still eligible.
func (h *hub) resumable(token string) (*session, bool) {
	if token == "" {
		return nil, false
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	s, ok := h.sessions[token]
	return s, ok
}

// startBotRoom creates a room already in play against the bot.
//
// The room goroutine starts before anyone is seated, and the seating itself is
// a message. That ordering is what lets the game-ownership invariant be checked
// by reading run(), rather than by reasoning about which writes happened to
// precede a `go` statement.
func (h *hub) startBotRoom(s *session, difficulty bot.Difficulty) error {
	r, err := h.newRegisteredRoom(roomModeBot, s.remoteIP)
	if err != nil {
		return err
	}
	r.send(startBotInput{sess: s, difficulty: difficulty})
	return nil
}

// startLocalRoom creates a same-device room already in play, with one connection
// acting for both sides.
func (h *hub) startLocalRoom(s *session) error {
	r, err := h.newRegisteredRoom(roomModeLocal, s.remoteIP)
	if err != nil {
		return err
	}
	r.send(startLocalInput{sess: s})
	return nil
}

// createRoom opens an empty online room. The room announces its own code once the
// creator is seated, so a client can never receive the code before the seat
// behind it exists.
func (h *hub) createRoom(s *session) error {
	r, err := h.newRegisteredRoom(roomModePvP, s.remoteIP)
	if err != nil {
		return err
	}
	r.send(createInput{sess: s})
	return nil
}

// quickMatch pairs s with the next stranger waiting, or queues it as that
// stranger for whoever asks next.
//
// A match sends both sides their QuickMatchStatus itself, before either
// input reaches the room: the room's own messages — RoomState, then
// GameStarted — are sent from its goroutine afterwards, and doing the status
// sends here first is what guarantees neither of them can arrive still
// claiming "queued". The enqueue path sends its own status for the same
// reason, symmetry, and because the caller has nobody else to hear from.
func (h *hub) quickMatch(s *session) error {
	// Refused before queueing, as a new room is: a lone player queued now would
	// be told to wait for a stranger the shutdown is about to end.
	if h.draining.Load() {
		return errDraining
	}

	h.mu.Lock()
	for _, w := range h.waiting {
		if w == s {
			h.mu.Unlock()
			return errAlreadyQueued
		}
	}
	// Rechecked here because dispatch reads it unlocked. A room seats a session and
	// then dequeues it, so a seat taken after this line is followed by a dequeue
	// that finds the entry added below. The lock order is h.mu then s.mu, and
	// attach lets go of s.mu before taking h.mu.
	if r, _ := s.currentRoom(); r != nil {
		h.mu.Unlock()
		return errAlreadySeated
	}
	// A waiter whose connection ended is skipped, not paired. Its teardown
	// dequeues it, but that runs after the socket has gone, and in that
	// window the queue still names a session nobody is behind; seating it
	// would start a game against an empty chair. One that has taken a seat
	// meanwhile is skipped too: pairing it would pull it out of that room.
	var waiter *session
	for waiter == nil && len(h.waiting) > 0 {
		candidate := h.waiting[0]
		h.waiting = h.waiting[1:]
		if r, _ := candidate.currentRoom(); candidate.ctx.Err() == nil && r == nil {
			waiter = candidate
		}
	}
	if waiter == nil {
		h.waiting = append(h.waiting, s)
		h.mu.Unlock()
		metrics.quickMatchQueued.Add(1)
		s.send(quickMatchStatusMsg(true))
		return nil
	}
	h.mu.Unlock()

	r, err := h.newRegisteredRoom(roomModePvP, s.remoteIP)
	if err != nil {
		// The asker's address is out of rooms, which is no fault of the waiter's.
		if errors.Is(err, errAddressFull) {
			h.requeue(waiter)
			return err
		}
		// The waiter has no dispatch call site of its own to answer this
		// through, being the caller of an earlier message; s is told by
		// session.dispatch's own roomCreateError path instead.
		waiter.send(roomCreateError(waiter.id, err))
		return err
	}

	metrics.quickMatchMatched.Add(1)
	waiter.send(quickMatchStatusMsg(false))
	s.send(quickMatchStatusMsg(false))
	// autoStart carries through createInput because it is a room field the
	// goroutine sets for itself from handleCreate — nothing outside that
	// goroutine ever touches it directly.
	r.send(createInput{sess: waiter, autoStart: true})
	r.send(joinInput{sess: s})
	return nil
}

// requeue puts a session whose pairing fell through back at the head of the queue,
// the place it would have held if the partner had never asked, and tells it so.
func (h *hub) requeue(s *session) {
	h.mu.Lock()
	if h.draining.Load() {
		h.mu.Unlock()
		s.send(errorMsg(codeServerRestarting))
		return
	}
	h.waiting = append([]*session{s}, h.waiting...)
	h.mu.Unlock()
	s.send(quickMatchStatusMsg(true))
}

// isQueued reports whether s is waiting in the pairing queue.
func (h *hub) isQueued(s *session) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.Contains(h.waiting, s)
}

// cancelQuickMatch drops s from the pairing queue if it is there. Idempotent:
// called on a teardown or a room-entry path that may or may not have found it
// queued, and neither is worth a special case at the call site.
func (h *hub) cancelQuickMatch(s *session) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for i, w := range h.waiting {
		if w == s {
			h.waiting = append(h.waiting[:i], h.waiting[i+1:]...)
			metrics.quickMatchCancelled.Add(1)
			return
		}
	}
}

// joinRoom offers a second player to a room. Whether they are seated is the
// room's decision, not the hub's.
func (h *hub) joinRoom(code string, s *session) error {
	h.mu.Lock()
	r, ok := h.rooms[code]
	h.mu.Unlock()
	if !ok {
		return errRoomNotFound
	}
	if !r.send(joinInput{sess: s}) {
		return errRoomNotFound
	}
	return nil
}

// newRegisteredRoom allocates a code, registers the room and starts it.
//
// mode is known here, before the room goroutine has processed a single input,
// because it is the hub method called that decides it. Counting the room live
// from this point rather than from the seating handlers is deliberately generous:
// a room that fails to seat its creator still held a goroutine and a registry
// entry for a moment, and the gauge should say so.
//
// The ceiling, the code draw and the registration share one critical
// section, so two creators racing for the last slot cannot both get it and
// two that happen to draw the same code cannot both be handed it.
func (h *hub) newRegisteredRoom(mode, addr string) (*room, error) {
	if h.draining.Load() {
		return nil, errDraining
	}

	h.mu.Lock()
	defer h.mu.Unlock()

	if len(h.rooms) >= h.maxRooms {
		return nil, errServerFull
	}
	if h.roomsByAddr[addr] >= maxRoomsPerAddress {
		return nil, errAddressFull
	}
	code, err := h.unusedCodeLocked()
	if err != nil {
		return nil, err
	}
	r := newRoom(h, code, mode)
	r.addr = addr
	h.rooms[code] = r
	h.roomsByAddr[addr]++

	metrics.roomsTotal.Add(mode, 1)
	metrics.roomsLive.Add(mode, 1)

	go r.run()
	return r, nil
}

// roomCount is how many rooms are live right now: lobbies and running games
// alike.
func (h *hub) roomCount() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.rooms)
}

// startDraining stops the hub from seating any new room, and releases everybody
// waiting for a quick match, who can no longer be paired. Existing rooms are
// untouched here — telling them to stop is the caller's job, once it has
// decided how long to wait for the ones with a game running.
func (h *hub) startDraining() {
	h.mu.Lock()
	h.draining.Store(true)
	waiting := h.waiting
	h.waiting = nil
	h.mu.Unlock()

	for _, s := range waiting {
		s.send(errorMsg(codeServerRestarting))
	}
}

// isDraining reports whether startDraining has been called, which is what
// /readyz answers with.
func (h *hub) isDraining() bool { return h.draining.Load() }

// liveGameCount is how many rooms currently have a game running, as opposed
// to sitting in their lobby.
func (h *hub) liveGameCount() int64 { return h.liveGames.Load() }

// gameStarted and gameFinished keep liveGameCount accurate. A room calls
// gameStarted when its game is built and gameFinished exactly once for every
// gameStarted, including when the room is cancelled mid-game rather than
// finishing normally, which is why room.run's teardown carries its own call
// rather than relying on broadcastGameOver alone.
func (h *hub) gameStarted()  { h.liveGames.Add(1) }
func (h *hub) gameFinished() { h.liveGames.Add(-1) }

// evict removes a finished room. Called by the room goroutine as it exits, so
// a code is reusable the moment its game is done.
func (h *hub) evict(r *room) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.rooms, r.code)
	if h.roomsByAddr[r.addr]--; h.roomsByAddr[r.addr] <= 0 {
		delete(h.roomsByAddr, r.addr)
	}
}

// unusedCodeLocked draws a room code nobody holds. The caller holds h.mu.
//
// crypto/rand, not math/rand: a predictable code lets someone walk into a
// stranger's private game, which is a guessing attack on a 6-character secret
// rather than a fairness question.
func (h *hub) unusedCodeLocked() (string, error) {
	for range codeAttempts {
		if code := randomCode(); h.rooms[code] == nil {
			return code, nil
		}
	}
	return "", errNoRoomCode
}

// randomCode draws a uniformly distributed room code.
//
// Rejection sampling rather than a modulo: 256 is not a multiple of 31, so
// `b % 31` would make the first eight letters 12% more likely than the rest.
// The bias is small, but the cost of removing it is one comparison, and it
// lets the entropy claim above be stated without an asterisk.
func randomCode() string {
	const limit = 256 - (256 % len(roomCodeAlphabet)) // 248

	out := make([]byte, 0, roomCodeLen)
	buf := make([]byte, roomCodeLen)
	for len(out) < roomCodeLen {
		// rand.Read from crypto/rand cannot fail; it panics internally instead.
		_, _ = rand.Read(buf)
		for _, b := range buf {
			if int(b) >= limit {
				continue // would bias the low letters
			}
			out = append(out, roomCodeAlphabet[int(b)%len(roomCodeAlphabet)])
			if len(out) == roomCodeLen {
				break
			}
		}
	}
	return string(out)
}

// shutdown tells every live room to stop, so clients learn why rather than
// finding the socket gone.
//
// A quick-match waiter needs nothing extra here: it registered with the hub
// the moment its Hello landed, same as any other connected session, so the
// loop below already reaches it.
func (h *hub) shutdown() {
	h.mu.Lock()
	rooms := make([]*room, 0, len(h.rooms))
	for _, r := range h.rooms {
		rooms = append(rooms, r)
	}
	// A set, because a resumed connection answers to two tokens.
	sessions := make(map[*session]struct{}, len(h.sessions))
	for _, s := range h.sessions {
		sessions[s] = struct{}{}
	}
	h.waiting = nil
	h.mu.Unlock()

	for s := range sessions {
		s.send(errorMsg(codeServerRestarting))
	}
	for _, r := range rooms {
		r.cancel()
	}
}
