import { expect, test } from '@playwright/test';
import { board, currentMover, newPlayer, seatOnTurn } from './helpers.js';

test('two quick-match players are paired and the game starts by itself', async ({ browser }) => {
	const first = await newPlayer(browser, 'An');
	const second = await newPlayer(browser, 'Bình');
	try {
		await first.page.getByTestId('quick-match').click();
		await expect(first.page.getByTestId('cancel-quick-match')).toBeVisible();

		await second.page.getByTestId('quick-match').click();

		// No lobby and no Start button: the match begins on its own.
		for (const page of [first.page, second.page]) {
			await expect(board(page)).toBeVisible();
			await expect(page.getByTestId('start-game')).toHaveCount(0);
		}
		const mover = await currentMover([first.page, second.page]);
		expect(mover).not.toBe('over');
		await seatOnTurn(mover);
	} finally {
		await first.context.close();
		await second.context.close();
	}
});

test('cancelling a quick match leaves the queue', async ({ browser }) => {
	const leaver = await newPlayer(browser, 'An');
	const later = await newPlayer(browser, 'Bình');
	try {
		await leaver.page.getByTestId('quick-match').click();
		await expect(leaver.page.getByTestId('cancel-quick-match')).toBeVisible();
		await leaver.page.getByTestId('cancel-quick-match').click();
		await expect(leaver.page.getByTestId('quick-match')).toBeVisible();

		// If the cancelled player were still queued, this one would be paired
		// with them on the spot. Staying in the queue shows the cancel went through.
		await later.page.getByTestId('quick-match').click();
		await expect(later.page.getByTestId('cancel-quick-match')).toBeVisible();
		await expect(board(later.page)).toHaveCount(0);

		await later.page.getByTestId('cancel-quick-match').click();
		await expect(later.page.getByTestId('quick-match')).toBeVisible();
	} finally {
		await leaver.context.close();
		await later.context.close();
	}
});
