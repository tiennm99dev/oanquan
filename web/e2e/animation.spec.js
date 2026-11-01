import { expect, test } from '@playwright/test';
import {
	START_COUNTS,
	board,
	readCounts,
	seatOnTurn,
	squareOf,
	turnSeq,
	waitForTurnAfter
} from './helpers.js';

/**
 * The counts after the leader's first move, for each leader. Both vectors come
 * from the rules: A plays square 1 counterclockwise, and B plays square 7.
 */
const AFTER = {
	a: { square: 1, counts: [1, 0, 0, 6, 6, 6, 1, 0, 6, 6, 6, 6], captured: 'captured-a' },
	b: { square: 7, counts: [1, 0, 6, 6, 6, 6, 1, 0, 0, 6, 6, 6], captured: 'captured-b' }
};

/**
 * Starts a same-device game and plays the leader's opening move, recording
 * every change to the square counts and the animating flag while it plays.
 * @param {import('@playwright/test').Page} page
 */
async function playOpeningRecording(page) {
	await page.goto('/local');
	await page.getByTestId('start-local').click();
	await expect(board(page)).toBeVisible();
	expect(await readCounts(page)).toEqual(START_COUNTS);

	const leader = await seatOnTurn(page);
	const before = await turnSeq(page);

	// Every mutation of a square count or the animating flag is recorded in the
	// page, so the states the player's eye passes through are all captured.
	await page.evaluate(() => {
		const boardEl = document.querySelector('[data-testid="board"]');
		/** @type {{ counts: number[], animating: string | null }[]} */
		const states = [];
		window.__states = states;
		const sample = () => {
			const counts = [];
			for (let i = 0; i < 12; i++) {
				const el = document.querySelector(`[data-testid="square-${i}"]`);
				counts.push(Number(el?.getAttribute('data-count') ?? -1));
			}
			const animating = boardEl?.getAttribute('data-animating') ?? null;
			const last = states[states.length - 1];
			if (!last || last.animating !== animating || last.counts.join() !== counts.join()) {
				states.push({ counts, animating });
			}
		};
		sample();
		new MutationObserver(sample).observe(boardEl, {
			attributes: true,
			subtree: true,
			attributeFilter: ['data-count', 'data-animating']
		});
	});

	await squareOf(page, AFTER[leader].square).click();
	await page.getByTestId('dir-ccw').click();
	await waitForTurnAfter(page, before);
	await expect(board(page)).toHaveAttribute('data-animating', 'false');

	return { leader, states: await page.evaluate(() => window.__states) };
}

test.describe('animation on', () => {
	test.use({ reducedMotion: 'no-preference' });

	test('stones pass through intermediate states before the board settles', async ({ page }) => {
		const { leader, states } = await playOpeningRecording(page);
		const { counts: after } = AFTER[leader];

		expect(states[0].counts).toEqual(START_COUNTS);
		expect(states[states.length - 1].counts).toEqual(after);
		expect(await readCounts(page)).toEqual(after);

		const intermediate = states.filter(
			(s) => s.counts.join() !== START_COUNTS.join() && s.counts.join() !== after.join()
		);
		expect(
			intermediate.length,
			`only ${intermediate.length} intermediate state(s) were seen`
		).toBeGreaterThanOrEqual(2);
		expect(states.some((s) => s.animating === 'true')).toBe(true);
	});
});

test.describe('reduced motion', () => {
	test.use({ reducedMotion: 'reduce' });

	test('the board jumps straight to the end of the move', async ({ page }) => {
		const { leader, states } = await playOpeningRecording(page);
		const { counts: after, captured } = AFTER[leader];

		// Nothing was ever animating, and no state in between was shown.
		expect(states.some((s) => s.animating === 'true')).toBe(false);
		const intermediate = states.filter(
			(s) => s.counts.join() !== START_COUNTS.join() && s.counts.join() !== after.join()
		);
		expect(intermediate).toEqual([]);

		expect(await readCounts(page)).toEqual(after);
		await expect(page.getByTestId(captured)).toHaveText('6');
	});
});
