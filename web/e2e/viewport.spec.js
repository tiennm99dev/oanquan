import { expect, test } from '@playwright/test';
import {
	START_COUNTS,
	board,
	createRoom,
	forfeit,
	joinRoom,
	newPlayer,
	playUntilOver,
	readCounts,
	readyAndStart,
	seatOnTurn,
	squareOf,
	turnSeq,
	waitForTurnAfter
} from './helpers.js';

/** A phone-sized screen, the narrowest the layout must hold. */
const PHONE = { width: 360, height: 740 };

/** The smallest touch target the layout promises, in CSS pixels. */
const MIN_TOUCH_PX = 44;

test.describe('the result table at phone width', () => {
	const SMALL_PHONE = { width: 360, height: 640 };

	for (const [label, ownerName, guestName] of [
		['short names', 'An', 'Bình'],
		['ordinary full names', 'Nguyễn Văn An', 'Trần Thị Bình'],
		['names at the length limit', 'Nguyễn Thị Thuỳ Dươn', 'Trương Hoàng Minh An'],
		['one long word', 'Nguyenvanbinhminhhai', 'Tranthibinhminhhaiya']
	]) {
		test(`holds together with ${label}`, async ({ browser }) => {
			const owner = await newPlayer(browser, ownerName, { viewport: SMALL_PHONE });
			const guest = await newPlayer(browser, guestName, { viewport: SMALL_PHONE });
			try {
				const code = await createRoom(owner.page);
				await joinRoom(guest.page, code);
				await readyAndStart(owner.page, guest.page);
				await expect(board(guest.page)).toBeVisible();
				await forfeit(owner.page);

				const result = guest.page.getByTestId('result');
				await expect(result).toBeVisible();

				const size = await result.evaluate((panel) => {
					const table = panel.querySelector('table');
					const rowHeader = table.querySelector('tbody th');
					const main = document.querySelector('main');
					return {
						panelHeight: panel.getBoundingClientRect().height,
						tableScroll: table.scrollWidth,
						panelInner: panel.clientWidth,
						rowHeaderHeight: rowHeader.getBoundingClientRect().height,
						rowHeaderWidth: rowHeader.getBoundingClientRect().width,
						mainScroll: main.scrollWidth,
						mainClient: main.clientWidth
					};
				});

				expect(size.mainScroll, 'nothing scrolls the page sideways').toBeLessThanOrEqual(size.mainClient);
				expect(size.tableScroll, 'the table fits its panel').toBeLessThanOrEqual(size.panelInner);
				// One line, at any name length, wide enough to read as words.
				expect(size.rowHeaderHeight, 'a row label stays on one line').toBeLessThan(40);
				expect(size.rowHeaderWidth, 'a row label keeps its width').toBeGreaterThan(70);
				expect(size.panelHeight, 'the verdict fits one screen').toBeLessThan(SMALL_PHONE.height);
			} finally {
				await owner.context.close();
				await guest.context.close();
			}
		});
	}
});

test.describe('the next game at phone width', () => {
	const SMALL_PHONE = { width: 360, height: 640 };

	/**
	 * Whether the control is inside the part of the scrolling page a player can
	 * see, without them having scrolled at all.
	 * @param {import('@playwright/test').Locator} control
	 */
	async function isOnScreen(control) {
		return control.evaluate((el) => {
			const box = el.getBoundingClientRect();
			const seen = document.querySelector('main').getBoundingClientRect();
			return box.top >= seen.top && box.bottom <= seen.bottom;
		});
	}

	test('the result shows both players how to start the next game', async ({ browser }) => {
		const owner = await newPlayer(browser, 'Nguyễn Thị Thuỳ Dươn', { viewport: SMALL_PHONE });
		const guest = await newPlayer(browser, 'Trương Hoàng Minh An', { viewport: SMALL_PHONE });
		try {
			const code = await createRoom(owner.page);
			await joinRoom(guest.page, code);
			await readyAndStart(owner.page, guest.page);
			await expect(board(guest.page)).toBeVisible();
			await playUntilOver([owner.page, guest.page], { clock: true });

			for (const [page, testid] of [
				[owner.page, 'start-game'],
				[guest.page, 'ready']
			]) {
				const control = page.getByTestId(testid);
				await expect(control).toBeVisible();
				await expect.poll(() => isOnScreen(control), `${testid} needs no scrolling`).toBe(true);
				const box = await control.boundingBox();
				expect(box.height, `${testid} height`).toBeGreaterThanOrEqual(MIN_TOUCH_PX);
			}
			await expect
				.poll(() => isOnScreen(guest.page.getByTestId('result').locator('h2')), 'the verdict stays in view')
				.toBe(true);

			// The control works from there, and the next game starts.
			await readyAndStart(owner.page, guest.page);
			await expect(guest.page.getByTestId('result')).toBeHidden();
		} finally {
			await owner.context.close();
			await guest.context.close();
		}
	});
});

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
