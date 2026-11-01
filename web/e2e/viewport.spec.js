import { expect, test } from '@playwright/test';
import { START_COUNTS, board, readCounts, seatOnTurn, squareOf, turnSeq, waitForTurnAfter } from './helpers.js';

/** A phone-sized screen, the narrowest the layout must hold. */
const PHONE = { width: 360, height: 740 };

/** The smallest touch target the layout promises, in CSS pixels. */
const MIN_TOUCH_PX = 44;

test.describe('phone-sized viewport', () => {
	test.use({ viewport: PHONE });

	test('every square and direction button is visible, tappable and on screen', async ({ page }) => {
		await page.goto('/local');
		await page.getByTestId('start-local').click();
		await expect(board(page)).toBeVisible();

		const leader = await seatOnTurn(page);
		const legal = page.locator('[data-legal="true"]');
		await expect(legal.first()).toBeVisible();

		// No horizontal scroll: the page is no wider than the screen.
		const scroll = await page.evaluate(() => ({
			scrollWidth: document.documentElement.scrollWidth,
			clientWidth: document.documentElement.clientWidth
		}));
		expect(scroll.scrollWidth).toBeLessThanOrEqual(scroll.clientWidth);

		for (let i = 0; i < 12; i++) {
			const square = squareOf(page, i);
			await expect(square).toBeVisible();
			const box = await square.boundingBox();
			expect(box, `square ${i} has a box`).not.toBeNull();
			expect(box.x, `square ${i} starts on screen`).toBeGreaterThanOrEqual(0);
			expect(box.x + box.width, `square ${i} ends on screen`).toBeLessThanOrEqual(PHONE.width);
			expect(box.width, `square ${i} width`).toBeGreaterThanOrEqual(MIN_TOUCH_PX);
			expect(box.height, `square ${i} height`).toBeGreaterThanOrEqual(MIN_TOUCH_PX);
		}

		// Choosing a square brings up both direction buttons, each on screen.
		const before = await turnSeq(page);
		await squareOf(page, leader === 'a' ? 1 : 7).click();
		for (const testid of ['dir-ccw', 'dir-cw']) {
			const button = page.getByTestId(testid);
			await expect(button).toBeVisible();
			await expect(button).toBeEnabled();
			const box = await button.boundingBox();
			expect(box.x).toBeGreaterThanOrEqual(0);
			expect(box.x + box.width).toBeLessThanOrEqual(PHONE.width);
			expect(box.height, `${testid} height`).toBeGreaterThanOrEqual(MIN_TOUCH_PX);
		}

		// The opening move goes through from this screen.
		await page.getByTestId('dir-ccw').click();
		await waitForTurnAfter(page, before);
		expect(await readCounts(page)).not.toEqual(START_COUNTS);
	});
});
