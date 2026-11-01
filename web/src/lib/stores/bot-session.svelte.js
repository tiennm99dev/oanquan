/**
 * Owns the lifecycle of a one-player-socket game, against the bot or on the same
 * device: when one is asked for, and when that request goes out.
 *
 * It exists because inferring the lifecycle from the game model does not work.
 * "Start a game when the store is idle" reads as an invariant but is really a
 * trigger, and clearing the board for "Chơi lại" trips it, so the button would
 * send one request itself and the inference would send a second. The server
 * allocates a room per request, so two requests meant two rooms fighting over
 * one socket. A request is a thing the player made, so it is stored as one.
 */

/**
 * @param {object} options
 * @param {(choice: number) => boolean} options.start - sends the start message
 *   for this choice, reporting whether the socket took it
 */
export function createBotSession({ start }) {
	const state = $state({
		/** @type {number | null} The choice waiting to be requested. */
		pending: null
	});

	return {
		state,

		/**
		 * Queues a game. Nothing is sent until the socket is open, which is the
		 * usual case on a fresh page load.
		 * @param {number} choice - a Difficulty enum value, or 0 with nothing to choose
		 */
		request(choice) {
			state.pending = choice;
		},

		/**
		 * Sends the queued request if there is one and the socket can carry it.
		 * @param {boolean} isOpen
		 * @returns {boolean} whether a request was sent
		 */
		flush(isOpen) {
			if (state.pending === null || !isOpen) return false;
			// Cleared only once the socket has taken it. A refused send never
			// reached the server, so holding the request lets the next open
			// connection carry it instead of leaving the player on a dead board.
			// This cannot duplicate a room: only an explicit ask sets `pending`.
			if (!start(state.pending)) return false;
			state.pending = null;
			return true;
		},

		/** Drops a queued request, for a player who left before it went out. */
		cancel() {
			state.pending = null;
		}
	};
}
