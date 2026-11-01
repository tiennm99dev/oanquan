// The pure half of the client: what each server message does to the model, and
// the arithmetic of each step on its own.

import { describe, expect, it, vi } from 'vitest';
import { create } from '@bufbuild/protobuf';
import {
	GameMode,
	RejectReason,
	Seat,
	ServerMessageSchema,
	StepKind
} from '../src/lib/proto/oanquan/v1/game_pb.js';
import {
	CHAT_WINDOW,
	enabledSquares,
	initialState,
	reduce,
	withoutGame
} from '../src/lib/game/reducer.js';
import { advanceHand, applyStep } from '../src/lib/game/replay.js';

/**
 * @param {string} kind
 * @param {object} value
 */
function msg(kind, value) {
	return create(ServerMessageSchema, { payload: { case: kind, value } });
}

const OPENING = {
	small: [0, 5, 5, 5, 5, 5, 0, 5, 5, 5, 5, 5],
	hasQuan: [true, true],
	captured: [0, 0],
	debt: [0, 0],
	toMove: Seat.A,
	legalSquares: [1, 2, 3, 4, 5]
};

/** @param {object} [fields] */
function started(fields = {}) {
	return reduce(
		initialState(),
		msg('gameStarted', {
			mode: GameMode.ONLINE,
			yourSeat: Seat.A,
			position: OPENING,
			turnSeq: 1,
			players: [],
			...fields
		})
	);
}

describe('applyStep', () => {
	const board = { ...OPENING, captured: [12, 8], debt: [0, 0] };

	/** @param {object} fields */
	const step = (fields) => ({ square: 0, count: 0, quan: false, seat: 0, borrowed: 0, atMs: 0, ...fields });

	it('LIFT empties the square', () => {
		const next = applyStep(board, step({ kind: StepKind.LIFT, square: 3, count: 5 }));
		expect(next.small[3]).toBe(0);
	});

	it('DROP adds one stone', () => {
		const next = applyStep(board, step({ kind: StepKind.DROP, square: 3, count: 1 }));
		expect(next.small[3]).toBe(6);
	});

	it('CAPTURE empties the square and pays the taker its stones', () => {
		const next = applyStep(
			board,
			step({ kind: StepKind.CAPTURE, square: 8, count: 5, seat: Seat.B })
		);
		expect(next.small[8]).toBe(0);
		expect(next.captured).toEqual([12, 13]);
		expect(next.hasQuan).toEqual([true, true]);
	});

	it('CAPTURE with a quan stone pays ten more and takes the stone off the right square', () => {
		const onSix = applyStep(
			{ ...board, small: [0, 0, 0, 0, 0, 0, 7, 0, 0, 0, 0, 0] },
			step({ kind: StepKind.CAPTURE, square: 6, count: 7, quan: true, seat: Seat.A })
		);
		expect(onSix.small[6]).toBe(0);
		expect(onSix.captured).toEqual([29, 8]);
		expect(onSix.hasQuan).toEqual([true, false]);

		const onZero = applyStep(
			board,
			step({ kind: StepKind.CAPTURE, square: 0, count: 0, quan: true, seat: Seat.B })
		);
		expect(onZero.hasQuan).toEqual([false, true]);
		expect(onZero.captured).toEqual([12, 18]);
	});

	it('SPREAD takes a stone from the spreader when nothing is borrowed', () => {
		const next = applyStep(board, step({ kind: StepKind.SPREAD, square: 7, count: 1, seat: Seat.B }));
		expect(next.small[7]).toBe(6);
		expect(next.captured).toEqual([12, 7]);
		expect(next.debt).toEqual([0, 0]);
	});

	it('SPREAD takes a borrowed stone from the opponent and adds to the debt', () => {
		const next = applyStep(
			board,
			step({ kind: StepKind.SPREAD, square: 1, count: 1, seat: Seat.A, borrowed: 1 })
		);
		expect(next.small[1]).toBe(6);
		expect(next.captured).toEqual([12, 7]);
		expect(next.debt).toEqual([1, 0]);
	});

	it('does not mutate the board it was given', () => {
		const frozen = structuredClone(board);
		applyStep(board, step({ kind: StepKind.CAPTURE, square: 6, count: 1, quan: true, seat: Seat.A }));
		expect(board).toEqual(frozen);
	});

	it('leaves the board alone for a kind this build does not know', () => {
		expect(applyStep(board, step({ kind: 99 }))).toBe(board);
	});
});

