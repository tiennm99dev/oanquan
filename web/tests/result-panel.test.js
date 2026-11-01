// @vitest-environment jsdom

// The verdict comes from GameOver.winner. These cases are the ones where looking
// at the numbers would give the wrong answer, or where 36 would have been the
// wrong thing to say.

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import ResultPanel from '../src/lib/components/ResultPanel.svelte';
import { GameEndReason, GameMode, Seat } from '../src/lib/proto/oanquan/v1/game_pb.js';
import { game } from '../src/lib/stores/game.svelte.js';
import { position, receive, render, startGame } from './component-support.js';

beforeEach(() => {
	game.leave();
});

afterEach(() => {
	document.body.innerHTML = '';
	game.leave();
});

/**
 * Ends the game on screen.
 * @param {object} fields - GameOver fields
 */
function finish(fields) {
	startGame({ position: position({ legalSquares: [] }) });
	receive('gameOver', fields);
}

/** @param {HTMLElement} target */
function read(target) {
	const panel = target.querySelector('[data-testid="result"]');
	/** @param {string} id */
	const text = (id) => target.querySelector(`[data-testid="${id}"]`)?.textContent;
	return {
		winner: panel?.getAttribute('data-winner'),
		reason: panel?.getAttribute('data-reason'),
		headline: panel?.querySelector('h2')?.textContent,
		netA: text('result-net-a'),
		netB: text('result-net-b'),
		uncounted: text('result-uncounted'),
		all: panel?.textContent ?? ''
	};
}

describe('ResultPanel', () => {
	it('gives a forfeit to the player who stayed, even with the lower net', () => {
		finish({
			reason: GameEndReason.OPPONENT_LEFT,
			winner: Seat.B,
			a: { captured: 40, row: 1, debt: 0, net: 41 },
			b: { captured: 5, row: 4, debt: 0, net: 9 },
			uncounted: 20
		});
		const { target } = render(ResultPanel, {});
		const shown = read(target);

		expect(shown.winner).toBe('b');
		expect(shown.reason).toBe('opponent_left');
		// This player is A: they left, and they held the higher net.
		expect(shown.headline).toBe('Bạn thua vì đã bỏ cuộc.');
		expect(shown.all).toContain('Bỏ cuộc');
		expect(shown.netA).toBe('41');
		// No count verdict: the numbers are a breakdown, and they say so.
		expect(shown.all).toContain('Số quân lúc ván dừng');
		expect(shown.all).not.toContain('Tính quân');
	});

	it('tells the winner of a forfeit why they won', () => {
		finish({
			reason: GameEndReason.OPPONENT_LEFT,
			winner: Seat.A,
			a: { captured: 5, row: 4, debt: 0, net: 9 },
			b: { captured: 40, row: 1, debt: 0, net: 41 },
			uncounted: 20
		});
		const { target } = render(ResultPanel, {});

		expect(read(target).headline).toBe('Bạn thắng vì đối thủ bỏ cuộc.');
	});

	it('shows a win below 36 as a plain win', () => {
		finish({
			reason: GameEndReason.BOTH_QUAN_CAPTURED,
			winner: Seat.A,
			a: { captured: 30, row: 0, debt: 0, net: 30 },
			b: { captured: 28, row: 0, debt: 0, net: 28 },
			uncounted: 12
		});
		const { target } = render(ResultPanel, {});
		const shown = read(target);

		expect(shown.winner).toBe('a');
		expect(shown.headline).toBe('Bạn thắng!');
		expect(shown.netA).toBe('30');
		expect(shown.netB).toBe('28');
		expect(shown.uncounted).toBe('12');
		expect(shown.all).not.toContain('36');
	});

	it('shows a draw below 35-35 as a draw', () => {
		finish({
			reason: GameEndReason.NO_PROGRESS,
			winner: Seat.UNSPECIFIED,
			a: { captured: 30, row: 0, debt: 0, net: 30 },
			b: { captured: 28, row: 2, debt: 0, net: 30 },
			uncounted: 10
		});
		const { target } = render(ResultPanel, {});
		const shown = read(target);

		expect(shown.winner).toBe('draw');
		expect(shown.headline).toBe('Hòa!');
		expect(shown.reason).toBe('no_progress');
		expect(shown.all).not.toContain('35');
	});

	it('shows the "không tính" line even when it is zero', () => {
		finish({
			reason: GameEndReason.BOTH_QUAN_CAPTURED,
			winner: Seat.UNSPECIFIED,
			a: { captured: 35, row: 0, debt: 0, net: 35 },
			b: { captured: 35, row: 0, debt: 0, net: 35 },
			uncounted: 0
		});
		const { target } = render(ResultPanel, {});
		const shown = read(target);

		expect(shown.uncounted).toBe('0');
		expect(shown.all).toContain('Không tính');
	});

	it('makes the three figures add up to 70 on screen', () => {
		finish({
			reason: GameEndReason.REPETITION,
			winner: Seat.B,
			a: { captured: 11, row: 6, debt: 4, net: 13 },
			b: { captured: 20, row: 9, debt: 0, net: 33 },
			uncounted: 24
		});
		const { target } = render(ResultPanel, {});
		const shown = read(target);

		expect(Number(shown.netA) + Number(shown.netB) + Number(shown.uncounted)).toBe(70);
		// The repayment shows on both sides, so each column adds up by eye.
		expect(shown.all).toContain('−4');
		expect(shown.all).toContain('+4');
	});

	it('puts the reason above the numbers', () => {
		finish({
			reason: GameEndReason.BOTH_QUAN_CAPTURED,
			winner: Seat.A,
			a: { captured: 30, row: 0, debt: 0, net: 30 },
			b: { captured: 28, row: 0, debt: 0, net: 28 },
			uncounted: 12
		});
		const { target } = render(ResultPanel, {});
		const panel = target.querySelector('[data-testid="result"]');
		const reason = panel?.querySelector('.reason');
		const table = panel?.querySelector('table');

		expect(reason?.textContent).toBe('Cả hai hòn quan đã bị ăn.');
		expect(
			reason && table && reason.compareDocumentPosition(table) & Node.DOCUMENT_POSITION_FOLLOWING
		).toBeTruthy();
	});

	it('names the winner on the same device, where nobody is "you"', () => {
		startGame({
			mode: GameMode.LOCAL,
			yourSeat: Seat.UNSPECIFIED,
			position: position({ legalSquares: [] })
		});
		receive('gameOver', {
			reason: GameEndReason.TURN_LIMIT,
			winner: Seat.B,
			a: { net: 10 },
			b: { net: 20 },
			uncounted: 40
		});
		const { target } = render(ResultPanel, {});

		expect(read(target).headline).toBe('Người chơi 2 thắng!');
	});

	it('offers "Chơi lại" only to a screen that gives it a way to', () => {
		finish({ reason: GameEndReason.TURN_LIMIT, winner: Seat.A, a: { net: 40 }, b: { net: 30 } });

		const online = render(ResultPanel, {});
		expect(online.target.querySelector('[data-testid="rematch"]')).toBeNull();

		const onrematch = vi.fn();
		const solo = render(ResultPanel, { onrematch });
		const button = /** @type {HTMLButtonElement | null} */ (
			solo.target.querySelector('[data-testid="rematch"]')
		);
		button?.click();
		expect(onrematch).toHaveBeenCalledOnce();
	});
});
