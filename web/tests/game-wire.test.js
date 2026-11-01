// Cross-language wire check.
//
// These fixtures are binary messages produced by the Go server's own test suite
// (server/internal/wire/fixtures_test.go, regenerated with `-update`). Decoding
// them here proves the two generated clients agree on the actual bytes: a
// JS-only round trip would only prove this runtime is self-consistent, which is
// exactly the failure mode that ships a broken client.

import { readFileSync, readdirSync } from 'node:fs';
import { join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { describe, expect, it } from 'vitest';
import { fromBinary } from '@bufbuild/protobuf';
import {
	ClientMessageSchema,
	Direction,
	Difficulty,
	GameEndReason,
	GameMode,
	RejectReason,
	Seat,
	ServerMessageSchema,
	StepKind
} from '../src/lib/proto/oanquan/v1/game_pb.js';

const fixtureDir = fileURLToPath(new URL('../../proto/testdata', import.meta.url));

const fixtures = readdirSync(fixtureDir).filter((f) => f.endsWith('.bin'));

/**
 * What each fixture must decode to. Listing them is the point: a fixture added
 * on the Go side with no entry here fails the count check below rather than
 * being silently skipped.
 */
const EXPECTED_CASES = {
	client_cancel_quick_match: 'cancelQuickMatch',
	client_create_room: 'createRoom',
	client_hello: 'hello',
	client_join_room: 'joinRoom',
	client_leave_room: 'leaveRoom',
	client_ping: 'ping',
	client_play_move: 'playMove',
	client_quick_match: 'quickMatch',
	client_send_chat: 'sendChat',
	client_set_ready: 'setReady',
	client_start_bot_game: 'startBotGame',
	client_start_game: 'startGame',
	client_start_local_game: 'startLocalGame',
	server_chat_history: 'chatHistory',
	server_chat_message: 'chatMessage',
	server_error: 'error',
	server_game_over: 'gameOver',
	server_game_over_draw: 'gameOver',
	server_game_over_forfeit: 'gameOver',
	server_game_started: 'gameStarted',
	server_game_started_local: 'gameStarted',
	server_move_rejected: 'moveRejected',
	server_pong: 'pong',
	server_quick_match_status: 'quickMatchStatus',
	server_room_state: 'roomState',
	server_turn_played: 'turnPlayed',
	server_welcome: 'welcome'
};

/**
 * Decode a fixture by name, choosing the schema from its client_/server_ prefix.
 * @param {string} name
 * @returns {import('../src/lib/proto/oanquan/v1/game_pb.js').ClientMessage
 *   | import('../src/lib/proto/oanquan/v1/game_pb.js').ServerMessage}
 */
function decode(name) {
	const bytes = readFileSync(join(fixtureDir, `${name}.bin`));
	const schema = name.startsWith('client_') ? ClientMessageSchema : ServerMessageSchema;
	return fromBinary(schema, bytes);
}

describe('generated wire types', () => {
	it('has an expectation for every fixture, and a fixture for every expectation', () => {
		expect(fixtures.map((f) => f.replace(/\.bin$/, '')).sort()).toEqual(
			Object.keys(EXPECTED_CASES).sort()
		);
	});

	// Every arm must decode to a named case. An arm whose payload is empty on the
	// wire still has to be distinguishable, so an undefined case here means the
	// oneof tag was lost, not that the message was empty.
	it.each(Object.entries(EXPECTED_CASES))('decodes %s to %s', (name, expected) => {
		expect(decode(name).payload.case).toBe(expected);
	});

	it('preserves Vietnamese diacritics through UTF-8', () => {
		const msg = decode('server_welcome');
		expect(msg.payload.value.acceptedNickname).toBe('Người chơi ẩn danh');
		const chat = decode('client_send_chat');
		expect(chat.payload.value.text).toBe('Chào bạn, ván này khó thật!');
	});

	// int64 is a bigint in this runtime. Reading it as a Number would silently
	// lose precision, so the type itself is the assertion.
	it('reads int64 timestamps as bigint', () => {
		const msg = decode('server_pong');
		expect(msg.payload.value.clientTimeMs).toBe(1756998000123n);
		expect(msg.payload.value.serverTimeMs).toBe(1756998000456n);
	});

	it('agrees with Go on the client messages', () => {
		const move = decode('client_play_move').payload.value;
		expect(move.square).toBe(9);
		expect(move.direction).toBe(Direction.CW);
		expect(move.turnSeq).toBe(4242);
		expect(decode('client_start_bot_game').payload.value.difficulty).toBe(Difficulty.HARD);
	});

	it('keeps the zero squares of a position, in order', () => {
		const started = decode('server_game_started').payload.value;
		expect(started.mode).toBe(GameMode.ONLINE);
		expect(started.yourSeat).toBe(Seat.A);
		expect(started.position.small).toEqual([3, 1, 0, 0, 2, 0, 7, 4, 0, 1, 0, 6]);
		expect(started.position.hasQuan).toEqual([false, true]);
		expect(started.position.captured).toEqual([17, 15]);
		expect(started.position.debt).toEqual([0, 4]);
		expect(started.position.toMove).toBe(Seat.B);
		expect(started.position.legalSquares).toEqual([7, 9, 11]);
		expect(started.deadlineUnixMs).toBe(1756998020000n);
		expect(started.turnLimitMs).toBe(30000);
	});

	it('says same-device mode by leaving the seat and the clock unset', () => {
		const started = decode('server_game_started_local').payload.value;
		expect(started.mode).toBe(GameMode.LOCAL);
		expect(started.yourSeat).toBe(Seat.UNSPECIFIED);
		expect(started.deadlineUnixMs).toBe(0n);
		expect(started.turnLimitMs).toBe(0);
	});

	it('carries one of each step kind, with a captured quan and a borrow', () => {
		const turn = decode('server_turn_played').payload.value;
		expect(turn.auto).toBe(true);
		expect(turn.steps.map((s) => s.kind)).toEqual([
			StepKind.LIFT,
			StepKind.DROP,
			StepKind.CAPTURE,
			StepKind.CAPTURE,
			StepKind.SPREAD,
			StepKind.SPREAD
		]);
		expect(turn.steps[2]).toMatchObject({ square: 6, count: 7, quan: true, seat: Seat.A });
		expect(turn.steps[5]).toMatchObject({ square: 8, borrowed: 1, seat: Seat.B, atMs: 1510 });
		expect(turn.animationMs).toBe(1600);
	});

	it('carries the verdict in the winner, not in the nets', () => {
		const forfeit = decode('server_game_over_forfeit').payload.value;
		expect(forfeit.reason).toBe(GameEndReason.OPPONENT_LEFT);
		expect(forfeit.winner).toBe(Seat.B);
		expect(forfeit.a.net).toBeGreaterThan(forfeit.b.net);

		const draw = decode('server_game_over_draw').payload.value;
		expect(draw.winner).toBe(Seat.UNSPECIFIED);
		expect(draw.a.net).toBe(30);
		expect(draw.b.net).toBe(30);
		expect(draw.uncounted).toBe(10);
	});

	it('adds up to 70 with the stones that belong to nobody', () => {
		for (const name of ['server_game_over', 'server_game_over_draw', 'server_game_over_forfeit']) {
			const over = decode(name).payload.value;
			expect(over.a.net + over.b.net + over.uncounted).toBe(70);
		}
	});

	it('agrees with Go on the remaining enums and room fields', () => {
		expect(decode('server_move_rejected').payload.value.reason).toBe(RejectReason.STALE_TURN);
		expect(decode('server_move_rejected').payload.value.turnSeq).toBe(2);

		const room = decode('server_room_state').payload.value;
		expect(room.maxPlayers).toBe(2);
		expect(room.players[0]).toMatchObject({ playerId: 'p1', isMe: true, isOwner: true });
		expect(room.players[1]).toMatchObject({ playerId: 'p2', ready: true, connected: false });

		const history = decode('server_chat_history').payload.value.messages;
		expect(history).toHaveLength(3);
		expect(history[0].fromMe).toBe(true);
		// An author who has left carries no name, which is how the client knows to
		// label the line rather than attribute it.
		expect(history[2].author).toBe('');
		expect(typeof history[0].sentUnixMs).toBe('bigint');
	});
});
