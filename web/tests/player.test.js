// The replay player owns time, and nothing else. These drive it with Vitest's
// fake clock, so "offsets are honoured" means a step is on the board at its
// offset and not one millisecond before.

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { create } from '@bufbuild/protobuf';
import {
	Direction,
	GameEndReason,
	GameMode,
	Seat,
	ServerMessageSchema,
	StepKind
} from '../src/lib/proto/oanquan/v1/game_pb.js';
import { createGameStore } from '../src/lib/stores/game.svelte.js';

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

function started() {
	return msg('gameStarted', {
		mode: GameMode.LOCAL,
		yourSeat: Seat.UNSPECIFIED,
		position: OPENING,
		turnSeq: 1,
		players: []
	});
}

/**
 * Lifts `square` and sows two stones along it: a short turn with known offsets.
 * @param {number} turnSeq
 * @param {number} [square]
 * @param {number} [nextToMove]
 */
function turn(turnSeq, square = 1, nextToMove = Seat.B) {
	const small = [...OPENING.small];
	small[square] = 3;
	small[square + 1] += 1;
	small[square + 2] += 1;
	return msg('turnPlayed', {
		seat: Seat.A,
		square,
		direction: Direction.CCW,
		steps: [
			{ kind: StepKind.LIFT, square, count: 5, atMs: 0 },
			{ kind: StepKind.DROP, square: square + 1, count: 1, atMs: 300 },
			{ kind: StepKind.DROP, square: square + 2, count: 1, atMs: 520 }
		],
		animationMs: 740,
		position: { ...OPENING, small, toMove: nextToMove, legalSquares: [7] },
		turnSeq
	});
}

const OVER = msg('gameOver', {
	reason: GameEndReason.BOTH_QUAN_CAPTURED,
	winner: Seat.A,
	a: { captured: 40, row: 0, debt: 0, net: 40 },
	b: { captured: 28, row: 0, debt: 0, net: 28 },
	uncounted: 2
});

function moving() {
	return createGameStore({ reducedMotion: () => false, hidden: () => false });
}

beforeEach(() => {
	vi.useFakeTimers();
});

afterEach(() => {
	vi.useRealTimers();
});

describe('playing one turn', () => {
	it('applies each step at its offset and not before', () => {
		const store = moving();
		store.apply(started());
		store.apply(turn(2));

		// The lift is at offset 0, so it lands as soon as the message does.
		expect(store.animating).toBe(true);
		expect(store.state.board?.small[1]).toBe(0);
		expect(store.state.board?.small[2]).toBe(5);

		vi.advanceTimersByTime(299);
		expect(store.state.board?.small[2]).toBe(5);
		vi.advanceTimersByTime(1);
		expect(store.state.board?.small[2]).toBe(6);
		expect(store.state.board?.small[3]).toBe(5);

		vi.advanceTimersByTime(220);
		expect(store.state.board?.small[3]).toBe(6);
	});

	it('holds the snapshot, the turn number and the legal squares until it ends', () => {
		const store = moving();
		store.apply(started());
		store.apply(turn(2));

		vi.advanceTimersByTime(739);
		expect(store.animating).toBe(true);
		expect(store.state.turnSeq).toBe(1);
		expect(store.state.board?.toMove).toBe(Seat.A);
		expect(store.enabledSquares).toEqual([]);

		vi.advanceTimersByTime(1);
		expect(store.animating).toBe(false);
		expect(store.state.turnSeq).toBe(2);
		expect(store.state.board?.small[1]).toBe(3);
		expect(store.state.board?.toMove).toBe(Seat.B);
		expect(store.enabledSquares).toEqual([7]);
	});

	it('overwrites the board with the snapshot even if the steps disagree with it', () => {
		const store = moving();
		store.apply(started());
		const liar = turn(2);
		if (liar.payload.case !== 'turnPlayed') throw new Error('unreachable');
		const position = liar.payload.value.position;
		if (position) position.small[9] = 42;
		store.apply(liar);

		vi.advanceTimersByTime(740);
		expect(store.state.board?.small[9]).toBe(42);
	});

	it('tells the replay layer each step, and how long it has', () => {
		const store = moving();
		store.apply(started());
		store.apply(turn(2));

		expect(store.player.cue).toMatchObject({ kind: StepKind.LIFT, square: 1, durationMs: 300 });
		expect(store.player.hand).toEqual({ square: 1, count: 5 });

		vi.advanceTimersByTime(300);
		expect(store.player.cue).toMatchObject({ kind: StepKind.DROP, square: 2, durationMs: 220 });
		expect(store.player.hand).toEqual({ square: 2, count: 4 });

		vi.advanceTimersByTime(440);
		expect(store.player.cue).toBeNull();
		expect(store.player.hand).toBeNull();
	});

	it('catches up in one go when a throttled timer fires late', () => {
		const store = moving();
		store.apply(started());
		store.apply(turn(2));

		// Moves the clock with no timer firing, as a throttled tab does.
		vi.setSystemTime(Date.now() + 10_000);
		vi.advanceTimersByTime(300);

		expect(store.animating).toBe(false);
		expect(store.state.turnSeq).toBe(2);
	});
});

