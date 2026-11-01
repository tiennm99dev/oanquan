/**
 * Where the pebbles of a square lie.
 *
 * Purely a picture. A sunflower spiral with a little jitter reads as a handful
 * of stones rather than a grid, and every position comes from the square and
 * the stone's own index, so a stone never jumps when another lands beside it.
 * @typedef {{ x: number, y: number, tone: number, turn: number }} Pebble
 */

/** The number of colourings `.pebble.t0` to `.t5` in app.css provide. */
const TONES = 6;
const GOLDEN_ANGLE = 2.39996;
/** How far the pile may reach from the middle of the square, in percent. */
const REACH = 40;
/** Spacing of the spiral, in percent, so a handful of five reads as five. */
const SPREAD = 14;

/**
 * A small deterministic noise in 0..1.
 * @param {number} seed
 * @returns {number}
 */
function noise(seed) {
	const v = Math.sin(seed * 12.9898) * 43758.5453;
	return v - Math.floor(v);
}

/**
 * @param {number} square - decides the pile's shape, so squares differ
 * @param {number} count - how many to lay out
 * @returns {Pebble[]} positions in percent of the square, from its top left
 */
export function layoutPebbles(square, count) {
	return Array.from({ length: count }, (_, i) => {
		const seed = square * 31 + i * 7 + 1;
		const radius = Math.min(REACH, SPREAD * Math.sqrt(i + 0.3)) * (0.85 + 0.15 * noise(seed));
		const angle = i * GOLDEN_ANGLE + square + noise(seed + 1) * 0.5;
		return {
			x: 50 + radius * Math.cos(angle),
			y: 50 + radius * Math.sin(angle),
			tone: Math.floor(noise(seed + 2) * TONES),
			turn: Math.floor(noise(seed + 3) * 360)
		};
	});
}
