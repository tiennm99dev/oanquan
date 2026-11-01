import { expect, test } from '@playwright/test';
import { cuttableSocket, freezableSocket } from './socket-cut.js';
import {
	START_COUNTS,
	board,
	createRoom,
	currentMover,
	forfeit,
	joinRoom,
	mySeat,
	newPlayer,
	playOneMove,
	readCounts,
	readyAndStart,
	turnSeq
} from './helpers.js';

/** The banner shown while the socket is down and retrying. */
const RECONNECTING = 'Mất kết nối, đang thử lại…';

/**
 * Two players in a started online game. Returns the pages in seat order of
 * arrival, which is all the tests need.
 * @param {import('@playwright/test').Browser} browser
 * @param {{ guestCut?: boolean }} [options] - `guestCut` routes the guest's
 *   socket before anything connects, so the cut can be made later.
 */
async function startedGame(browser, { guestCut = false } = {}) {
	const owner = await newPlayer(browser, 'An');
	const guest = await newPlayer(browser, 'Bình');
	const cut = guestCut ? await cuttableSocket(guest.page) : null;
	const code = await createRoom(owner.page);
	await joinRoom(guest.page, code);
	await readyAndStart(owner.page, guest.page);
	await expect(board(owner.page)).toBeVisible();
	await expect(board(guest.page)).toBeVisible();
	return { owner, guest, cut, pages: [owner.page, guest.page] };
}

test.describe('reconnect', () => {
	test('a reload mid-game returns the same board', async ({ browser }) => {
		const { owner, guest, pages } = await startedGame(browser);
		try {
			await playOneMove(await currentMover(pages));
			const seq = await turnSeq(guest.page);
			await expect.poll(() => turnSeq(owner.page)).toBe(seq);
			const counts = await readCounts(guest.page);
			expect(counts).not.toEqual(START_COUNTS);

			await guest.page.reload();

			await expect(board(guest.page)).toBeVisible();
			await expect.poll(() => turnSeq(guest.page)).toBe(seq);
			expect(await readCounts(guest.page)).toEqual(counts);

			// The opponent sees the player back: no away banner remains.
			await expect(owner.page.locator('[data-testid^="away-"]')).toHaveCount(0);
		} finally {
			await owner.context.close();
			await guest.context.close();
		}
	});

	test('a dropped socket reconnects and the game carries on', async ({ browser }) => {
		const { owner, guest, cut, pages } = await startedGame(browser, { guestCut: true });
		try {
			await playOneMove(await currentMover(pages));
			const seq = await turnSeq(guest.page);

			// Refuse reconnects for a while, so the outage is visible to the player.
			await cut?.cut({ sustained: true });
			await expect(guest.page.getByText(RECONNECTING)).toBeVisible();

			cut?.restore();
			await expect(guest.page.getByText(RECONNECTING)).toHaveCount(0, { timeout: 30_000 });

			// The same game: the sequence did not reset, and a move still lands.
			await expect.poll(() => turnSeq(guest.page)).toBe(seq);
			await playOneMove(await currentMover(pages));
			await expect(board(guest.page)).toBeVisible();
		} finally {
			await owner.context.close();
			await guest.context.close();
		}
	});

	test('a game that ended over a silent socket shows its result after the resume', async ({
		browser
	}) => {
		const owner = await newPlayer(browser, 'An');
		const guest = await newPlayer(browser, 'Bình');
		const socket = await freezableSocket(guest.page);
		try {
			const code = await createRoom(owner.page);
			await joinRoom(guest.page, code);
			await readyAndStart(owner.page, guest.page);
			await expect(board(guest.page)).toBeVisible();

			// The guest's path goes silent, the owner gives up, and the server queues
			// the result to a socket it still believes in.
			socket.freeze();
			await forfeit(owner.page);
			await expect(owner.page.getByTestId('create-room')).toBeVisible();
			await expect(guest.page.getByTestId('result')).toHaveCount(0);

			// The client now believes it is playing when it resumes into the lobby.
			await socket.dropBrowserSide();

			const result = guest.page.getByTestId('result');
			await expect(result).toBeVisible();
			await expect(result).toHaveAttribute('data-reason', 'opponent_left');
			await expect(guest.page.getByTestId('leave-room')).toBeVisible();
			await expect(guest.page.getByTestId('leave-game')).toHaveCount(0);

			// And a refresh shows the verdict again, with the name of who left.
			await guest.page.reload();
			await expect(result).toBeVisible();
			await expect(result).toContainText('Bạn thắng vì đối thủ bỏ cuộc.');
			await expect(result).toContainText('An');
		} finally {
			await owner.context.close();
			await guest.context.close();
		}
	});

	test('a silent socket is replaced inside the window that keeps the seat', async ({ browser }) => {
		const owner = await newPlayer(browser, 'An');
		const guest = await newPlayer(browser, 'Bình');
		const socket = await freezableSocket(guest.page);
		const pages = [owner.page, guest.page];
		try {
			const code = await createRoom(owner.page);
			await joinRoom(guest.page, code);
			await readyAndStart(owner.page, guest.page);
			await expect(board(guest.page)).toBeVisible();
			const seq = await turnSeq(guest.page);

			socket.freeze();

			// Silence for the liveness timeout, plus one ping interval for the check to
			// come round. That is under the 25 seconds this server holds the seat.
			await expect.poll(socket.connections, { timeout: 22_000 }).toBe(2);

			await expect(board(guest.page)).toBeVisible();
			await expect.poll(() => turnSeq(guest.page)).toBe(seq);
			await expect(owner.page.getByTestId('result')).toHaveCount(0);
			await playOneMove(await currentMover(pages));
		} finally {
			await owner.context.close();
			await guest.context.close();
		}
	});

	test('a closed tab forfeits to the player who stayed', async ({ browser }) => {
		test.setTimeout(90_000);
		const { owner, guest, pages } = await startedGame(browser);
		try {
			// Which seat stayed matters for the verdict, so find it while both are in.
			const stayedSeat = await mySeat(guest.page, pages);
			const leaverSeat = stayedSeat === 'a' ? 'b' : 'a';

			// The verdict must hold even when the leaver is ahead, which is the case
			// the forfeit rule exists for. Play on, within a bounded number of turns,
			// until the leaver leads on captured stones.
			const captured = async (seat) =>
				Number(await guest.page.getByTestId(`captured-${seat}`).textContent());
			let leaverAhead = false;
			for (let moves = 0; moves < 40; moves++) {
				if ((await captured(leaverSeat)) > (await captured(stayedSeat))) {
					leaverAhead = true;
					break;
				}
				const mover = await currentMover(pages);
				if (mover === 'over') break;
				await playOneMove(mover);
			}
			test.info().annotations.push({ type: 'leaver-ahead-when-closed', description: String(leaverAhead) });

			// Closing the context drops the socket for good. The server holds the
			// seat for the grace window, then the other player wins by forfeit.
			await owner.context.close();

			const result = guest.page.getByTestId('result');
			await expect(result).toBeVisible({ timeout: 60_000 });
			await expect(result).toHaveAttribute('data-reason', 'opponent_left');
			await expect(result).toHaveAttribute('data-winner', stayedSeat);
		} finally {
			await owner.context.close().catch(() => {});
			await guest.context.close();
		}
	});
});
