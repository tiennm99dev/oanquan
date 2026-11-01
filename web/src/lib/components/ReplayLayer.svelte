<script>
	import { untrack } from 'svelte';
	import { Seat, StepKind } from '$lib/proto/oanquan/v1/game_pb.js';
	import { game } from '$lib/stores/game.svelte.js';

	/**
	 * What makes the sowing visible: the handful of stones that travels from
	 * square to square, and the stones that fly to a player's tray.
	 *
	 * It only draws. The numbers on the board move in the store, step by step,
	 * and this layer is laid over them with no pointer events and nothing for a
	 * screen reader, so removing it would change how a game looks and nothing
	 * else. Positions are measured from the live squares by true index, so a
	 * rotated board or a resized window needs no special case.
	 * @type {{ scope?: HTMLElement }}
	 */
	let { scope } = $props();

	/** How many stones to draw leaving a captured square. The number says the rest. */
	const MAX_FLYING = 8;

	/**
	 * @typedef {{ x: number, y: number }} Point
	 * @typedef {{
	 *   id: number, from: Point, to: Point, stones: number[], quan: boolean,
	 *   points: number, ms: number, size: number
	 * }} Flight
	 */

	/** @type {HTMLElement | undefined} */
	let layer = $state();
	/** @type {Flight[]} */
	let flights = $state([]);
	/** @type {{ at: Point, count: number, ms: number, size: number } | null} */
	let handView = $state(null);
	let flightId = 0;

	/**
	 * The middle of a marked element, relative to this layer.
	 * @param {string} selector
	 * @returns {Point | null}
	 */
	function centreOf(selector) {
		const el = scope?.querySelector(selector);
		if (!el || !layer) return null;
		const box = el.getBoundingClientRect();
		const origin = layer.getBoundingClientRect();
		return { x: box.left + box.width / 2 - origin.left, y: box.top + box.height / 2 - origin.top };
	}

	/** @param {number} square */
	const squareSel = (square) => `[data-testid="square-${square}"]`;
	/** @param {number} seat */
	const traySel = (seat) => `[data-tray="${seat === Seat.B ? 'b' : 'a'}"]`;

	/** The pebble size the board settled on, so stones in flight match stones at rest. */
	function pebbleSize() {
		const board = scope?.querySelector('[data-testid="board"]');
		if (!board) return 14;
		return Math.min(board.getBoundingClientRect().width * 0.039, 22);
	}

	/** @param {Omit<Flight, 'id'>} flight */
	function launch(flight) {
		flightId += 1;
		flights = [...flights, { ...flight, id: flightId }];
	}

	/** @param {number} id */
	function land(id) {
		flights = flights.filter((f) => f.id !== id);
	}

	/** @param {import('$lib/game/player.svelte.js').Cue} step */
	function draw(step) {
		const size = pebbleSize();
		const ms = step.durationMs;

		if (step.kind === StepKind.LIFT || step.kind === StepKind.DROP) {
			const at = centreOf(squareSel(step.square));
			const held = game.player.hand?.count ?? 0;
			if (at) handView = { at, count: held, ms: ms * 0.8, size };
			return;
		}

		if (step.kind === StepKind.CAPTURE) {
			handView = null;
			const from = centreOf(squareSel(step.square));
			const to = centreOf(traySel(step.seat));
			if (!from || !to) return;
			launch({
				from,
				to,
				stones: Array.from({ length: Math.min(step.count, MAX_FLYING) }, (_, i) => i),
				quan: step.quan,
				points: step.count + (step.quan ? 10 : 0),
				ms,
				size
			});
			return;
		}

		if (step.kind === StepKind.SPREAD) {
			handView = null;
			// A borrowed stone comes out of the other player's tray.
			const fromSeat = step.borrowed ? (step.seat === Seat.A ? Seat.B : Seat.A) : step.seat;
			const from = centreOf(traySel(fromSeat));
			const to = centreOf(squareSel(step.square));
			if (from && to) launch({ from, to, stones: [0], quan: false, points: 0, ms, size });
		}
	}

	$effect(() => {
		const cue = game.player.cue;
		untrack(() => {
			if (!cue) {
				flights = [];
				handView = null;
				return;
			}
			// A timer that woke up late has nothing left to animate towards.
			if (cue.durationMs > 16) draw(cue);
		});
	});
</script>

