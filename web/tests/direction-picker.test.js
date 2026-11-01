// @vitest-environment jsdom

import { afterEach, describe, expect, it, vi } from 'vitest';
import DirectionPicker from '../src/lib/components/DirectionPicker.svelte';
import { Direction } from '../src/lib/proto/oanquan/v1/game_pb.js';
import { render } from './component-support.js';

afterEach(() => {
	document.body.innerHTML = '';
});

/** @param {HTMLElement} target */
function buttons(target) {
	const ccw = target.querySelector('[data-testid="dir-ccw"]');
	const cw = target.querySelector('[data-testid="dir-cw"]');
	if (!(ccw instanceof HTMLButtonElement) || !(cw instanceof HTMLButtonElement)) {
		throw new Error('both arrows should be on screen');
	}
	return { ccw, cw };
}

describe('DirectionPicker', () => {
	it('points counterclockwise to the right along the bottom row', () => {
		const { target } = render(DirectionPicker, {
			square: 3,
			count: 5,
			rotated: false,
			onpick: () => {}
		});
		const { ccw, cw } = buttons(target);

		expect(ccw.getAttribute('data-arrow')).toBe('right');
		expect(cw.getAttribute('data-arrow')).toBe('left');
		expect(ccw.getAttribute('aria-label')).toBe('Rải 5 viên sang phải');
		expect(cw.getAttribute('aria-label')).toBe('Rải 5 viên sang trái');
	});

	it('points counterclockwise to the left along the top row', () => {
		const { target } = render(DirectionPicker, {
			square: 9,
			count: 2,
			rotated: false,
			onpick: () => {}
		});
		const { ccw, cw } = buttons(target);

		expect(ccw.getAttribute('data-arrow')).toBe('left');
		expect(cw.getAttribute('data-arrow')).toBe('right');
	});

	it('puts the button that goes left on the left', () => {
		for (const square of [3, 9]) {
			const { target } = render(DirectionPicker, {
				square,
				count: 1,
				rotated: false,
				onpick: () => {}
			});
			const [first, second] = target.querySelectorAll('button');
			expect(first.getAttribute('data-arrow')).toBe('left');
			expect(second.getAttribute('data-arrow')).toBe('right');
		}
	});

	it('follows a rotated board', () => {
		const { target } = render(DirectionPicker, {
			square: 9,
			count: 1,
			rotated: true,
			onpick: () => {}
		});
		expect(buttons(target).ccw.getAttribute('data-arrow')).toBe('right');
	});

	it('reports the true direction whichever way the arrow points', () => {
		const onpick = vi.fn();
		const { target } = render(DirectionPicker, { square: 9, count: 1, rotated: false, onpick });
		const { ccw, cw } = buttons(target);

		ccw.click();
		expect(onpick).toHaveBeenLastCalledWith(Direction.CCW);
		cw.click();
		expect(onpick).toHaveBeenLastCalledWith(Direction.CW);
	});

	it('takes the keyboard focus, since the arrows are the next thing to press', () => {
		const { target } = render(DirectionPicker, {
			square: 3,
			count: 1,
			rotated: false,
			onpick: () => {}
		});
		expect(target.contains(document.activeElement)).toBe(true);
	});
});
