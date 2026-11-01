// Shared set-up for the suites that mount a component under jsdom. Not a
// test file itself: Vitest only collects `*.test.js`.

import { flushSync, mount } from 'svelte';
import { create } from '@bufbuild/protobuf';
import { GameMode, Seat, ServerMessageSchema } from '../src/lib/proto/oanquan/v1/game_pb.js';
import { game } from '../src/lib/stores/game.svelte.js';

/**
 * Feeds the shared store one decoded server message, as the socket would.
 * @param {string} kind - the payload oneof case
 * @param {object} value
 */
export function receive(kind, value) {
	game.apply(create(ServerMessageSchema, { payload: { case: kind, value } }));
	flushSync();
}

/**
 * A position with both quan stones and the opening's stones, unless overridden.
 * @param {object} [fields]
 */
export function position(fields = {}) {
	return {
		small: [0, 5, 5, 5, 5, 5, 0, 5, 5, 5, 5, 5],
		hasQuan: [true, true],
		captured: [0, 0],
		debt: [0, 0],
		toMove: Seat.A,
		legalSquares: [1, 2, 3, 4, 5],
		...fields
	};
}

/**
 * Starts a game. By default the recipient holds seat A, online, with no clock.
 * @param {object} [fields] - GameStarted fields
 */
export function startGame(fields = {}) {
	receive('gameStarted', {
		mode: GameMode.ONLINE,
		yourSeat: Seat.A,
		position: position(),
		turnSeq: 1,
		deadlineUnixMs: 0n,
		turnLimitMs: 0,
		players: [
			{ seat: Seat.A, name: 'Minh', isMe: true, connected: true },
			{ seat: Seat.B, name: 'Lan', isMe: false, connected: true }
		],
		...fields
	});
}

/**
 * Mounts a component into a fresh element on the page and settles it.
 * @template {Record<string, unknown>} Props
 * @param {import('svelte').Component<Props>} component
 * @param {Props} props
 */
export function render(component, props) {
	const target = document.createElement('div');
	document.body.appendChild(target);
	const instance = mount(component, { target, props });
	flushSync();
	return { target, component: instance };
}

/**
 * The squares a mounted board has enabled, by true index.
 * @param {HTMLElement} target
 * @returns {number[]}
 */
export function enabledSquaresIn(target) {
	return [...target.querySelectorAll('[data-testid^="square-"]')]
		.filter((el) => el instanceof HTMLButtonElement && !el.disabled)
		.map((el) => Number(el.getAttribute('data-testid')?.replace('square-', '')))
		.sort((a, b) => a - b);
}
