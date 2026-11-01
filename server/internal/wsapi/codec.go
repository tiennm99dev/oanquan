package wsapi

import (
	"errors"
	"fmt"

	"github.com/coder/websocket"
	pb "github.com/tiennm99dev/oanquan/server/gen/oanquan/v1"
	"google.golang.org/protobuf/proto"
)

// ProtocolVersion is the version this build speaks, sent in Welcome and
// expected in Hello.
//
// It is a whole-protocol number, not a per-message one: the wire contract only
// ever grows by addition, so a client and server that agree on this integer
// agree on everything they both know how to decode. Bump it when a change
// would make an older client misread a frame rather than merely ignore an
// unknown field.
const ProtocolVersion uint32 = 1

// maxFrameBytes caps what a client may send.
//
// The largest legitimate client frame is a chat line of 200 runes, well under
// 1 KiB. 4 KiB leaves room for the protocol to grow while still making a
// memory-exhaustion attempt fail at the socket rather than in the decoder.
const maxFrameBytes = 4096

// ErrNotBinary rejects text frames. The protocol is protobuf over binary
// frames only; a text frame means the peer is speaking something else, and
// guessing at it is how a parser becomes an attack surface.
var ErrNotBinary = errors.New("wsapi: expected a binary frame")

// Encode marshals a server message for the wire.
func Encode(m *pb.ServerMessage) ([]byte, error) {
	raw, err := proto.Marshal(m)
	if err != nil {
		return nil, fmt.Errorf("wsapi: encode: %w", err)
	}
	return raw, nil
}

// Decode parses a client frame.
//
// typ is checked here rather than at the call site so every entry point gets
// the same rejection.
func Decode(typ websocket.MessageType, raw []byte) (*pb.ClientMessage, error) {
	if typ != websocket.MessageBinary {
		return nil, ErrNotBinary
	}
	var m pb.ClientMessage
	if err := proto.Unmarshal(raw, &m); err != nil {
		return nil, fmt.Errorf("wsapi: decode: %w", err)
	}
	return &m, nil
}

// Message-building helpers. Every server message is constructed through one of
// these, so the oneof wrapper is written once per variant instead of at each
// call site.

func welcomeMsg(sessionID, resumeToken, nickname string) *pb.ServerMessage {
	return &pb.ServerMessage{Payload: &pb.ServerMessage_Welcome{Welcome: &pb.Welcome{
		SessionId:        sessionID,
		ResumeToken:      resumeToken,
		ProtocolVersion:  ProtocolVersion,
		AcceptedNickname: nickname,
	}}}
}

// moveRejectedMsg always carries the server's current sequence, so a client can
// resynchronise from the refusal instead of waiting for the next turn.
func moveRejectedMsg(reason pb.RejectReason, turnSeq uint32) *pb.ServerMessage {
	return &pb.ServerMessage{Payload: &pb.ServerMessage_MoveRejected{
		MoveRejected: &pb.MoveRejected{Reason: reason, TurnSeq: turnSeq},
	}}
}

// errorMsg carries a UI key, never prose and never an internal error string.
// The Vietnamese copy lives in the frontend so all wording stays in one place,
// and a raw error would leak server internals to anyone with a socket.
func errorMsg(code errCode) *pb.ServerMessage {
	return &pb.ServerMessage{Payload: &pb.ServerMessage_Error{
		Error: &pb.ServerError{Code: string(code), Message: string(code)},
	}}
}

func pongMsg(clientTimeMs, serverTimeMs int64) *pb.ServerMessage {
	return &pb.ServerMessage{Payload: &pb.ServerMessage_Pong{
		Pong: &pb.Pong{ClientTimeMs: clientTimeMs, ServerTimeMs: serverTimeMs},
	}}
}

func quickMatchStatusMsg(queued bool) *pb.ServerMessage {
	return &pb.ServerMessage{Payload: &pb.ServerMessage_QuickMatchStatus{
		QuickMatchStatus: &pb.QuickMatchStatus{Queued: queued},
	}}
}
