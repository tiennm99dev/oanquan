<script>
	import { fill, t } from '$lib/i18n/vi.js';
	import { layoutPebbles } from '$lib/game/pebbles.js';

	/**
	 * One square of the board: a real button, by true index whichever way the
	 * board is rotated. It draws what it is told and decides nothing. `legal` is
	 * the store's verdict on whether it may be chosen now, and it is what enables
	 * the button.
	 * @type {{
	 *   square: number,
	 *   count: number,
	 *   isQuanSquare: boolean,
	 *   hasQuan: boolean,
	 *   legal: boolean,
	 *   chosen?: boolean,
	 *   lifted?: boolean,
	 *   captured?: boolean,
	 *   landingMs?: number,
	 *   style?: string,
	 *   onchoose?: (square: number) => void
	 * }}
	 */
	let {
		square,
		count,
		isQuanSquare,
		hasQuan,
		legal,
		chosen = false,
		lifted = false,
		captured = false,
		landingMs = 0,
		style = '',
		onchoose
	} = $props();

	/** Past this a pile is a pile: the number says how many, the picture says "lots". */
	const MAX_DRAWN = 24;

	const pebbles = $derived(layoutPebbles(square, Math.min(count, MAX_DRAWN)));

	const label = $derived.by(() => {
		const template = !isQuanSquare ? t.squareDan : hasQuan ? t.squareQuan : t.squareQuanGone;
		const suffix = chosen ? t.squareChosen : legal ? t.squareCanChoose : '';
		return fill(template, { n: square, count }) + suffix;
	});
</script>

<button
	type="button"
	class="square"
	class:cap={isQuanSquare}
	class:legal
	class:chosen
	class:lifted
	class:captured
	{style}
	disabled={!legal}
	aria-label={label}
	aria-pressed={legal ? chosen : undefined}
	data-testid={`square-${square}`}
	data-count={count}
	data-has-quan={isQuanSquare && hasQuan}
	data-legal={legal}
	onclick={() => onchoose?.(square)}
>
	<span class="pile" aria-hidden="true">
		{#if hasQuan}
			<span class="quan-stone"></span>
		{/if}
		{#each pebbles as p, i (i)}
			<span
				class="pebble t{p.tone}"
				class:landing={landingMs > 0 && i === count - 1}
				style:left="{p.x}%"
				style:top="{p.y}%"
				style:--turn="{p.turn}deg"
				style:--land-ms="{landingMs}ms"
			></span>
		{/each}
	</span>
	<span class="count" aria-hidden="true">{count}</span>
</button>

<style>
	.square {
		position: relative;
		min-width: 0;
		min-height: 44px;
		padding: 0;
		border: 0;
		background: none;
		cursor: default;
		touch-action: manipulation;
	}

	/* The cap bulges away from the board, so its stones sit a little outward. */
	.cap {
		border-radius: 50%;
	}

	.pile {
		position: absolute;
		inset: 8%;
	}

	.pile .pebble {
		position: absolute;
		transform: translate(-50%, -50%) rotate(var(--turn));
	}

	.pile .quan-stone {
		position: absolute;
		left: 50%;
		top: 50%;
		transform: translate(-50%, -50%);
	}

	/* The stone the hand has just let go of: it falls in as the hand arrives. */
	.pile .pebble.landing {
		animation: land calc(var(--land-ms) * 0.45) cubic-bezier(0.3, 0, 0.5, 1)
			calc(var(--land-ms) * 0.55) backwards;
	}

	@keyframes land {
		from {
			opacity: 0;
			transform: translate(-50%, -160%) rotate(var(--turn)) scale(1.25);
		}
		to {
			opacity: 1;
		}
	}

	/* A numeral chalked into the corner, on a smudge so it reads over a pile. */
	.count {
		position: absolute;
		right: 3px;
		bottom: 1px;
		min-width: 1.4em;
		padding: 0 2px;
		border-radius: 8px;
		background: rgb(36 21 10 / 68%);
		color: var(--chalk);
		font-family: var(--font-display);
		font-size: clamp(0.8rem, 2.4cqw, 1.05rem);
		font-weight: 700;
		line-height: 1.3;
		text-align: center;
		pointer-events: none;
	}

	.cap .count {
		right: auto;
		left: 50%;
		bottom: 6%;
		transform: translateX(-50%);
	}

	/* Each highlight is a hand-drawn loop: lopsided on purpose. */
	.square::before {
		content: '';
		position: absolute;
		inset: 5%;
		border: 0 solid transparent;
		border-radius: 46% 54% 50% 50% / 52% 44% 56% 48%;
		pointer-events: none;
	}

	.legal {
		cursor: pointer;
	}

	.legal::before {
		border-width: 2.5px;
		border-color: var(--chalk-legal);
		box-shadow: 0 0 12px rgb(255 215 107 / 38%);
		animation: breathe 1.8s ease-in-out infinite;
	}

	@keyframes breathe {
		50% {
			opacity: 0.55;
		}
	}

	@media (hover: hover) {
		.legal:hover::before {
			background: rgb(255 215 107 / 14%);
			animation: none;
		}
	}

	.chosen::before {
		border-width: 3px;
		border-color: var(--chalk-chosen);
		background: rgb(255 157 107 / 16%);
		box-shadow: 0 0 14px rgb(255 157 107 / 55%);
		animation: none;
	}

	/* Where stones were last taken from: a dashed loop, there and then gone. */
	.lifted:not(.legal):not(.chosen)::before {
		border-width: 2px;
		border-style: dashed;
		border-color: var(--chalk-soft);
	}

	/* What was eaten: a red chalk loop. */
	.captured:not(.legal):not(.chosen)::before {
		border-width: 2.5px;
		border-style: solid;
		border-color: var(--chalk-capture);
		background: rgb(255 139 115 / 13%);
	}

	.square:focus-visible {
		outline: 3px solid var(--chalk);
		outline-offset: -3px;
		border-radius: 12px;
	}
</style>