<div class="layer" bind:this={layer} aria-hidden="true">
	{#if handView}
		<div
			class="hand"
			class:empty={handView.count === 0}
			style:transform="translate({handView.at.x}px, {handView.at.y}px)"
			style:transition-duration="{handView.ms}ms"
			style:--pebble-size="{handView.size}px"
		>
			<span class="stones">
				{#each { length: Math.min(handView.count, 5) } as _, i (i)}
					<span class="pebble t{(i * 3) % 6}" style:--i={i}></span>
				{/each}
			</span>
			{#if handView.count > 0}
				<span class="tally">{handView.count}</span>
			{/if}
		</div>
	{/if}

	{#each flights as f (f.id)}
		<div
			class="flight"
			style:--fx="{f.from.x}px"
			style:--fy="{f.from.y}px"
			style:--tx="{f.to.x}px"
			style:--ty="{f.to.y}px"
			style:--ms="{f.ms}ms"
			style:--pebble-size="{f.size}px"
			style:--quan-size="{f.size * 2.6}px"
			onanimationend={(event) => {
				if (event.target === event.currentTarget) land(f.id);
			}}
		>
			{#if f.quan}
				<span class="quan-stone"></span>
			{/if}
			{#each f.stones as i (i)}
				<span class="pebble t{(i * 5) % 6}" style:--i={i}></span>
			{/each}
			{#if f.points > 0}
				<span class="gain">+{f.points}</span>
			{/if}
		</div>
	{/each}
</div>

<style>
	.layer {
		position: absolute;
		inset: 0;
		z-index: 5;
		overflow: visible;
		pointer-events: none;
	}

	/* The handful, held above the square it is over, on a soft ring of chalk dust
	   so it reads as in the air rather than as part of the pile below it. */
	.hand {
		position: absolute;
		left: 0;
		top: 0;
		width: 0;
		height: 0;
		transition: transform linear;
		transition-timing-function: cubic-bezier(0.45, 0.05, 0.4, 1);
		will-change: transform;
	}

	.stones,
	.flight {
		display: block;
	}

	.stones .pebble,
	.flight .pebble {
		position: absolute;
		left: calc(var(--pebble-size) * (0.6 * sin(calc(var(--i) * 2.4rad)) - 0.5));
		top: calc(var(--pebble-size) * (0.5 * cos(calc(var(--i) * 2.4rad)) - 0.5));
	}

	.stones {
		position: absolute;
		left: 0;
		top: calc(var(--pebble-size) * -1.3);
		filter: drop-shadow(0 7px 4px rgb(0 0 0 / 65%));
	}

	.stones::before {
		content: '';
		position: absolute;
		left: calc(var(--pebble-size) * -1.5);
		top: calc(var(--pebble-size) * -1.5);
		width: calc(var(--pebble-size) * 3);
		height: calc(var(--pebble-size) * 3);
		border: 2px solid var(--chalk-legal);
		border-radius: 50%;
		background: rgb(255 215 107 / 22%);
	}

	.hand.empty .stones::before {
		opacity: 0.45;
	}

	.tally {
		position: absolute;
		left: calc(var(--pebble-size) * 0.9);
		top: calc(var(--pebble-size) * -2.6);
		min-width: 1.5em;
		padding: 0 4px;
		border-radius: 10px;
		background: var(--chalk);
		color: var(--earth-3);
		font-family: var(--font-display);
		font-size: 0.8rem;
		font-weight: 700;
		line-height: 1.35;
		text-align: center;
		box-shadow: 0 1px 3px rgb(0 0 0 / 45%);
	}

	.flight {
		position: absolute;
		left: 0;
		top: 0;
		width: 0;
		height: 0;
		animation: fly var(--ms) cubic-bezier(0.5, 0, 0.3, 1) both;
		will-change: transform, opacity;
	}

	.flight .quan-stone {
		position: absolute;
		transform: translate(-50%, -50%);
	}

	@keyframes fly {
		from {
			transform: translate(var(--fx), var(--fy)) scale(1);
		}
		55% {
			opacity: 1;
		}
		to {
			transform: translate(var(--tx), var(--ty)) scale(0.75);
			opacity: 0.15;
		}
	}

	/* The points, chalked in the air over the stones they stand for. */
	.gain {
		position: absolute;
		left: 0;
		top: calc(var(--pebble-size) * -2.4);
		transform: translateX(-50%);
		color: var(--chalk-legal);
		font-family: var(--font-display);
		font-size: 1.1rem;
		font-weight: 700;
		line-height: 1.3;
		/* It flies off the board and over the page, so it carries its own ground. */
		padding: 0 6px;
		border-radius: 10px;
		background: var(--earth-3);
	}
</style>
