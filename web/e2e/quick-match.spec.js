import { expect, test } from '@playwright/test';
import { board, currentMover, newPlayer, seatOnTurn } from './helpers.js';
import { cuttableSocket } from './socket-cut.js';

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

test('a dropped socket goes back in the queue by itself', async ({ browser }) => {
	const first = await newPlayer(browser, 'An');
	const second = await newPlayer(browser, 'Bình');
	const third = await newPlayer(browser, 'Cường');
	const socket = await cuttableSocket(first.page);
	try {
		await first.page.getByTestId('quick-match').click();
		await expect(first.page.getByTestId('cancel-quick-match')).toBeVisible();

		await socket.cut();
		await expect(first.page.getByTestId('cancel-quick-match')).toBeVisible();
		await expect(first.page.getByText('Đã kết nối')).toBeVisible();

		// A routed close does not always reach the server, so the old connection may
		// still hold the first place in line. Two strangers cover either case.
		await second.page.getByTestId('quick-match').click();
		await expect(second.page.getByTestId('cancel-quick-match').or(board(second.page))).toBeVisible();
		await third.page.getByTestId('quick-match').click();

		await expect(board(first.page)).toBeVisible();
		await expect(first.page.getByTestId('resume-failed')).toHaveCount(0);
	} finally {
		await first.context.close();
		await second.context.close();
		await third.context.close();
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
