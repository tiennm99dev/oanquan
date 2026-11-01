package wsapi

import (
	pb "github.com/tiennm99dev/oanquan/server/gen/oanquan/v1"
	"github.com/tiennm99dev/oanquan/server/internal/bot"
	"github.com/tiennm99dev/oanquan/server/internal/rules"
)

// Room input messages. Everything that can change a room or a game arrives as
// one of these on room.inputs, which is what makes the game safe without a lock:
// the room goroutine is its only reader.

// createInput, startBotInput and startLocalInput seat the first player. Seating
// is a message rather than a direct write so that every touch of room state
// happens on the room goroutine, which makes the ownership invariant provable by
// reading run() rather than by reasoning about which writes happened before
// `go r.run()`.
type createInput struct {
	sess *session
	// autoStart marks a room a quick match opened rather than a player asking
	// for a code: once both seats are filled and connected, the room begins its
	// own first game instead of waiting on readiness and StartGame.
	autoStart bool
}

type startBotInput struct {
	sess       *session
	difficulty bot.Difficulty
}

type startLocalInput struct {
	sess *session
}

type joinInput struct {
	sess *session
}

// moveInput carries the connection that sent it, not a seat it claims. A room
// code is a shared secret, pasted into group chats by design, so holding one
// must not be enough to act as a player who is already seated. The room decides
// which side the connection may act for.
type moveInput struct {
	sess      *session
	square    uint32
	direction pb.Direction
	turnSeq   uint32
}

// lobbyAction is one thing a player does to the room rather than to a game.
type lobbyAction uint8

const (
	lobbyReady lobbyAction = iota
	lobbyStart
	lobbyLeave
)

// lobbyInput is one lobby action. They share a type because they share every
// authorization step: the seat, the room's mode, and whether a game is running.
type lobbyInput struct {
	sess   *session
	player playerID
	action lobbyAction
	// ready is the value a lobbyReady is setting. Explicit rather than a toggle:
	// a toggle applied to a state the client is a frame behind on sets the
	// opposite of what the player clicked.
	ready bool
}

// chatInput is one line of text from a seated player. It carries the connection,
// not just the seat it claims, for the same reason moveInput does: a connection
// the room has retired must not be able to speak as the seat it used to hold.
type chatInput struct {
	sess   *session
	player playerID
	text   string
}

type disconnectInput struct {
	player playerID
	// sess identifies which connection dropped. A player who already reconnected
	// has a different session, and that stale notice must not evict the seat the
	// new connection just took.
	sess *session
}

type resumeInput struct {
	player playerID
	sess   *session
	// prior is the connection being replaced. The room retires it only once it
	// has decided the resume is allowed, because closing it on a refusal would
	// end the very game the client was trying to rejoin.
	prior *session
	// token is what the client presented, which stays valid until it has had time
	// to learn the new connection's own.
	token string
}

// botMoveInput is what the worker chose. It is dropped when the game has moved
// on since turnSeq.
type botMoveInput struct {
	move    rules.Move
	turnSeq uint32
}

// botFailedInput reports that the worker panicked. The worker cannot tell the
// seats itself, because they belong to the room goroutine.
type botFailedInput struct{}
