// @vitest-environment jsdom

// The board as a player meets it. The first block is the plan's proof that the
// client derives no legality: stones on the board and a list from the server,
// and only the list counts.

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { flushSync } from 'svelte';
import Board from '../src/lib/components/Board.svelte';
import GameTable from '../src/lib/components/GameTable.svelte';
import { Direction, GameMode, Seat, StepKind } from '../src/lib/proto/oanquan/v1/game_pb.js';
import { game } from '../src/lib/stores/game.svelte.js';
import { Status, connection } from '../src/lib/ws/connection.svelte.js';
import { enabledSquaresIn, position, receive, render, startGame } from './component-support.js';

beforeEach(() => {
	game.leave();
	connection.status = Status.OPEN;
});

afterEach(() => {
	document.body.innerHTML = '';
	connection.status = Status.CLOSED;
	game.leave();
	vi.useRealTimers();
});

/** @param {HTMLElement} target */
function squareEl(target, /** @type {number} */ square) {
	const el = target.querySelector(`[data-testid="square-${square}"]`);
	if (!(el instanceof HTMLElement)) throw new Error(`no square ${square}`);
	return el;
}

/** @param {HTMLElement} target */
function boardEl(target) {
	const el = target.querySelector('[data-testid="board"]');
	if (!(el instanceof HTMLElement)) throw new Error('no board');
	return el;
}

describe('no derived legality', () => {
	it('enables nothing with stones in squares but an empty list', () => {
		startGame({ position: position({ legalSquares: [] }) });
		const { target } = render(Board, {});

		expect(squareEl(target, 3).getAttribute('data-count')).toBe('5');
		expect(enabledSquaresIn(target)).toEqual([]);
	});

	it('enables only what the list names', () => {
		startGame({ position: position({ legalSquares: [3] }) });
		const { target } = render(Board, {});

		expect(enabledSquaresIn(target)).toEqual([3]);
		expect(squareEl(target, 3).getAttribute('data-legal')).toBe('true');
		expect(squareEl(target, 4).getAttribute('data-legal')).toBe('false');
	});

	it('enables a listed square even where a rule would say otherwise', () => {
		// Square 0 is a quan square and empty. The client has no opinion.
		startGame({ position: position({ legalSquares: [0, 2] }) });
		const { target } = render(Board, {});

		expect(enabledSquaresIn(target)).toEqual([0, 2]);
	});

	it('enables nothing when it is the other side’s turn', () => {
		startGame({ yourSeat: Seat.B });
		const { target } = render(Board, {});

		expect(enabledSquaresIn(target)).toEqual([]);
	});
});

describe('what the board shows', () => {
	it('carries the turn, the side to move and the last move for the browser tests', () => {
		startGame({ turnSeq: 7, position: position({ toMove: Seat.B, legalSquares: [] }) });
		const { target } = render(Board, {});
		const board = boardEl(target);

		expect(board.getAttribute('data-animating')).toBe('false');
		expect(board.getAttribute('data-turn-seq')).toBe('7');
		expect(board.getAttribute('data-to-move')).toBe('b');
		expect(board.getAttribute('data-last-auto')).toBe('false');
	});

	it('reports each square by true index, with its count and its quan stone', () => {
		startGame({
			position: position({
				small: [2, 0, 0, 0, 0, 0, 7, 0, 0, 0, 0, 0],
				hasQuan: [true, false],
				legalSquares: []
			})
		});
		const { target } = render(Board, {});

		expect(squareEl(target, 0).getAttribute('data-count')).toBe('2');
		expect(squareEl(target, 0).getAttribute('data-has-quan')).toBe('true');
		expect(squareEl(target, 6).getAttribute('data-count')).toBe('7');
		expect(squareEl(target, 6).getAttribute('data-has-quan')).toBe('false');
		expect(squareEl(target, 3).getAttribute('data-has-quan')).toBe('false');
		expect(squareEl(target, 0).querySelectorAll('.quan-stone')).toHaveLength(1);
		expect(squareEl(target, 6).querySelectorAll('.quan-stone')).toHaveLength(0);
		expect(squareEl(target, 6).querySelectorAll('.pebble')).toHaveLength(7);
	});

	it('states the count in Vietnamese on every square', () => {
		startGame({ position: position({ legalSquares: [1] }) });
		const { target } = render(Board, {});

		expect(squareEl(target, 1).getAttribute('aria-label')).toBe(
			'Ô dân số 1, 5 viên sỏi, có thể chọn'
		);
		expect(squareEl(target, 2).getAttribute('aria-label')).toBe('Ô dân số 2, 5 viên sỏi');
		expect(squareEl(target, 0).getAttribute('aria-label')).toBe(
			'Ô quan số 0, 0 viên sỏi, có hòn quan'
		);
	});

	it('keeps true indexes on a rotated board, with the own row along the bottom', () => {
		startGame({ yourSeat: Seat.B, position: position({ toMove: Seat.B, legalSquares: [7] }) });
		const { target } = render(Board, {});
		const seven = squareEl(target, 7).getAttribute('style');
		const one = squareEl(target, 1).getAttribute('style');

		expect(seven).toContain('grid-column: 2');
		expect(seven).toContain('grid-row: 2');
		expect(one).toContain('grid-column: 6');
		expect(one).toContain('grid-row: 1');
		expect(enabledSquaresIn(target)).toEqual([7]);
	});

	it('marks where stones were lifted and what was captured', () => {
		startGame();
		const { target } = render(Board, {});
		// jsdom has no matchMedia, which reads as motion allowed, so the replay plays.
		vi.useFakeTimers();
		receive('turnPlayed', {
			seat: Seat.A,
			square: 1,
			direction: Direction.CCW,
			steps: [
				{ kind: StepKind.LIFT, square: 1, count: 5, atMs: 0 },
				{ kind: StepKind.CAPTURE, square: 8, count: 6, seat: Seat.A, atMs: 300 }
			],
			animationMs: 750,
			position: position({ toMove: Seat.B, legalSquares: [] }),
			turnSeq: 2
		});
		flushSync();

		expect(boardEl(target).getAttribute('data-animating')).toBe('true');
		expect(squareEl(target, 1).classList.contains('lifted')).toBe(true);

		vi.advanceTimersByTime(750);
		flushSync();

		expect(boardEl(target).getAttribute('data-animating')).toBe('false');
		expect(boardEl(target).getAttribute('data-turn-seq')).toBe('2');
		expect(squareEl(target, 1).classList.contains('lifted')).toBe(true);
		expect(squareEl(target, 8).classList.contains('captured')).toBe(true);
	});
});

