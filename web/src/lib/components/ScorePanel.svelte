<script>
	import { seatIndex } from '$lib/game/replay.js';
	import { layoutPebbles } from '$lib/game/pebbles.js';
	import { t } from '$lib/i18n/vi.js';
	import { Seat } from '$lib/proto/oanquan/v1/game_pb.js';
	import { game } from '$lib/stores/game.svelte.js';
	import { seatLabel } from '$lib/stores/seat-labels.js';

	/**
	 * One player's tray: a woven basket of what they have eaten, and what they
	 * owe. It also marks where captured stones fly to and spread stones fly from,
	 * so the replay layer finds it by `data-tray`.
	 * @type {{ seat: number }}
	 */
	let { seat } = $props();

	/** A basket of stones, not a tally: the number beside it is the exact figure. */
	const MAX_DRAWN = 12;

	const key = $derived(seat === Seat.B ? 'b' : 'a');
	const index = $derived(seatIndex(seat));
	const captured = $derived(game.state.board?.captured[index] ?? 0);
	const debt = $derived(game.state.board?.debt[index] ?? 0);
	const onTurn = $derived(
		game.state.phase === 'playing' && !game.animating && game.state.board?.toMove === seat
	);
	const name = $derived(seatLabel(game.state, seat));
	const stones = $derived(layoutPebbles(index + 3, Math.min(captured, MAX_DRAWN)));
</script>

<section class="tray" class:on-turn={onTurn} style:--seat="var(--player-{index + 1})">
	<div class="who">
		<span class="dot" aria-hidden="true"></span>
		<span class="name">{name}</span>
	</div>

	<div class="figures">
		{#if debt > 0}
			<span class="figure debt">
				<span class="label">{t.debtLabel}</span>
				<strong data-testid={`debt-${key}`}>{debt}</strong>
			</span>
		{:else}
			<span class="sr-only" data-testid={`debt-${key}`}>{debt}</span>
		{/if}
		<span class="figure">
			<span class="label">{t.capturedLabel}</span>
			<strong data-testid={`captured-${key}`}>{captured}</strong>
		</span>
		<span class="basket" data-tray={key} aria-hidden="true">
			{#each stones as p, i (i)}
				<span
					class="pebble t{p.tone}"
					style:left="{p.x}%"
					style:top="{p.y}%"
					style:--turn="{p.turn}deg"
				></span>
			{/each}
		</span>
	</div>
</section>

<style>
	.tray {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: var(--space-2);
		min-height: 46px;
		padding: var(--space-1) var(--space-3);
		border: 1px solid var(--border);
		border-left: 4px solid var(--seat);
		border-radius: var(--radius-sm);
		background: var(--surface);
		transition:
			background-color 200ms ease-out,
			border-color 200ms ease-out;
	}

	.tray.on-turn {
		border-color: var(--seat);
		background: var(--accent-soft);
		font-weight: 600;
	}

	.who {
		display: flex;
		align-items: center;
		gap: var(--space-2);
		min-width: 0;
	}

	.dot {
		flex: none;
		width: 10px;
		height: 10px;
		border-radius: 50%;
		background: var(--seat);
		opacity: 0.35;
	}

	.on-turn .dot {
		opacity: 1;
	}

	.name {
		overflow: hidden;
		white-space: nowrap;
		text-overflow: ellipsis;
		font-size: var(--text-2);
	}

	.figures {
		display: flex;
		align-items: center;
		flex: none;
		gap: var(--space-3);
	}

	.figure {
		display: flex;
		align-items: baseline;
		gap: var(--space-1);
	}

	.label {
		color: var(--text-muted);
		font-size: var(--text-1);
	}

	.figure strong {
		font-family: var(--font-display);
		font-size: var(--text-5);
		font-variant-numeric: tabular-nums;
		line-height: 1.1;
	}

	.debt strong {
		color: var(--danger);
		font-size: var(--text-4);
	}

	/* A shallow woven nia basket, in the same oval as its picture so the shadow
	   stays inside the rim. */
	.basket {
		position: relative;
		display: block;
		flex: none;
		width: 60px;
		height: 40px;
		border-radius: 50%;
		background: url('/art/nia.webp') center / contain no-repeat;
		box-shadow: inset 0 2px 5px rgb(40 22 5 / 35%);
		--pebble-size: 11px;
	}

	:global([data-theme='dark']) .basket {
		filter: brightness(0.85);
	}

	.basket .pebble {
		position: absolute;
		transform: translate(-50%, -50%) rotate(var(--turn));
	}
</style>
