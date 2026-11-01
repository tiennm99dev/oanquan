import { fill, t } from '$lib/i18n/vi.js';
import { GameMode, Seat } from '$lib/proto/oanquan/v1/game_pb.js';

/**
 * @typedef {import('$lib/game/reducer.js').GameState} GameState
 * @typedef {import('$lib/game/reducer.js').TurnSummary} TurnSummary
 */

/**
 * What to call a seat on screen. In same-device mode there is nobody to call
 * "you", so the two sides are numbered. A result that arrives with no game on
 * screen, after a reload, has no names to go on, and falls back to the sides.
 * @param {GameState} state
 * @param {number} seat - a Seat enum value
 * @returns {string}
 */
export function seatLabel(state, seat) {
	if (state.mode === GameMode.LOCAL) return seat === Seat.B ? t.localPlayer2 : t.localPlayer1;
	const player = state.players.find((p) => p.seat === seat);
	if (!player) return seat === Seat.B ? t.seatB : t.seatA;
	if (player.isMe) return player.name ? `${t.you} (${player.name})` : t.you;
	return player.name || t.someone;
}

/**
 * Who is on turn, as a short sentence.
 * @param {GameState} state
 * @returns {string}
 */
export function turnLine(state) {
	const board = state.board;
	if (!board) return '';
	if (state.mode === GameMode.LOCAL) {
		return fill(t.playerTurn, { name: seatLabel(state, board.toMove) });
	}
	if (board.toMove === state.yourSeat) return t.yourTurn;
	const opponent = state.players.find((p) => p.seat === board.toMove);
	return fill(t.playerTurn, { name: opponent?.name || t.someone });
}

/**
 * The sentence a screen reader hears when a turn has finished playing: what was
 * captured, and whose turn it is now.
 * @param {GameState} state
 * @param {TurnSummary | null} turn
 * @returns {string}
 */
export function turnAnnouncement(state, turn) {
	const parts = [];
	if (turn) {
		const name = seatLabel(state, turn.seat);
		if (turn.auto) parts.push(fill(t.announceAuto, { name }));
		if (turn.gained > 0) {
			const template = turn.tookQuan ? t.announceCaptureQuan : t.announceCapture;
			parts.push(fill(template, { name, points: turn.gained }));
		} else {
			parts.push(fill(t.announceNoCapture, { name }));
		}
		if (turn.spread) parts.push(t.announceSpread);
	}
	if (state.phase === 'playing') parts.push(`${turnLine(state)}.`);
	return parts.join(' ');
}