describe('advanceHand', () => {
	it('picks up on a lift and lets go one stone per drop', () => {
		let hand = advanceHand(null, { kind: StepKind.LIFT, square: 1, count: 2 });
		expect(hand).toEqual({ square: 1, count: 2 });
		hand = advanceHand(hand, { kind: StepKind.DROP, square: 2, count: 1 });
		expect(hand).toEqual({ square: 2, count: 1 });
		hand = advanceHand(hand, { kind: StepKind.DROP, square: 3, count: 1 });
		expect(hand).toEqual({ square: 3, count: 0 });
	});

	it('is empty once stones are being captured', () => {
		const hand = { square: 3, count: 0 };
		expect(advanceHand(hand, { kind: StepKind.CAPTURE, square: 5, count: 3 })).toBeNull();
	});
});

describe('the server list and nothing else decides what is enabled', () => {
	it('derives nothing: stones on the board with an empty list enable nothing', () => {
		const state = started({ position: { ...OPENING, legalSquares: [] } });
		expect(state.board?.small[3]).toBe(5);
		expect(enabledSquares(state)).toEqual([]);
	});

	it('takes the list as it stands', () => {
		const state = started({ position: { ...OPENING, legalSquares: [3] } });
		expect(enabledSquares(state)).toEqual([3]);
	});

	it('enables nothing on the other side’s turn', () => {
		expect(enabledSquares(started({ yourSeat: Seat.B }))).toEqual([]);
	});

	it('enables whichever side is on turn in same-device mode', () => {
		const state = started({
			mode: GameMode.LOCAL,
			yourSeat: Seat.UNSPECIFIED,
			position: { ...OPENING, toMove: Seat.B, legalSquares: [7, 8] }
		});
		expect(enabledSquares(state)).toEqual([7, 8]);
	});

	it('enables nothing while a move is unanswered', () => {
		expect(enabledSquares({ ...started(), moveSent: true })).toEqual([]);
	});

	it('enables nothing once the game is over', () => {
		expect(enabledSquares({ ...started(), phase: 'over' })).toEqual([]);
	});
});

