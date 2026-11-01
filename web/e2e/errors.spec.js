import { expect, test } from '@playwright/test';
import { createRoom, joinRoom, newPlayer } from './helpers.js';

test('an unknown room code shows the Vietnamese not-found message', async ({ browser }) => {
	const player = await newPlayer(browser, 'An');
	try {
		// Six characters, so the form accepts it and the server has to answer.
		await player.page.getByTestId('join-code').fill('ZZZZZZ');
		await player.page.getByTestId('join-submit').click();

		await expect(player.page.getByTestId('join-error')).toContainText(
			'Không tìm thấy phòng với mã này.'
		);
		// Still on the join form, so the player can try another code.
		await expect(player.page.getByTestId('join-submit')).toBeVisible();
	} finally {
		await player.context.close();
	}
});

test('a third player is refused when the room is full', async ({ browser }) => {
	const owner = await newPlayer(browser, 'An');
	const guest = await newPlayer(browser, 'Bình');
	const third = await newPlayer(browser, 'Cường');
	try {
		const code = await createRoom(owner.page);
		await joinRoom(guest.page, code);
		await expect(owner.page.getByTestId('player-count')).toHaveText(/2\/2/);

		await third.page.getByTestId('join-code').fill(code);
		await third.page.getByTestId('join-submit').click();

		await expect(third.page.getByTestId('join-error')).toContainText('Phòng đã đủ người.');
		// The two seated players are not disturbed by the refusal.
		await expect(owner.page.getByTestId('player-count')).toHaveText(/2\/2/);
		await expect(owner.page.getByTestId('start-game')).toBeVisible();
	} finally {
		await owner.context.close();
		await guest.context.close();
		await third.context.close();
	}
});
