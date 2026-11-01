import { expect, test } from '@playwright/test';
import {
	board,
	createRoom,
	joinRoom,
	newPlayer,
	readyAndStart,
	turnSeq
} from './helpers.js';

/**
 * This file runs on the server with a 5 second turn limit and full-length
 * animations (see playwright.config.js), so every timing here is about that
 * limit.
 */
const TURN_LIMIT_MS = 5000;

/**
 * A negative check, that nothing happens, can only wait out the window in
 * which the thing would have happened. The window is the turn limit, so this
 * waits a little longer than that.
 */
const IDLE_WINDOW_MS = TURN_LIMIT_MS + 2000;

/**
 * Starts an online game between two players who do nothing.
 * @param {import('@playwright/test').Browser} browser
 */
async function idleOnlineGame(browser) {
	const owner = await newPlayer(browser, 'An');
	const guest = await newPlayer(browser, 'Bình');
	const code = await createRoom(owner.page);
	await joinRoom(guest.page, code);
	await readyAndStart(owner.page, guest.page);
	await expect(board(owner.page)).toBeVisible();
	await expect(board(guest.page)).toBeVisible();
	return { owner, guest };
}

test('an idle online player is moved by the server after the turn limit', async ({ browser }) => {
	const { owner, guest } = await idleOnlineGame(browser);
	try {
		await expect(owner.page.getByTestId('turn-clock')).toBeVisible();
		const seq = await turnSeq(owner.page);

		const started = Date.now();
		await expect
			.poll(() => turnSeq(owner.page), { timeout: 20_000, intervals: [100] })
			.toBeGreaterThan(seq);
		const elapsed = Date.now() - started;

		// The clock starts once the opening animation is over, which is at once
		// on a fresh game. Allow a little for the poll itself.
		expect(elapsed).toBeGreaterThanOrEqual(4000);
		expect(elapsed).toBeLessThanOrEqual(9000);
		await expect(owner.page.getByTestId('board')).toHaveAttribute('data-last-auto', 'true');
		await expect(guest.page.getByTestId('board')).toHaveAttribute('data-last-auto', 'true');
	} finally {
		await owner.context.close();
		await guest.context.close();
	}
});

test('the clock does not count while stones are moving', async ({ browser }) => {
	const { owner, guest } = await idleOnlineGame(browser);
	try {
		// Record when the board starts and stops animating, in the page, so the gap
		// between one animation ending and the next automatic move arriving is
		// measured where it happens. A move starts animating the moment it arrives.
		await owner.page.evaluate(() => {
			const boardEl = document.querySelector('[data-testid="board"]');
			/** @type {{animating: boolean, lastAuto: string | null, at: number}[]} */
			const log = [];
			window.__animationLog = log;
			let animating = boardEl?.getAttribute('data-animating');
			new MutationObserver(() => {
				const a = boardEl?.getAttribute('data-animating');
				if (a === animating) return;
				animating = a;
				log.push({
					animating: a === 'true',
					lastAuto: boardEl?.getAttribute('data-last-auto') ?? null,
					at: performance.now()
				});
			}).observe(boardEl, { attributes: true });
		});

		// Three automatic moves give two gaps to measure.
		const arrivals = () =>
			owner.page.evaluate(
				() => window.__animationLog.filter((e) => e.animating && e.lastAuto === 'true').length
			);
		await expect.poll(arrivals, { timeout: 45_000, intervals: [250] }).toBeGreaterThanOrEqual(3);

		/** @type {{animating: boolean, lastAuto: string | null, at: number}[]} */
		const log = await owner.page.evaluate(() => window.__animationLog);
		let lastAnimationEnd = null;
		const gaps = [];
		for (const event of log) {
			if (!event.animating) {
				lastAnimationEnd = event.at;
				continue;
			}
			if (event.lastAuto === 'true' && lastAnimationEnd !== null) {
				gaps.push(event.at - lastAnimationEnd);
			}
		}

		expect(log.some((e) => e.animating), 'the automatic moves must have animated').toBe(true);
		expect(gaps.length).toBeGreaterThanOrEqual(2);
		test.info().annotations.push({ type: 'min-gap-ms', description: String(Math.min(...gaps)) });
		// Tolerance is half a second: the client observes the end of the animation
		// a moment after the server stamps it, which only ever shortens the gap.
		for (const gap of gaps) {
			expect(gap, `gap between animation end and next move was ${gap} ms`).toBeGreaterThanOrEqual(
				TURN_LIMIT_MS - 500
			);
		}
	} finally {
		await owner.context.close();
		await guest.context.close();
	}
});

test('a bot game never shows a clock or moves for the player', async ({ page }) => {
	await page.goto('/bot');
	await page.getByTestId('start-bot').click();
	await expect(board(page)).toBeVisible();

	// Wait for the human's turn: the bot may open, and then the human is offered
	// legal squares.
	await expect
		.poll(() => page.locator('[data-legal="true"]').count(), { timeout: 30_000 })
		.toBeGreaterThan(0);
	const seq = await turnSeq(page);
	await expect(page.getByTestId('turn-clock')).toHaveCount(0);

	await page.waitForTimeout(IDLE_WINDOW_MS);

	expect(await turnSeq(page)).toBe(seq);
	await expect(page.getByTestId('turn-clock')).toHaveCount(0);
	await expect(page.locator('[data-legal="true"]').first()).toBeVisible();
});

test('a same-device game never shows a clock or moves on its own', async ({ page }) => {
	await page.goto('/local');
	await page.getByTestId('start-local').click();
	await expect(board(page)).toBeVisible();
	await expect
		.poll(() => page.locator('[data-legal="true"]').count(), { timeout: 30_000 })
		.toBeGreaterThan(0);
	const seq = await turnSeq(page);

	await page.waitForTimeout(IDLE_WINDOW_MS);

	expect(await turnSeq(page)).toBe(seq);
	await expect(page.getByTestId('turn-clock')).toHaveCount(0);
});
