import { expect, test } from '@playwright/test';
import { board, createRoom, joinRoom, newPlayer, readyAndStart, say } from './helpers.js';

/** A phone, where the chat folds under the board. */
const PHONE = { width: 360, height: 640 };

/**
 * Two phone players in a started game. Chat is folded by then on both.
 * @param {import('@playwright/test').Browser} browser
 */
async function phoneGame(browser) {
	const owner = await newPlayer(browser, 'An', { viewport: PHONE });
	const guest = await newPlayer(browser, 'Bình', { viewport: PHONE });
	const code = await createRoom(owner.page);
	await joinRoom(guest.page, code);
	await readyAndStart(owner.page, guest.page);
	await expect(board(owner.page)).toBeVisible();
	await expect(board(guest.page)).toBeVisible();
	await expect(owner.page.getByTestId('chat-toggle')).toHaveAttribute('aria-expanded', 'false');
	await expect(guest.page.getByTestId('chat-toggle')).toHaveAttribute('aria-expanded', 'false');
	return { owner, guest };
}

test('chat stays open and keeps the focus when a line arrives during a game', async ({ browser }) => {
	const { owner, guest } = await phoneGame(browser);
	try {
		await guest.page.getByTestId('chat-toggle').click();
		const field = guest.page.getByTestId('chat-input');
		await field.click();
		await field.pressSequentially('đang gõ');

		await owner.page.getByTestId('chat-toggle').click();
		await say(owner.page, 'Chào Bình');

		await expect(guest.page.getByTestId('chat-log')).toContainText('Chào Bình');
		await expect(guest.page.getByTestId('chat-toggle')).toHaveAttribute('aria-expanded', 'true');
		await expect(field).toBeFocused();
		await expect(field).toHaveValue('đang gõ');
	} finally {
		await owner.context.close();
		await guest.context.close();
	}
});

test('reopening a folded chat shows the newest line', async ({ browser }) => {
	test.setTimeout(90_000);
	const { owner, guest } = await phoneGame(browser);
	try {
		await owner.page.getByTestId('chat-toggle').click();
		for (let i = 1; i <= 12; i += 1) {
			await say(owner.page, `Dòng số ${i}`);
			await expect(owner.page.getByTestId('chat-log')).toContainText(`Dòng số ${i}`);
			// The server takes two chat lines a second.
			await owner.page.waitForTimeout(550);
		}
		await expect(guest.page.getByTestId('chat-unread')).toBeVisible();

		await guest.page.getByTestId('chat-toggle').click();

		const log = guest.page.getByTestId('chat-log');
		await expect(log).toContainText('Dòng số 12');
		await expect
			.poll(() => log.evaluate((el) => el.scrollHeight - el.scrollTop - el.clientHeight))
			.toBeLessThanOrEqual(1);
	} finally {
		await owner.context.close();
		await guest.context.close();
	}
});
