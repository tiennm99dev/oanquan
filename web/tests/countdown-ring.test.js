// @vitest-environment jsdom

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { flushSync } from 'svelte';
import CountdownRing from '../src/lib/components/CountdownRing.svelte';
import { game } from '../src/lib/stores/game.svelte.js';
import { Status, connection } from '../src/lib/ws/connection.svelte.js';
import { position, render, startGame } from './component-support.js';

const NOW = 1_700_000_000_000;

beforeEach(() => {
	vi.useFakeTimers({ now: NOW });
	game.leave();
	connection.status = Status.OPEN;
});

afterEach(() => {
	vi.useRealTimers();
	document.body.innerHTML = '';
	connection.status = Status.CLOSED;
	game.leave();
});

/**
 * @param {number} msFromNow - the deadline
 * @param {number} [limit]
 */
function timedGame(msFromNow, limit = 30_000) {
	startGame({
		deadlineUnixMs: BigInt(NOW + msFromNow),
		turnLimitMs: limit,
		position: position()
	});
}

/** @param {HTMLElement} target */
const clock = (target) => target.querySelector('[data-testid="turn-clock"]');

describe('CountdownRing', () => {
	it('is not there at all when no clock runs', () => {
		startGame({ deadlineUnixMs: 0n, turnLimitMs: 0 });
		const { target } = render(CountdownRing, {});

		expect(clock(target)).toBeNull();
	});

	it('shows the seconds left', () => {
		timedGame(12_000);
		const { target } = render(CountdownRing, {});

		expect(clock(target)?.textContent?.trim()).toBe('12');
		expect(clock(target)?.getAttribute('aria-label')).toBe('12 giây');
	});

	it('caps its label at the limit during the animation window', () => {
		// 30 seconds of turn plus 12 seconds of sowing still to play.
		timedGame(42_000);
		const { target } = render(CountdownRing, {});

		expect(clock(target)?.textContent?.trim()).toBe('30');
	});

	it('goes away when the game has no deadline any more', () => {
		timedGame(12_000);
		const { target } = render(CountdownRing, {});
		expect(clock(target)).not.toBeNull();

		startGame({ deadlineUnixMs: 0n, turnLimitMs: 0 });
		flushSync();
		expect(clock(target)).toBeNull();
	});
});
