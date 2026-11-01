import { Direction, Seat } from '$lib/proto/oanquan/v1/game_pb.js';

/**
 * Where squares sit on screen, and which way a direction looks from there.
 *
 * Unrotated, A's row runs along the bottom left to right, square 6 is the right
 * cap, B's row runs along the top right to left, and square 0 is the left cap.
 * A player in seat B sees the board rotated by six squares, so their own row is
 * along the bottom. Rotating keeps the sense of direction, so "right on my row"
 * is always counterclockwise.
 * @typedef {{ square: number, column: number, row: 'top' | 'bottom' | 'cap' }} Cell
 */

const SQUARES = 12;

/** The number of columns: a cap, five squares, a cap. */
export const COLUMNS = 7;

/**
 * @param {number} yourSeat - a Seat enum value
 * @returns {boolean}
 */
export function isRotated(yourSeat) {
	return yourSeat === Seat.B;
}

/**
 * The square as seen unrotated: rotating the board by six is the same as
 * reading every index six further along the ring.
 * @param {number} square
 * @param {boolean} rotated
 * @returns {number}
 */
function shown(square, rotated) {
	return rotated ? (square + 6) % SQUARES : square;
}

/**
 * Maps a square to its cell. `column` is 0 to 6, left to right.
 * @param {number} square - the true index
 * @param {boolean} rotated
 * @returns {Cell}
 */
export function cellOf(square, rotated) {
	const at = shown(square, rotated);
	if (at === 0) return { square, column: 0, row: 'cap' };
	if (at === 6) return { square, column: 6, row: 'cap' };
	if (at < 6) return { square, column: at, row: 'bottom' };
	return { square, column: 12 - at, row: 'top' };
}

/**
 * The reverse of `cellOf`.
 * @param {'top' | 'bottom' | 'cap'} row
 * @param {number} column
 * @param {boolean} rotated
 * @returns {number} the true index
 */
export function squareAt(row, column, rotated) {
	const at = row === 'top' ? 12 - column : column;
	const unrotated = row === 'cap' && column === 6 ? 6 : at % SQUARES;
	return shown(unrotated, rotated);
}

/**
 * Every square in true index order, with its cell.
 * @param {boolean} rotated
 * @returns {Cell[]}
 */
export function cells(rotated) {
	return Array.from({ length: SQUARES }, (_, square) => cellOf(square, rotated));
}

/**
 * Which way sowing from this square looks on screen. Counterclockwise is right
 * along the bottom and left along the top, so an arrow for the top row points
 * the opposite way to the same direction on the bottom.
 * @param {number} square - the true index
 * @param {number} direction - a Direction enum value
 * @param {boolean} rotated
 * @returns {'left' | 'right'}
 */
export function arrowFor(square, direction, rotated) {
	const onBottom = cellOf(square, rotated).row !== 'top';
	const ccw = direction === Direction.CCW;
	return ccw === onBottom ? 'right' : 'left';
}