describe('the queue', () => {
	it('plays two messages in order, each from its own start', () => {
		const store = moving();
		store.apply(started());
		store.apply(turn(2, 1));
		store.apply(turn(3, 7, Seat.A));

		vi.advanceTimersByTime(740);
		expect(store.state.turnSeq).toBe(2);
		// The second one's lift is its offset 0, right at the end of the first.
		expect(store.animating).toBe(true);
		expect(store.state.board?.small[7]).toBe(0);

		vi.advanceTimersByTime(739);
		expect(store.state.turnSeq).toBe(2);
		vi.advanceTimersByTime(1);
		expect(store.state.turnSeq).toBe(3);
		expect(store.animating).toBe(false);
	});

	it('jumps to the last snapshot when two or more wait behind the one playing', () => {
		const store = moving();
		store.apply(started());
		store.apply(turn(2, 1));
		store.apply(turn(3, 7));
		expect(store.state.turnSeq).toBe(1);

		store.apply(turn(4, 2));

		expect(store.animating).toBe(false);
		expect(store.state.turnSeq).toBe(4);
		expect(store.player.cue).toBeNull();
		// Nothing left over to fire and overwrite it later.
		vi.advanceTimersByTime(5000);
		expect(store.state.turnSeq).toBe(4);
	});

	it('does not count a GameOver as falling behind', () => {
		const store = moving();
		store.apply(started());
		store.apply(turn(2, 1));
		store.apply(turn(3, 7));
		store.apply(OVER);

		expect(store.animating).toBe(true);
		expect(store.state.turnSeq).toBe(1);
	});

	it('holds the result back until the replay before it has finished', () => {
		const store = moving();
		store.apply(started());
		store.apply(turn(2));
		store.apply(OVER);

		vi.advanceTimersByTime(739);
		expect(store.state.phase).toBe('playing');
		expect(store.state.result).toBeNull();

		vi.advanceTimersByTime(1);
		expect(store.state.phase).toBe('over');
		expect(store.state.result?.winner).toBe(Seat.A);
		expect(store.animating).toBe(false);
	});

	it('opens a result straight away when nothing is playing', () => {
		const store = moving();
		store.apply(started());
		store.apply(OVER);
		expect(store.state.phase).toBe('over');
	});

	it('clears the queue and stops replaying on a resume snapshot', () => {
		const store = moving();
		store.apply(started());
		store.apply(turn(2, 1));
		store.apply(turn(3, 7));
		vi.advanceTimersByTime(300);

		store.apply(
			msg('gameStarted', {
				mode: GameMode.LOCAL,
				position: { ...OPENING, small: [1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1] },
				turnSeq: 9,
				players: []
			})
		);

		expect(store.animating).toBe(false);
		expect(store.player.cue).toBeNull();
		expect(store.state.turnSeq).toBe(9);

		vi.advanceTimersByTime(5000);
		expect(store.state.turnSeq).toBe(9);
		expect(store.state.board?.small).toEqual([1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1]);
	});

	it('stops replaying when the room closes under it', () => {
		const store = moving();
		store.apply(started());
		store.apply(turn(2));
		store.apply(msg('error', { code: 'room_idle_closed', message: '' }));

		expect(store.state.phase).toBe('idle');
		expect(store.state.board).toBeNull();
		vi.advanceTimersByTime(5000);
		expect(store.state.board).toBeNull();
	});
});

describe('jumping to the snapshot', () => {
	it('never animates under reduced motion', () => {
		const store = createGameStore({ reducedMotion: () => true, hidden: () => false });
		store.apply(started());
		store.apply(turn(2));

		expect(store.animating).toBe(false);
		expect(store.state.turnSeq).toBe(2);
		expect(store.player.cue).toBeNull();
		expect(vi.getTimerCount()).toBe(0);
	});

	it('jumps while the page is hidden', () => {
		const store = createGameStore({ reducedMotion: () => false, hidden: () => true });
		store.apply(started());
		store.apply(turn(2));

		expect(store.animating).toBe(false);
		expect(store.state.turnSeq).toBe(2);
	});

	it('jumps a replay in flight once the page is hidden', () => {
		let hidden = false;
		const store = createGameStore({ reducedMotion: () => false, hidden: () => hidden });
		store.apply(started());
		store.apply(turn(2));
		expect(store.animating).toBe(true);

		hidden = true;
		store.player.sync();

		expect(store.animating).toBe(false);
		expect(store.state.turnSeq).toBe(2);
		expect(vi.getTimerCount()).toBe(0);
	});
});
