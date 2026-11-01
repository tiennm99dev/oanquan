import { Seat, StepKind } from '$lib/proto/oanquan/v1/game_pb.js';

/**
 * Plain arithmetic over the server's step list.
 *
 * Nothing here decides anything. A step says where stones go, this moves them
 * there, and the golden test proves the arithmetic lands exactly on the
 * snapshot the server sent with the turn.
 * @typedef {object} BoardView
 * @property {number[]} small - 12 entries, in square index order
 * @property {boolean[]} hasQuan - the quan stone on square 0, then on square 6
 * @property {number[]} captured - [A, B], in points
 * @property {number[]} debt - [A, B]
 * @property {number} toMove - a Seat enum value
 * @property {number[]} legalSquares
 * @typedef {object} StepLike
 * @property {number} kind - a StepKind enum value
 * @property {number} square
 * @property {number} count
 * @property {boolean} quan
 * @property {number} seat - a Seat enum value
 * @property {number} borrowed
 * @property {number} atMs
 * @typedef {{ square: number, count: number }} Hand - what the sower is holding
 */

/** The points a captured quan stone adds, as the Step message defines them. */
const QUAN_POINTS = 10;

/**
 * Which entry of `captured` and `debt` belongs to a seat.
 * @param {number} seat - a Seat enum value
 * @returns {number}
 */
export function seatIndex(seat) {
	return seat === Seat.B ? 1 : 0;
}

/**
 * Which entry of `hasQuan` belongs to a quan square.
 * @param {number} square - 0 or 6
 * @returns {number}
 */
export function quanIndex(square) {
	return square === 0 ? 0 : 1;
}

/**
 * Applies one step to a board, returning a new board.
 *
 * A kind this build does not know leaves the board alone: the contract only
 * grows, and the snapshot at the end of the replay puts the board right anyway.
 * @param {BoardView} board
 * @param {StepLike} step
 * @returns {BoardView}
 */
export function applyStep(board, step) {
	const small = [...board.small];
	switch (step.kind) {
		case StepKind.LIFT:
			small[step.square] = 0;
			return { ...board, small };

		case StepKind.DROP:
			small[step.square] += 1;
			return { ...board, small };

		case StepKind.CAPTURE: {
			const captured = [...board.captured];
			small[step.square] = 0;
			captured[seatIndex(step.seat)] += step.count + (step.quan ? QUAN_POINTS : 0);
			if (!step.quan) return { ...board, small, captured };
			const hasQuan = [...board.hasQuan];
			hasQuan[quanIndex(step.square)] = false;
			return { ...board, small, captured, hasQuan };
		}

		case StepKind.SPREAD: {
			const spreader = seatIndex(step.seat);
			const captured = [...board.captured];
			const debt = [...board.debt];
			small[step.square] += 1;
			captured[spreader] -= 1 - step.borrowed;
			captured[1 - spreader] -= step.borrowed;
			debt[spreader] += step.borrowed;
			return { ...board, small, captured, debt };
		}

		default:
			return board;
	}
}

/**
 * Follows the sower's hand through a step. Only the picture uses this: the
 * stones in a hand are not on the board and are not counted anywhere.
 * @param {Hand | null} hand
 * @param {StepLike} step
 * @returns {Hand | null}
 */
export function advanceHand(hand, step) {
	switch (step.kind) {
		case StepKind.LIFT:
			return { square: step.square, count: step.count };
		case StepKind.DROP:
			return { square: step.square, count: Math.max(0, (hand?.count ?? 1) - 1) };
		default:
			return null;
	}
}
