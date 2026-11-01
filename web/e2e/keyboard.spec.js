import { expect, test } from '@playwright/test';
import { board, turnSeq, waitForTurnAfter } from './helpers.js';

test('the focus stays on the board through a keyboard-only turn', async ({ page }) => {
	await page.goto('/local');
	await page.getByTestId('start-local').click();
	await expect(board(page)).toBeVisible();

	// The game opened with the focus nowhere, so it starts on a legal square.
	const legal = page.locator('[data-legal="true"]:focus');
	await expect(legal).toHaveCount(1);
	const square = await legal.getAttribute('data-testid');

	await page.keyboard.press('Enter');
	await expect(page.locator('.picker button:focus')).toHaveCount(1);

	// Changing their mind puts them back on the square they chose.
	await page.keyboard.press('Escape');
	await expect(page.getByTestId(square ?? '')).toBeFocused();

	await page.keyboard.press('Enter');
	await expect(page.locator('.picker button:focus')).toHaveCount(1);
	const before = await turnSeq(page);
	await page.keyboard.press('Enter');
	await waitForTurnAfter(page, before);

	// The arrows went with the move, and the next turn picks the focus up.
	await expect(page.locator('[data-legal="true"]:focus')).toHaveCount(1);
});
