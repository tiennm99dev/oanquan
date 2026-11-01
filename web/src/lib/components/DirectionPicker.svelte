<script>
	import { typingElsewhere } from '$lib/focus.js';
	import { arrowFor } from '$lib/game/board-view.js';
	import { fill, t } from '$lib/i18n/vi.js';
	import { Direction } from '$lib/proto/oanquan/v1/game_pb.js';

	/**
	 * Two arrows, once a square is chosen. They point the way the stones will go
	 * on this screen for this square, not by square number, so on the top row the
	 * counterclockwise arrow points left. The button that goes left is always the
	 * one on the left, whichever direction it stands for.
	 * @type {{
	 *   square: number,
	 *   count: number,
	 *   rotated: boolean,
	 *   onpick: (direction: number) => void
	 * }}
	 */
	let { square, count, rotated, onpick } = $props();

	const options = $derived(
		[
			{ direction: Direction.CCW, testid: 'dir-ccw' },
			{ direction: Direction.CW, testid: 'dir-cw' }
		]
			.map((o) => ({ ...o, arrow: arrowFor(square, o.direction, rotated) }))
			.sort((x, y) => (x.arrow === 'left' ? -1 : y.arrow === 'left' ? 1 : 0))
	);

	/** @type {HTMLElement | undefined} */
	let row = $state();

	// Keyboard players choose a square and the arrows are next: the focus goes
	// with them, unless the player is in the middle of typing a chat line.
	$effect(() => {
		square;
		if (!row || typingElsewhere()) return;
		row.querySelector('button')?.focus({ preventScroll: true });
	});
</script>

<div class="picker" bind:this={row}>
	{#each options as option (option.direction)}
		<button
			type="button"
			class="arrow {option.arrow}"
			data-testid={option.testid}
			data-arrow={option.arrow}
			aria-label={fill(option.arrow === 'left' ? t.directionLabelLeft : t.directionLabelRight, {
				count
			})}
			onclick={() => onpick(option.direction)}
		>
			<svg viewBox="0 0 48 24" aria-hidden="true">
				<!-- Drawn pointing right, and mirrored for left. -->
				<path d="M3 13 C 14 10, 28 15, 42 11 M31 3 C 35 7, 39 9, 45 11 C 40 14, 36 17, 33 22" />
			</svg>
			<span>{option.arrow === 'left' ? t.directionLeft : t.directionRight}</span>
		</button>
	{/each}
</div>

<style>
	.picker {
		display: flex;
		gap: var(--space-2);
	}

	.arrow {
		flex: 1;
		display: flex;
		align-items: center;
		justify-content: center;
		gap: var(--space-2);
		min-height: 48px;
		padding: var(--space-2) var(--space-3);
		border: 2px solid var(--earth-3);
		border-radius: 18px 14px 20px 12px / 14px 20px 12px 18px;
		background: var(--earth-2);
		color: var(--chalk);
		font-family: var(--font-display);
		font-weight: 700;
		box-shadow: var(--shadow);
		touch-action: manipulation;
		transition: transform 120ms ease-out;
	}

	.arrow:hover {
		background: var(--earth-1);
	}

	.arrow:active {
		transform: translateY(1px) scale(0.98);
	}

	.arrow.left {
		flex-direction: row;
	}

	.arrow.right {
		flex-direction: row-reverse;
	}

	svg {
		flex: none;
		width: 44px;
		height: 22px;
		fill: none;
		stroke: var(--chalk-legal);
		stroke-width: 3;
		stroke-linecap: round;
		stroke-linejoin: round;
	}

	.left svg {
		transform: scaleX(-1);
	}
</style>
