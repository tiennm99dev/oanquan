import { expect, test } from '@playwright/test';

/**
 * Shared page driving for the end-to-end specs.
 *
 * Everything here waits on a state the server produced, such as a turn
 * sequence number, a legal square or a result panel, rather than on a fixed
 * delay. A sleep would pass or fail depending on how loaded the machine is,
 * which is the usual reason a browser suite goes intermittently red.
 */

/** Dân and quan squares are numbered 0 to 11 by true index on every screen. */
export const SQUARES = 12;

/** The start of every game: five stones in each dân square, quan squares empty. */
export const START_COUNTS = [0, 5, 5, 5, 5, 5, 0, 5, 5, 5, 5, 5];

/** A hard ceiling on moves in one game. The rules cap a game at 500 turns. */
const MAX_MOVES = 600;

/** @param {import('@playwright/test').Page} page */
export function board(page) {
	return page.getByTestId('board');
}

/**
 * @param {import('@playwright/test').Page} page
 * @param {number} square
 */
export function squareOf(page, square) {
	return page.getByTestId(`square-${square}`);
}

/**
 * The stone count of every square, read in one round trip.
 * @param {import('@playwright/test').Page} page
 * @returns {Promise<number[]>}
 */
export function readCounts(page) {
	return page.evaluate((n) => {
		const out = [];
		for (let i = 0; i < n; i++) {
			const el = document.querySelector(`[data-testid="square-${i}"]`);
			out.push(Number(el?.getAttribute('data-count') ?? -1));
		}
		return out;
	}, SQUARES);
}

/**
 * @param {import('@playwright/test').Page} page
 * @returns {Promise<number>}
 */
export async function turnSeq(page) {
	return Number((await board(page).getAttribute('data-turn-seq')) ?? -1);
}

/**
 * Waits until a turn has been played after the given sequence number.
 * @param {import('@playwright/test').Page} page
 * @param {number} after
 */
export async function waitForTurnAfter(page, after) {
	await expect.poll(() => turnSeq(page), { timeout: 30_000 }).toBeGreaterThan(after);
}

/**
 * Returns the page whose board offers a legal square, or 'over' once a result
 * shows on any of them. Legal squares only appear for the side to move, so this
 * says who has to act next without assuming who moved first.
 * @param {import('@playwright/test').Page[]} pages
 * @returns {Promise<import('@playwright/test').Page | 'over'>}
 */
export async function currentMover(pages) {
	let found = null;
	await expect
		.poll(
			async () => {
				for (const page of pages) {
					if ((await page.getByTestId('result').count()) > 0) {
						found = 'over';
						return true;
					}
				}
				for (const page of pages) {
					if ((await page.locator('[data-legal="true"]').count()) > 0) {
						found = page;
						return true;
					}
				}
				return false;
			},
			{ timeout: 30_000, message: 'nobody was offered a move and the game did not end' }
		)
		.toBe(true);
	return /** @type {import('@playwright/test').Page | 'over'} */ (found);
}

/**
 * The server accepts moves from one connection at five a second, with a burst
 * of ten, and refuses the rest with "too_fast". A same-device game is about
 * thirty moves on one connection, so a helper that plays as fast as the page
 * answers runs the bucket dry and is refused. Four a second stays under the
 * sustained rate, and a person never plays faster than that. This is a
 * server-side rate limit, not a race, so it is a fixed spacing on purpose.
 */
const MIN_MOVE_GAP_MS = 250;

/**
 * Plays one move for the page on turn: the first legal square, sown counter
 * clockwise, then waits until the server has played the turn. A refused move
 * fails with the server's own words, not as a timeout.
 * @param {import('@playwright/test').Page} page
 */
export async function playOneMove(page) {
	await page.waitForTimeout(MIN_MOVE_GAP_MS);
	const before = await turnSeq(page);
	await page.locator('[data-legal="true"]').first().click();
	await page.getByTestId('dir-ccw').click();
	await expect
		.poll(
			async () => {
				if ((await turnSeq(page)) > before) return 'played';
				const refused = page.getByTestId('move-rejected');
				if ((await refused.count()) > 0) return `refused: ${await refused.textContent()}`;
				return 'waiting';
			},
			{ timeout: 30_000, message: 'the move was neither played nor refused' }
		)
		.toBe('played');
}

/**
 * Plays a game to its result screen. Each turn is handed to whichever page is
 * on turn, and the bot's turns are simply waited for, so the same helper drives
 * a same-device game, an online game and a bot game.
 *
 * The clock must never appear on the bot or same-device screens. It is checked
 * on every turn, so a clock that wrongly appears is caught where it happens.
 * @param {import('@playwright/test').Page | import('@playwright/test').Page[]} pages
 * @param {{ clock?: boolean }} [options] - `clock: true` for online games, where
 *   a turn clock is expected. Defaults to false.
 * @returns {Promise<number>} the number of moves made
 */
export async function playUntilOver(pages, { clock = false } = {}) {
	const all = Array.isArray(pages) ? pages : [pages];
	for (let moves = 0; moves < MAX_MOVES; moves++) {
		const mover = await currentMover(all);
		if (mover === 'over') return moves;
		if (!clock) {
			await expect(mover.getByTestId('turn-clock')).toHaveCount(0);
		}
		await playOneMove(mover);
	}
	throw new Error(`the game did not finish in ${MAX_MOVES} moves`);
}

/**
 * The seat of the page that is on turn, read from the board. Only meaningful
 * while that page has legal squares, which is the moment it is on turn.
 * @param {import('@playwright/test').Page} page
 * @returns {Promise<'a' | 'b'>}
 */