describe('playing a move through the table', () => {
	/** @param {HTMLElement} target */
	const dirButton = (target, /** @type {string} */ id) =>
		/** @type {HTMLButtonElement | null} */ (target.querySelector(`[data-testid="${id}"]`));

	it('offers the arrows only after a square is chosen', () => {
		startGame();
		const { target } = render(GameTable, { onleave: () => {} });
		expect(dirButton(target, 'dir-ccw')).toBeNull();

		squareEl(target, 2).click();
		flushSync();
		expect(dirButton(target, 'dir-ccw')).not.toBeNull();
		expect(dirButton(target, 'dir-cw')).not.toBeNull();

		// Pressing the same square again takes it back.
		squareEl(target, 2).click();
		flushSync();
		expect(dirButton(target, 'dir-ccw')).toBeNull();
	});

	it('withdraws the arrows once the square can no longer be chosen', () => {
		startGame();
		const { target } = render(GameTable, { onleave: () => {} });
		squareEl(target, 2).click();
		flushSync();

		startGame({ position: position({ toMove: Seat.B, legalSquares: [] }), turnSeq: 2 });
		flushSync();

		expect(dirButton(target, 'dir-ccw')).toBeNull();
	});

	it('says whose turn it is', () => {
		startGame();
		const { target } = render(GameTable, { onleave: () => {} });
		const indicator = target.querySelector('[data-testid="turn-indicator"]');
		expect(indicator?.textContent?.trim()).toBe('Đến lượt bạn');

		startGame({ position: position({ toMove: Seat.B, legalSquares: [] }) });
		flushSync();
		expect(indicator?.textContent?.trim()).toBe('Đến lượt Lan');
	});

	it('labels the two sides as players 1 and 2 on the same device, and keeps the board fixed', () => {
		startGame({
			mode: GameMode.LOCAL,
			yourSeat: Seat.UNSPECIFIED,
			position: position({ toMove: Seat.B, legalSquares: [7, 8] }),
			players: [
				{ seat: Seat.A, name: 'x', isMe: true, connected: true },
				{ seat: Seat.B, name: 'y', isMe: true, connected: true }
			]
		});
		const { target } = render(GameTable, { onleave: () => {} });

		expect(target.querySelector('[data-testid="turn-indicator"]')?.textContent?.trim()).toBe(
			'Đến lượt Người chơi 2'
		);
		expect(enabledSquaresIn(target)).toEqual([7, 8]);
		expect(squareEl(target, 7).getAttribute('style')).toContain('grid-row: 1');
		expect(target.textContent).toContain('Người chơi 1');
	});

	it('announces captures and the turn change politely', () => {
		startGame();
		const { target } = render(GameTable, { onleave: () => {} });
		vi.useFakeTimers();
		receive('turnPlayed', {
			seat: Seat.A,
			square: 1,
			direction: Direction.CCW,
			steps: [{ kind: StepKind.CAPTURE, square: 8, count: 6, seat: Seat.A, atMs: 0 }],
			animationMs: 100,
			position: position({ toMove: Seat.B, legalSquares: [] }),
			turnSeq: 2
		});
		const live = target.querySelector('[data-testid="announcer"]');
		expect(live?.getAttribute('aria-live')).toBe('polite');
		// Nothing is said while the stones are moving.
		expect(live?.textContent).toBe('');

		vi.advanceTimersByTime(100);
		flushSync();
		expect(live?.textContent).toContain('ăn 6 điểm');
		expect(live?.textContent).toContain('Đến lượt Lan');
	});

	it('shows the captured and debt figures by seat', () => {
		startGame({ position: position({ captured: [12, 3], debt: [0, 4] }) });
		const { target } = render(GameTable, { onleave: () => {} });
		/** @param {string} id */
		const text = (id) => target.querySelector(`[data-testid="${id}"]`)?.textContent;

		expect(text('captured-a')).toBe('12');
		expect(text('captured-b')).toBe('3');
		expect(text('debt-a')).toBe('0');
		expect(text('debt-b')).toBe('4');
	});

	it('takes two presses to leave, because leaving loses', () => {
		startGame();
		const onleave = vi.fn();
		const { target } = render(GameTable, { onleave });
		const leave = /** @type {HTMLButtonElement | null} */ (
			target.querySelector('[data-testid="leave-game"]')
		);

		leave?.click();
		flushSync();
		expect(onleave).not.toHaveBeenCalled();

		leave?.click();
		flushSync();
		expect(onleave).toHaveBeenCalledOnce();
	});
});