describe('messages', () => {
	it('keeps the name the server accepted', () => {
		const state = reduce(initialState(), msg('welcome', { acceptedNickname: 'Minh' }));
		expect(state.nickname).toBe('Minh');
	});

	it('puts a room in the lobby, and leaves a game where it is', () => {
		const room = { roomCode: 'K7M2QP', maxPlayers: 2, minPlayers: 2, graceMs: 30_000, players: [] };
		expect(reduce(initialState(), msg('roomState', room)).phase).toBe('lobby');
		expect(reduce(started(), msg('roomState', { ...room, gameInProgress: true })).phase).toBe(
			'playing'
		);
		expect(reduce({ ...started(), phase: 'over' }, msg('roomState', room)).phase).toBe('over');
	});

	it('drops a room when the server puts the player back in the queue', () => {
		const room = { roomCode: 'K7M2QP', maxPlayers: 2, minPlayers: 2, players: [] };
		const inRoom = reduce(initialState(), msg('roomState', room));
		const state = reduce(inRoom, msg('quickMatchStatus', { queued: true }));
		expect(state.queued).toBe(true);
		expect(state.phase).toBe('idle');
		expect(state.roomCode).toBe('');
	});

	it('gives up a place in the queue when a new connection says hello', () => {
		const queued = reduce(initialState(), msg('quickMatchStatus', { queued: true }));
		expect(reduce(queued, msg('welcome', { acceptedNickname: 'Minh' })).queued).toBe(false);
	});

	it('leaves a stale board for the lobby when the room says no game is running', () => {
		const room = { roomCode: 'K7M2QP', maxPlayers: 2, minPlayers: 2, players: [] };
		const state = reduce(started(), msg('roomState', { ...room, gameInProgress: false }));
		expect(state.phase).toBe('lobby');
		expect(state.board).toBeNull();
		expect(state.roomCode).toBe('K7M2QP');
	});

	it('keeps playing out a finished game whose result is already queued', () => {
		const room = { roomCode: 'K7M2QP', maxPlayers: 2, minPlayers: 2, players: [] };
		const over = reduce(started(), msg('gameOver', { winner: Seat.A }));
		const state = reduce(over, msg('roomState', { ...room, gameInProgress: false }));
		expect(state.phase).toBe('playing');
		expect(state.board).not.toBeNull();
		expect(state.queue).toHaveLength(1);
	});

	it('refuses a malformed position at the boundary', () => {
		expect(() =>
			reduce(
				initialState(),
				msg('gameStarted', { position: { ...OPENING, small: [1, 2, 3] }, players: [] })
			)
		).toThrow('malformed position');
		expect(() => reduce(initialState(), msg('gameStarted', { players: [] }))).toThrow(
			'malformed position'
		);
	});

	it('keeps a store usable when a malformed frame is refused', async () => {
		const { createGameStore } = await import('../src/lib/stores/game.svelte.js');
		const store = createGameStore({ reducedMotion: () => true, hidden: () => false });
		store.apply(msg('gameStarted', { position: OPENING, turnSeq: 4, players: [] }));

		const log = vi.spyOn(console, 'error').mockImplementation(() => {});
		store.apply(msg('gameStarted', { position: { ...OPENING, small: [] }, turnSeq: 5, players: [] }));

		expect(log).toHaveBeenCalledOnce();
		expect(store.state.turnSeq).toBe(4);
		log.mockRestore();
	});

	it('reports why a move was refused and turns input back on', () => {
		const state = reduce(
			{ ...started(), moveSent: true },
			msg('moveRejected', { reason: RejectReason.STALE_TURN, turnSeq: 2 })
		);
		expect(state.moveSent).toBe(false);
		expect(state.rejection).toBe('Lượt vừa chuyển đi, nước này chưa được tính.');
	});

	it('takes a new deadline as soon as it arrives, and queues the turn', () => {
		const state = reduce(
			started({ deadlineUnixMs: 1000n, turnLimitMs: 30_000 }),
			msg('turnPlayed', {
				position: OPENING,
				deadlineUnixMs: 5000n,
				turnSeq: 2,
				steps: []
			})
		);
		expect(state.deadlineMs).toBe(5000);
		expect(state.turnSeq).toBe(1);
		expect(state.queue).toHaveLength(1);
	});

	it('ends the membership of the room on a code that closes it, and says why', () => {
		const inRoom = reduce(
			started(),
			msg('roomState', { roomCode: 'K7M2QP', maxPlayers: 2, minPlayers: 2, players: [] })
		);
		for (const code of ['room_idle_closed', 'session_not_resumable', 'internal_error']) {
			const state = reduce(inRoom, msg('error', { code }));
			expect(state.phase).toBe('idle');
			expect(state.roomCode).toBe('');
			expect(state.board).toBeNull();
			expect(state.error).not.toBeNull();
		}
	});

	it('stays in the room on any other refusal', () => {
		const state = reduce(started(), msg('error', { code: 'too_fast' }));
		expect(state.phase).toBe('playing');
		expect(state.error).toBe('Thao tác quá nhanh. Đợi một chút rồi thử lại.');
	});

	it('leaves the queue on a refusal that ends it', () => {
		const queued = reduce(initialState(), msg('quickMatchStatus', { queued: true }));
		expect(queued.queued).toBe(true);
		expect(reduce(queued, msg('error', { code: 'server_full' })).queued).toBe(false);
		expect(reduce(queued, msg('error', { code: 'too_fast' })).queued).toBe(true);
	});

	it('keeps the room and the conversation when a game is cleared', () => {
		let state = reduce(
			started(),
			msg('roomState', { roomCode: 'K7M2QP', maxPlayers: 2, minPlayers: 2, players: [] })
		);
		state = reduce(state, msg('chatMessage', { author: 'Lan', text: 'chào', sentUnixMs: 1n }));
		const cleared = withoutGame(state);

		expect(cleared.board).toBeNull();
		expect(cleared.roomCode).toBe('K7M2QP');
		expect(cleared.chat).toHaveLength(1);
	});
});

describe('chat', () => {
	it('trims to the server window, while the running count keeps rising', () => {
		let state = initialState();
		for (let i = 0; i < CHAT_WINDOW + 5; i += 1) {
			state = reduce(state, msg('chatMessage', { text: `${i}`, sentUnixMs: BigInt(i) }));
		}
		expect(state.chat).toHaveLength(CHAT_WINDOW);
		expect(state.chat[0].text).toBe('5');
		expect(state.chatCount).toBe(CHAT_WINDOW + 5);
	});

	it('keeps the key of a line a history replay sends again', () => {
		let state = reduce(
			initialState(),
			msg('chatMessage', { playerId: 'p1', text: 'chào', sentUnixMs: 7n })
		);
		const key = state.chat[0].n;
		state = reduce(
			state,
			msg('chatHistory', {
				messages: [
					{ playerId: 'p1', text: 'chào', sentUnixMs: 7n },
					{ playerId: 'p2', text: 'mới', sentUnixMs: 8n }
				]
			})
		);
		expect(state.chat[0].n).toBe(key);
		expect(state.chat[1].n).not.toBe(key);
		expect(state.chatCount).toBe(2);
	});
});
