import { expect, test } from '@playwright/test';
import {
	START_COUNTS,
	board,
	createRoom,
	currentMover,
	joinRoom,
	meanRowY,
	newPlayer,
	playOneMove,
	playUntilOver,
	readCounts,
	readyAndStart,
	rowOf,
	say,
	seatOnTurn,
	turnSeq
} from './helpers.js';

test('two players meet in a room, play a full game, and play again from the lobby', async ({
	browser
}) => {
	test.setTimeout(120_000);
	const owner = await newPlayer(browser, 'An');
	const guest = await newPlayer(browser, 'Bình');
	const pages = [owner.page, guest.page];
	try {
		const code = await createRoom(owner.page);
		await joinRoom(guest.page, code);
		await expect(owner.page.getByTestId('player-count')).toHaveText(/2\/2/);
		await expect(guest.page.getByTestId('player-count')).toHaveText(/2\/2/);

		await say(owner.page, 'Chào Bình');
		await expect(guest.page.getByTestId('chat-log')).toContainText('Chào Bình');
		await say(guest.page, 'Chào An');
		await expect(owner.page.getByTestId('chat-log')).toContainText('Chào An');

		await readyAndStart(owner.page, guest.page);
		await expect(board(owner.page)).toBeVisible();
		await expect(board(guest.page)).toBeVisible();

		// Both pages hold the same stones at the same squares, though each has its
		// own seat, and the player on turn sees their own row along the bottom.
		await expect.poll(() => readCounts(owner.page)).toEqual(START_COUNTS);
		await expect.poll(() => readCounts(guest.page)).toEqual(START_COUNTS);
		const firstMover = await currentMover(pages);
		expect(firstMover).not.toBe('over');
		const firstSeat = await seatOnTurn(firstMover);
		const otherSeat = firstSeat === 'a' ? 'b' : 'a';
		expect(await meanRowY(firstMover, rowOf(firstSeat))).toBeGreaterThan(
			await meanRowY(firstMover, rowOf(otherSeat))
		);

		await playUntilOver(pages, { clock: true });

		for (const page of pages) {
			await expect(page.getByTestId('result')).toBeVisible();
			// Nothing to rematch against in a room: the next game is agreed in the lobby.
			await expect(page.getByTestId('rematch')).toHaveCount(0);
		}

		const winner = await owner.page.getByTestId('result').getAttribute('data-winner');
		await expect(guest.page.getByTestId('result')).toHaveAttribute('data-winner', winner ?? '');
		const netsOf = (page) =>
			Promise.all([
				page.getByTestId('result-net-a').textContent(),
				page.getByTestId('result-net-b').textContent(),
				page.getByTestId('result-uncounted').textContent()
			]);
		const [ownerNets, guestNets] = await Promise.all([netsOf(owner.page), netsOf(guest.page)]);
		expect(guestNets).toEqual(ownerNets);
		const [netA, netB, uncounted] = ownerNets.map(Number);
		expect(netA + netB + uncounted).toBe(70);

		// Back in the lobby. Both players ready again, and the next game opens with
		// the other player on the first move.
		await expect(guest.page.getByTestId('my-ready')).toHaveText('Chưa sẵn sàng');
		await readyAndStart(owner.page, guest.page);
		// The board is on screen during the old result too, so wait for that result
		// to clear before the new game counts as started.
		for (const page of pages) await expect(page.getByTestId('result')).toHaveCount(0);
		const secondMover = await currentMover(pages);
		expect(secondMover).not.toBe('over');
		expect(secondMover).not.toBe(firstMover);

		// The second game is live: the move reaches the server and the sequence moves.
		const before = await turnSeq(secondMover);
		await playOneMove(secondMover);
		expect(await turnSeq(secondMover)).toBeGreaterThan(before);
	} finally {
		await owner.context.close();
		await guest.context.close();
	}
});