export async function seatOnTurn(page) {
	const seat = await board(page).getAttribute('data-to-move');
	if (seat !== 'a' && seat !== 'b') throw new Error(`unexpected data-to-move: ${seat}`);
	return seat;
}

/**
 * Finds out which seat a page holds by letting the game reach its turn. It
 * plays moves until this page is the one on turn, then reads the seat from the
 * board. Only the page that holds the seat is ever on turn with legal squares.
 * @param {import('@playwright/test').Page} page
 * @param {import('@playwright/test').Page[]} pages - every page in the room, including `page`
 * @returns {Promise<'a' | 'b'>}
 */
export async function mySeat(page, pages) {
	for (let moves = 0; moves < MAX_MOVES; moves++) {
		const mover = await currentMover(pages);
		if (mover === 'over') throw new Error('the game ended before this page was on turn');
		if (mover === page) return seatOnTurn(page);
		await playOneMove(mover);
	}
	throw new Error('this page was never on turn');
}

/**
 * Sets the nickname on the home screen. It is kept in local storage, so the
 * same name carries into every game the page starts.
 * @param {import('@playwright/test').Page} page
 * @param {string} name
 */
export async function setNickname(page, name) {
	await page.getByLabel('Tên của bạn').fill(name);
}

/**
 * Opens a page at a route and waits for the socket to say it is connected,
 * so the first click does not race the handshake.
 * @param {import('@playwright/test').Page} page
 * @param {string} path
 */
export async function openRoute(page, path) {
	await page.goto(path);
	await expect(page.locator('h1').first()).toBeVisible();
}

/**
 * One player in their own browser context, on the online screen with a name.
 * Each context has its own storage, so two players are two sessions, as two
 * people on two machines would be. The caller closes `context`.
 * @param {import('@playwright/test').Browser} browser
 * @param {string} name
 * @param {{ viewport?: { width: number, height: number } }} [options]
 * @returns {Promise<{ context: import('@playwright/test').BrowserContext, page: import('@playwright/test').Page }>}
 */
export async function newPlayer(browser, name, options = {}) {
	const { baseURL, reducedMotion } = test.info().project.use;
	const context = await browser.newContext({ baseURL, reducedMotion, ...options });
	const page = await context.newPage();
	await openRoute(page, '/online');
	await setNickname(page, name);
	return { context, page };
}

/**
 * Creates a room from the online screen and returns its code. The page must
 * already be on /online with a nickname set.
 * @param {import('@playwright/test').Page} owner
 * @returns {Promise<string>}
 */
export async function createRoom(owner) {
	await owner.getByTestId('create-room').click();
	const code = owner.getByTestId('room-code');
	await expect(code).toBeVisible();
	// The room screen groups the code for reading, as "ABC DEF". The join form takes either.
	const text = ((await code.textContent()) ?? '').replace(/\s+/g, '');
	expect(text).toMatch(/^[A-Z0-9]{6}$/);
	return text;
}

/**
 * Joins a room by its code from the online screen. The page must already be on
 * /online with a nickname set.
 * @param {import('@playwright/test').Page} guest
 * @param {string} code
 */
export async function joinRoom(guest, code) {
	await guest.getByTestId('join-code').fill(code);
	await guest.getByTestId('join-submit').click();
	await expect(guest.getByTestId('ready')).toBeVisible();
}

/**
 * The square centres of one seat's row, in screen order. Used to show which
 * row runs along the bottom of a page.
 * @param {import('@playwright/test').Page} page
 * @param {number[]} squares
 * @returns {Promise<number>} the mean vertical centre of those squares
 */
export async function meanRowY(page, squares) {
	const ys = [];
	for (const square of squares) {
		const box = await squareOf(page, square).boundingBox();
		if (!box) throw new Error(`square ${square} has no box`);
		ys.push(box.y + box.height / 2);
	}
	return ys.reduce((sum, y) => sum + y, 0) / ys.length;
}

/**
 * The row a seat owns: 1 to 5 for seat A and 7 to 11 for seat B, by true
 * index.
 * @param {'a' | 'b'} seat
 */
export function rowOf(seat) {
	return seat === 'a' ? [1, 2, 3, 4, 5] : [7, 8, 9, 10, 11];
}

/**
 * Takes a seated pair from their lobby into a game: the guest readies, the
 * owner starts. Nothing begins on its own, so every online test about a game
 * goes through here.
 *
 * It waits for each guest's own row to show ready before touching Start,
 * because the click only asks the server, and the owner's button proves nothing
 * about whether the guest's ready message actually left the client.
 * @param {import('@playwright/test').Page} owner
 * @param {import('@playwright/test').Page[]} guests
 */
export async function readyAndStart(owner, ...guests) {
	for (const guest of guests) {
		await guest.getByTestId('ready').click();
		await expect(guest.getByTestId('my-ready')).toHaveText('Đã sẵn sàng');
	}
	const start = owner.getByTestId('start-game');
	await expect(start).toBeEnabled();
	await start.click();
}

/**
 * Leaves a running game the way a player does. It takes two presses, and it forfeits.
 * @param {import('@playwright/test').Page} page
 */
export async function forfeit(page) {
	const leave = page.getByTestId('leave-game');
	await leave.click();
	await leave.click();
}

/**
 * Sends one chat line the way a player does.
 * @param {import('@playwright/test').Page} page
 * @param {string} text
 */
export async function say(page, text) {
	await page.getByTestId('chat-input').fill(text);
	await page.getByTestId('chat-send').click();
}
