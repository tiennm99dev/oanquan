import { expect, test } from '@playwright/test';
import {
	START_COUNTS,
	board,
	playUntilOver,
	readCounts,
	seatOnTurn,
	squareOf,
	turnSeq,
	waitForTurnAfter
} from './helpers.js';

/**
 * Leaving a running game takes two presses of the same button, and forfeits.
 * Same-device games here are only opened to check the opening, so the forfeit
 * costs nothing.
 * @param {import('@playwright/test').Page} page
 */
async function leaveGame(page) {
	const leave = page.getByTestId('leave-game');
	await leave.click();
	await leave.click();
	await expect(page.getByTestId('start-local')).toBeVisible();
}

/**
 * Starts a same-device game and waits for its first position.
 * @param {import('@playwright/test').Page} page
 */
async function startLocal(page) {
	await page.getByTestId('start-local').click();
	await expect(board(page)).toBeVisible();
	expect(await readCounts(page)).toEqual(START_COUNTS);
}

test.describe('same device', () => {
	test('the opening matches the rule vector for whoever leads', async ({ page }) => {
		await page.goto('/local');
		await expect(page.getByTestId('start-local')).toBeVisible();

		// Who leads is drawn at random, so the opening is repeated until both
		// leaders have been seen. The two vectors are exact, and every other
		// assertion here holds for either leader.
		const seen = new Set();
		for (let attempt = 0; attempt < 24 && seen.size < 2; attempt++) {
			await startLocal(page);
			const leader = await seatOnTurn(page);
			seen.add(leader);

			const before = await turnSeq(page);
			await squareOf(page, leader === 'a' ? 1 : 7).click();
			await page.getByTestId('dir-ccw').click();
			await waitForTurnAfter(page, before);

			if (leader === 'a') {
				expect(await readCounts(page)).toEqual([1, 0, 0, 6, 6, 6, 1, 0, 6, 6, 6, 6]);
				await expect(page.getByTestId('captured-a')).toHaveText('6');
			} else {
				expect(await readCounts(page)).toEqual([1, 0, 6, 6, 6, 6, 1, 0, 0, 6, 6, 6]);
				await expect(page.getByTestId('captured-b')).toHaveText('6');
			}
			await expect(page.getByTestId('turn-clock')).toHaveCount(0);

			await leaveGame(page);
		}
		expect([...seen].sort(), 'both leaders should be drawn across attempts').toEqual(['a', 'b']);
	});

	test('a full game ends with the nets and uncounted stones totalling 70', async ({ page }) => {
		await page.goto('/local');
		await startLocal(page);

		await playUntilOver(page);

		const netA = Number(await page.getByTestId('result-net-a').textContent());
		const netB = Number(await page.getByTestId('result-net-b').textContent());
		const uncounted = Number(await page.getByTestId('result-uncounted').textContent());
		expect(netA).toBeGreaterThanOrEqual(0);
		expect(netB).toBeGreaterThanOrEqual(0);
		expect(netA + netB + uncounted).toBe(70);

		const winner = await page.getByTestId('result').getAttribute('data-winner');
		if (netA > netB) expect(winner).toBe('a');
		else if (netB > netA) expect(winner).toBe('b');
		else expect(winner).toBe('draw');

		await expect(page.getByTestId('turn-clock')).toHaveCount(0);
	});

	test('rematch starts a new game at the start position', async ({ page }) => {
		await page.goto('/local');
		await startLocal(page);
		const openingSeq = await turnSeq(page);
		await playUntilOver(page);

		await page.getByTestId('rematch').click();

		await expect(page.getByTestId('result')).toHaveCount(0);
		await expect(board(page)).toBeVisible();
		expect(await readCounts(page)).toEqual(START_COUNTS);
		// A new room counts its turns from the start again.
		expect(await turnSeq(page)).toBe(openingSeq);
	});
});

test('leaving does not claim a loss when nobody is there to win', async ({ page }) => {
	await page.goto('/local');
	await page.getByTestId('start-local').click();
	await expect(board(page)).toBeVisible();

	const leave = page.getByTestId('leave-game');
	await leave.click();

	await expect(leave).toHaveText('Rời ván? Bấm lần nữa');
});

test('a game the server cannot be reached for can be cancelled', async ({ page }) => {
	await page.routeWebSocket(/\/ws$/, (ws) => ws.close());
	await page.goto('/local');
	await page.getByTestId('start-local').click();

	await expect(page.getByTestId('connect-stalled')).toBeVisible();
	await page.getByTestId('cancel-connect').click();

	await expect(page.getByTestId('start-local')).toBeVisible();
	await expect(page.getByTestId('connect-stalled')).toHaveCount(0);
});
