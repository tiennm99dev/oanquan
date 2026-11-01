import { createPlayer } from '$lib/game/player.svelte.js';
import {
	enabledSquares,
	initialState,
	isAnimating,
	reduce,
	withoutGame,
	withoutRoom
} from '$lib/game/reducer.js';
import { GameMode } from '$lib/proto/oanquan/v1/game_pb.js';

/**
 * @typedef {import('$lib/game/reducer.js').GameState} GameState
 * @typedef {import('$lib/game/reducer.js').PlayerSlot} PlayerSlot
 * @typedef {import('$lib/proto/oanquan/v1/game_pb.js').ServerMessage} ServerMessage
 */

/**
 * Builds a store instance. Tests construct their own rather than sharing the
 * module singleton, so one test's game cannot leak into the next.
 * @param {Partial<Parameters<typeof createPlayer>[0]>} [playerOptions] - timers
 *   and media queries for a test to fake
 */
export function createGameStore(playerOptions = {}) {
	// Raw: the reducer replaces the state rather than mutating it, so a deep
	// proxy would only add a copy of every array on every replay step.
	let state = $state.raw(initialState());

	const player = createPlayer({
		read: () => state,
		write: (next) => {
			state = next;
		},
		...playerOptions
	});

	/**
	 * Applies one ServerMessage, as one step. A malformed frame is logged and
	 * discarded, and the board stays as it was.
	 * @param {ServerMessage} msg
	 */
	function apply(msg) {
		try {
			state = reduce(state, msg);
			player.sync();
		} catch (err) {
			console.error('failed to apply server message', msg.payload.case, err);
		}
	}

	return {
		get state() {
			return state;
		},
		player,
		apply,

		/** Clears the game on screen, keeping the room and the conversation. */
		reset() {
			state = withoutGame(state);
			player.sync();
		},

		/** Forgets the room entirely: this connection is not in one any more. */
		leave() {
			state = withoutRoom(state);
			player.sync();
		},

		/** A move left for the server. Input stays off until it answers. */
		noteMoveSent() {
			state = { ...state, moveSent: true, rejection: null };
		},

		/** Whether stones are still moving on screen. */
		get animating() {
			return isAnimating(state);
		},
		/** The squares a click may choose right now, as the server listed them. */
		get enabledSquares() {
			return enabledSquares(state);
		},
		get isLocal() {
			return state.mode === GameMode.LOCAL;
		},

		/**
		 * The recipient's own row in the room. Their role and their readiness
		 * live there and nowhere else: a second copy alongside the list is a
		 * second thing to keep in step with the server.
		 * @returns {PlayerSlot | null}
		 */
		get me() {
			return state.roomPlayers.find((p) => p.isMe) ?? null;
		},
		get isOwner() {
			return this.me?.isOwner ?? false;
		},
		get isReady() {
			return this.me?.ready ?? false;
		},
		/** How many seats are still free, for a lobby that draws the empty ones. */
		get freeSeats() {
			return Math.max(0, state.maxPlayers - state.roomPlayers.length);
		},
		/**
		 * Which seat a player is in, 1-based, or 0 for nobody. It is what the
		 * chat log colours a line by: the server says which seat spoke, so the
		 * client never has to match display names.
		 * @param {string} playerId
		 * @returns {number}
		 */
		seatIndexOf(playerId) {
			if (!playerId) return 0;
			const at = state.roomPlayers.findIndex((p) => p.playerId === playerId);
			return at < 0 ? 0 : at + 1;
		},
		/**
		 * Everybody whose reconnect window is currently running.
		 * @returns {PlayerSlot[]}
		 */
		get awayPlayers() {
			return state.roomPlayers.filter((p) => !p.isMe && !p.connected);
		},

		clearError() {
			state = { ...state, error: null };
		},
		/**
		 * Forgets the conversation without forgetting the room. The screen calls
		 * this when it is entered and left: chat survives a game starting, which
		 * means something else has to clear it when the player moves between
		 * rooms.
		 */
		clearChat() {
			state = { ...state, chat: [], chatCount: 0 };
		}
	};
}

/** The store the routes share. */
export const game = createGameStore();
