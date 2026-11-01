import { describe, expect, it } from 'vitest';
import {
	COLUMNS,
	arrowFor,
	cellOf,
	cells,
	isRotated,
	squareAt
} from '../src/lib/game/board-view.js';
import { Direction, Seat } from '../src/lib/proto/oanquan/v1/game_pb.js';

const SQUARES = Array.from({ length: 12 }, (_, i) => i);

describe.each([
	['unrotated', false],
	['rotated', true]
])('%s', (_name, rotated) => {
	it('round-trips every index', () => {
		for (const square of SQUARES) {
			const cell = cellOf(square, rotated);
			expect(squareAt(cell.row, cell.column, rotated)).toBe(square);
		}
	});

	it('gives every square a cell of its own, inside the grid', () => {
		const seen = new Set(cells(rotated).map((c) => `${c.row}:${c.column}`));
		expect(seen.size).toBe(12);
		for (const cell of cells(rotated)) {
			expect(cell.column).toBeGreaterThanOrEqual(0);
			expect(cell.column).toBeLessThan(COLUMNS);
		}
	});

	it('keeps the quan squares on the caps', () => {
		expect(cellOf(0, rotated).row).toBe('cap');
		expect(cellOf(6, rotated).row).toBe('cap');
	});
});

describe('the layout', () => {
	it('has A along the bottom, left to right, and B along the top, right to left', () => {
		expect(cellOf(1, false)).toEqual({ square: 1, row: 'bottom', column: 1 });
		expect(cellOf(5, false)).toEqual({ square: 5, row: 'bottom', column: 5 });
		expect(cellOf(6, false)).toEqual({ square: 6, row: 'cap', column: 6 });
		expect(cellOf(7, false)).toEqual({ square: 7, row: 'top', column: 5 });
		expect(cellOf(11, false)).toEqual({ square: 11, row: 'top', column: 1 });
		expect(cellOf(0, false)).toEqual({ square: 0, row: 'cap', column: 0 });
	});

	it('puts B’s row along the bottom when rotated', () => {
		expect(cellOf(7, true)).toEqual({ square: 7, row: 'bottom', column: 1 });
		expect(cellOf(11, true)).toEqual({ square: 11, row: 'bottom', column: 5 });
		expect(cellOf(0, true)).toEqual({ square: 0, row: 'cap', column: 6 });
		expect(cellOf(1, true)).toEqual({ square: 1, row: 'top', column: 5 });
		expect(cellOf(6, true)).toEqual({ square: 6, row: 'cap', column: 0 });
	});

	it('rotates for seat B only', () => {
		expect(isRotated(Seat.A)).toBe(false);
		expect(isRotated(Seat.B)).toBe(true);
		// Same-device: no seat of its own, and the board stays fixed.
		expect(isRotated(Seat.UNSPECIFIED)).toBe(false);
	});
});

describe('arrows', () => {
	it('point right for counterclockwise along the bottom row', () => {
		expect(arrowFor(3, Direction.CCW, false)).toBe('right');
		expect(arrowFor(3, Direction.CW, false)).toBe('left');
	});

	it('point left for counterclockwise along the top row', () => {
		expect(arrowFor(9, Direction.CCW, false)).toBe('left');
		expect(arrowFor(9, Direction.CW, false)).toBe('right');
	});

	it('mean the same on my own row whichever seat I hold', () => {
		expect(arrowFor(9, Direction.CCW, true)).toBe('right');
		expect(arrowFor(9, Direction.CW, true)).toBe('left');
		expect(arrowFor(3, Direction.CCW, true)).toBe('left');
		expect(arrowFor(3, Direction.CW, true)).toBe('right');
	});

	// The arrow is a promise about where the next stone lands, and this checks it
	// against the geometry rather than against the rule the code was written from.
	it('point at the column the next square is actually in', () => {
		for (const rotated of [false, true]) {
			for (const square of SQUARES) {
				const here = cellOf(square, rotated);
				if (here.row === 'cap') continue;
				const ccw = cellOf((square + 1) % 12, rotated);
				const cw = cellOf((square + 11) % 12, rotated);
				const ccwArrow = arrowFor(square, Direction.CCW, rotated);
				const cwArrow = arrowFor(square, Direction.CW, rotated);
				expect(ccw.column > here.column ? 'right' : 'left').toBe(ccwArrow);
				expect(cw.column > here.column ? 'right' : 'left').toBe(cwArrow);
			}
		}
	});
});
