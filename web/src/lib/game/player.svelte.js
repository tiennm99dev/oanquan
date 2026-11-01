import { prefersReducedMotion } from '$lib/motion.js';
import {
	applyNextStep,
	beginReplay,
	finishEntry,
	flushQueue,
	turnsBehind
} from './reducer.js';
import { advanceHand } from './replay.js';

/**
 * @typedef {import('./reducer.js').GameState} GameState
 * @typedef {import('./replay.js').StepLike} StepLike
 * @typedef {import('./replay.js').Hand} Hand
 *
 * What the replay layer draws for one step. `durationMs` is the time until the
 * next step, which the server's offsets already scale, so a capped long turn
 * and a test run at a small scale both animate at the right speed.
 * @typedef {StepLike & { id: number, durationMs: number }} Cue
 */

/** @returns {boolean} */
function pageHidden() {
	return typeof document !== 'undefined' && document.visibilityState === 'hidden';
}

/**
 * Plays the queue of turns the server has sent, one at a time.
 *
 * Each replay is scheduled by `at_ms` against the timestamp it started at, not
 * by one timer per step, so a throttled timer applies everything that has come
 * due when it finally fires. Whatever happens along the way, each replay ends
 * by overwriting the board with the server's snapshot.
 *
 * It jumps straight to the snapshot under reduced motion, when the page is
 * hidden, and when two or more turns wait behind the one playing. With one
 * waiting it plays in order, which is what the server's `animEnd` assumes. A
 * jump can only give this player more thinking time.
 * @param {object} options
 * @param {() => GameState} options.read
 * @param {(state: GameState) => void} options.write
 * @param {() => number} [options.now]
 * @param {(fn: () => void, ms: number) => ReturnType<typeof setTimeout>} [options.schedule]
 * @param {(id: ReturnType<typeof setTimeout>) => void} [options.cancel]
 * @param {() => boolean} [options.reducedMotion]
 * @param {() => boolean} [options.hidden]
 */
export function createPlayer({
	read,
	write,
	now = () => Date.now(),
	schedule = (fn, ms) => setTimeout(fn, ms),
	cancel = (id) => clearTimeout(id),
	reducedMotion = prefersReducedMotion,
	hidden = pageHidden
}) {
	/** @type {Cue | null} */
	let cue = $state.raw(null);
	/** @type {Hand | null} */
	let hand = $state.raw(null);

	/** @type {ReturnType<typeof setTimeout> | null} */
	let timer = null;
	let startedAt = 0;
	let cueId = 0;

	function halt() {
		if (timer !== null) cancel(timer);
		timer = null;
		cue = null;
		hand = null;
	}

	function tick() {
		timer = null;
		let state = read();
		const head = state.queue[0];
		if (!head || head.kind !== 'turn' || state.replayNext === null) return;

		const elapsed = now() - startedAt;
		/** @type {StepLike | null} */
		let last = null;
		let next = state.replayNext;
		// A loop rather than one step per wake-up: a throttled timer catches up
		// by applying everything that has come due.
		while (next < head.steps.length && head.steps[next].atMs <= elapsed) {
			last = head.steps[next];
			hand = advanceHand(hand, last);
			state = applyNextStep(state);
			next += 1;
		}
		write(state);

		if (next >= head.steps.length && elapsed >= head.animationMs) {
			write(finishEntry(state));
			cue = null;
			hand = null;
			pump();
			return;
		}

		const nextAt = next < head.steps.length ? head.steps[next].atMs : head.animationMs;
		if (last) {
			cueId += 1;
			cue = { ...last, id: cueId, durationMs: Math.max(0, nextAt - last.atMs) };
		}
		timer = schedule(tick, Math.max(0, nextAt - elapsed));
	}

	/** Starts whatever is at the head of the queue, if nothing is playing. */
	function pump() {
		for (;;) {
			const state = read();
			const head = state.queue[0];
			if (!head) {
				halt();
				return;
			}
			if (head.kind === 'over') {
				write(finishEntry(state));
				continue;
			}
			write(beginReplay(state));
			startedAt = now();
			tick();
			return;
		}
	}

	/**
	 * Call after anything that may have changed the queue. A resume snapshot or
	 * a closed room empties it, and that has to stop a replay in flight.
	 */
	function sync() {
		const state = read();
		if (state.queue.length === 0) {
			halt();
			return;
		}
		if (reducedMotion() || hidden() || turnsBehind(state) >= 2) {
			halt();
			write(flushQueue(state));
			return;
		}
		if (state.replayNext === null) pump();
	}

	if (typeof document !== 'undefined') document.addEventListener('visibilitychange', sync);

	return {
		sync,
		/** The step the replay layer should be drawing, or null between replays. */
		get cue() {
			return cue;
		},
		/** What the sower is holding right now. */
		get hand() {
			return hand;
		}
	};
}
