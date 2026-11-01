import { expect, test } from '@playwright/test';
import { START_COUNTS, board, playUntilOver, readCounts, turnSeq } from './helpers.js';

/**
 * Picks a difficulty by its card. The radio is visually hidden, so the card is
 * what a player clicks, and the selected state is what this waits on.
 * @param {import('@playwright/test').Page} page
 * @param {'easy' | 'medium' | 'hard'} level
 */
async function chooseDifficulty(page, level) {
	const card = page.getByTestId(`difficulty-${level}`);
	await card.click();
	await expect(card).toHaveClass(/selected/);
}

/**
 * Leaves a running bot game, which forfeits it. Two presses, as for every
 * leave in the app.
 * @param {import('@playwright/test').Page} page
 */
async function leaveGame(page) {
	const leave = page.getByTestId('leave-game');
	await leave.click();
	await leave.click();
	await expect(page.getByTestId('start-bot')).toBeVisible();
}

for (const [level, label] of [
	['easy', 'Dễ'],
	['medium', 'Vừa'],
	['hard', 'Khó']
]) {
	test(`a game at ${label} reaches a result with the bot moving on its own`, async ({ page }) => {
		await page.goto('/bot');
		await chooseDifficulty(page, level);
		await page.getByTestId('start-bot').click();
		await expect(board(page)).toBeVisible();
		await expect(page.getByTestId('turn-clock')).toHaveCount(0);

		// playUntilOver waits for the bot's turns without touching the board, so
		// the game can only finish if the bot plays its own moves.
		const moves = await playUntilOver(page);
		expect(moves).toBeGreaterThan(0);

		const netA = Number(await page.getByTestId('result-net-a').textContent());
		const netB = Number(await page.getByTestId('result-net-b').textContent());
		const uncounted = Number(await page.getByTestId('result-uncounted').textContent());
		expect(netA + netB + uncounted).toBe(70);
		await expect(page.getByTestId('turn-clock')).toHaveCount(0);
	});
}

test('the bot opens on its own when it leads', async ({ page }) => {
	await page.goto('/bot');
	await chooseDifficulty(page, 'easy');

	// Who leads is drawn at random. Each try is a fresh game that is abandoned
	// when the human leads, so a few tries reach a game the bot opens.
	for (let attempt = 0; attempt < 24; attempt++) {
		await page.getByTestId('start-bot').click();
		await expect(board(page)).toBeVisible();
		const opening = await turnSeq(page);
		const openingCounts = await readCounts(page);
		expect(openingCounts).toEqual(START_COUNTS);

		// Either the human is offered a move, or the sequence moves on by itself.
		await expect
			.poll(async () => {
				if ((await turnSeq(page)) > opening) return 'bot';
				if ((await page.locator('[data-legal="true"]').count()) > 0) return 'human';
				return 'waiting';
			})
			.not.toBe('waiting');

		if ((await turnSeq(page)) > opening) {
			// The bot moved first with no input from the player.
			expect(await readCounts(page)).not.toEqual(START_COUNTS);
			await expect(page.getByTestId('turn-clock')).toHaveCount(0);
			return;
		}

		await leaveGame(page);
	}
	throw new Error('the bot never led in twenty-four games');
});
