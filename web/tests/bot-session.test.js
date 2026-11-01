// The lifecycle these tests cover is where a screen could infer "start a game"
// from the board being empty. Clearing the board for "Chơi lại" trips that
// inference, so it would send two start messages, and the server would build two
// rooms that then fight over one socket. A request is a stored intent, and the
// first test here is the one that would catch it.

import { describe, expect, it } from 'vitest';
import { createBotSession } from '../src/lib/stores/bot-session.svelte.js';

/** Records what reached the socket. */
function recorder(accepted = true) {
	/** @type {number[]} */
	const sent = [];
	return {
		sent,
		start: (/** @type {number} */ choice) => {
			sent.push(choice);
			return accepted;
		}
	};
}

describe('requesting a game', () => {
	it('holds the request until the socket is open', () => {
		const r = recorder();
		const session = createBotSession(r);

		session.request(2);
		expect(session.flush(false)).toBe(false);
		expect(r.sent).toEqual([]);

		expect(session.flush(true)).toBe(true);
		expect(r.sent).toEqual([2]);
	});

	it('sends one request per ask, however often it is flushed', () => {
		const r = recorder();
		const session = createBotSession(r);

		session.request(3);
		session.flush(true);
		session.flush(true);
		session.flush(true);

		expect(r.sent).toEqual([3]);
	});

	it('sends nothing when nothing was asked for', () => {
		const r = recorder();
		const session = createBotSession(r);

		expect(session.flush(true)).toBe(false);
		expect(r.sent).toEqual([]);
	});

	it('carries a request with no choice in it, as a same-device game has', () => {
		const r = recorder();
		const session = createBotSession(r);

		session.request(0);

		expect(session.flush(true)).toBe(true);
		expect(r.sent).toEqual([0]);
	});

	it('holds a request the socket refused, for the next open connection', () => {
		const r = recorder(false);
		const session = createBotSession(r);

		session.request(1);
		expect(session.flush(true)).toBe(false);
		expect(session.state.pending).toBe(1);
	});

	it('drops a request for a player who left before it went out', () => {
		const r = recorder();
		const session = createBotSession(r);

		session.request(1);
		session.cancel();

		expect(session.flush(true)).toBe(false);
		expect(r.sent).toEqual([]);
	});
});
