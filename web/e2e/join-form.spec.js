import { expect, test } from '@playwright/test';
import { createRoom, joinRoom, newPlayer, setNickname } from './helpers.js';

test('a pasted invite link joins its room', async ({ browser }) => {
	const owner = await newPlayer(browser, 'An');
	const guest = await newPlayer(browser, 'Bình');
	try {
		const code = await createRoom(owner.page);
		const link = new URL(`/online?code=${code}`, guest.page.url()).href;

		await guest.page.getByTestId('join-code').focus();
		await guest.page.keyboard.insertText(link);
		await guest.page.getByTestId('join-submit').click();

		await expect(guest.page.getByTestId('ready')).toBeVisible();
	} finally {
		await owner.context.close();
		await guest.context.close();
	}
});

test('a name changed after a refused join is the name the room sees', async ({ browser }) => {
	const owner = await newPlayer(browser, 'An');
	const guest = await newPlayer(browser, 'TenCu');
	try {
		const code = await createRoom(owner.page);

		await guest.page.getByTestId('join-code').fill('222222');
		await guest.page.getByTestId('join-submit').click();
		await expect(guest.page.getByTestId('join-error')).toBeVisible();

		await setNickname(guest.page, 'TenMoi');
		await joinRoom(guest.page, code);

		await expect(owner.page.locator('main')).toContainText('TenMoi');
		await expect(owner.page.locator('main')).not.toContainText('TenCu');
	} finally {
		await owner.context.close();
		await guest.context.close();
	}
});

test('a blank name joins under the default the hint promises', async ({ browser }) => {
	const owner = await newPlayer(browser, 'An');
	const guest = await newPlayer(browser, 'Bình');
	try {
		const code = await createRoom(owner.page);

		await setNickname(guest.page, '');
		await joinRoom(guest.page, code);

		await expect(owner.page.locator('main')).toContainText('Người chơi');
	} finally {
		await owner.context.close();
		await guest.context.close();
	}
});

test('a reload after a refused join reports no lost game', async ({ browser }) => {
	const player = await newPlayer(browser, 'An');
	try {
		await player.page.getByTestId('join-code').fill('222222');
		await player.page.getByTestId('join-submit').click();
		await expect(player.page.getByTestId('join-error')).toBeVisible();

		await player.page.reload();

		await expect(player.page.getByTestId('create-room')).toBeVisible();
		await expect(player.page.getByTestId('resume-failed')).toHaveCount(0);
	} finally {
		await player.context.close();
	}
});

test('a code a Vietnamese input method changed says what to do about it', async ({ browser }) => {
	const player = await newPlayer(browser, 'An');
	try {
		await player.page.getByTestId('join-code').fill('Đ3ÂB');
		await player.page.getByTestId('join-submit').click();

		await expect(player.page.locator('main')).toContainText('tắt bộ gõ tiếng Việt');
	} finally {
		await player.context.close();
	}
});
