<script>
	import { fraction, remainingMs, seconds } from '$lib/countdown.js';
	import { fill, t } from '$lib/i18n/vi.js';
	import { game } from '$lib/stores/game.svelte.js';
	import { Status, connection, serverNow } from '$lib/ws/connection.svelte.js';

	const RADIUS = 34;
	const CIRCUMFERENCE = 2 * Math.PI * RADIUS;
	const URGENT_SECONDS = 5;
	/** The two marks worth speaking. Announcing every second would be unusable. */
	const SPOKEN_SECONDS = [10, 5];

	let now = $state(serverNow());

	const limitMs = $derived(game.state.turnLimitMs);
	const running = $derived(game.state.phase === 'playing' && game.state.deadlineMs > 0);
	// Bot and same-device games have no clock, and so no ring at all.
	const hasClock = $derived(running && limitMs > 0);
	// Whose clock this is. The server rewrites the deadline on every turn, so
	// without this the ring counts the opponent's time down and reddens at five
	// seconds: a panic spike, every turn, about nothing the player can act on.
	const mine = $derived(
		hasClock && !game.animating && game.state.board?.toMove === game.state.yourSeat
	);
	// A clock drawn over a socket that cannot carry a move is not a clock the
	// player can beat, and pretending otherwise is worse than saying so.
	const stalled = $derived(hasClock && connection.status !== Status.OPEN);

	// requestAnimationFrame rather than an interval: the arc is a continuous
	// value, and a browser that backgrounds the tab stops the loop, which is
	// exactly right for something purely visual. It runs only while a turn is
	// being timed.
	$effect(() => {
		if (!hasClock) return;
		let frame = requestAnimationFrame(function tick() {
			now = serverNow();
			frame = requestAnimationFrame(tick);
		});
		return () => cancelAnimationFrame(frame);
	});

	const remaining = $derived(hasClock ? remainingMs(game.state.deadlineMs, now) : 0);
	// The deadline includes the sowing animation, so `remaining` is above the
	// limit until the replay has played out. The ring stays full and the label
	// stays at the limit for that long.
	const left = $derived(seconds(remaining, limitMs));
	const filled = $derived(fraction(remaining, limitMs));
	const urgent = $derived(mine && !stalled && left <= URGENT_SECONDS);
	const label = $derived(fill(t.secondsLeft, { n: left }));
	// role="timer" is implicitly aria-live="off", which is right, so a
	// screen-reader player is told nothing. This says it twice per turn, on their
	// own turn only.
	const spoken = $derived(mine && SPOKEN_SECONDS.includes(left) ? left : 0);
</script>

{#if hasClock}
	<div
		class="ring"
		class:mine
		class:urgent
		class:stalled
		role="timer"
		aria-label={label}
		data-testid="turn-clock"
	>
		<svg viewBox="0 0 80 80" aria-hidden="true">
			<circle class="track" cx="40" cy="40" r={RADIUS} />
			<circle
				class="arc"
				cx="40"
				cy="40"
				r={RADIUS}
				stroke-dasharray={CIRCUMFERENCE}
				stroke-dashoffset={CIRCUMFERENCE * (1 - filled)}
			/>
		</svg>
		<span class="value">{left}</span>
	</div>

	<p class="sr-only" role="status" aria-live="polite">
		{spoken ? fill(t.yourTimeLeft, { n: spoken }) : ''}
	</p>
{/if}

<style>
	.ring {
		position: relative;
		flex: none;
		width: 52px;
		height: 52px;
		/* Somebody else's clock: shown, because the turn is timed and that is
		   worth seeing, but not addressed to this player. */
		color: var(--text-muted);
	}

	.ring.mine {
		color: var(--accent);
	}

	.ring.urgent {
		color: var(--danger);
	}

	.ring.stalled {
		opacity: 0.4;
	}

	svg {
		width: 100%;
		height: 100%;
		/* Start the arc at twelve o'clock and run it clockwise. */
		transform: rotate(-90deg);
	}

	circle {
		fill: none;
		stroke-width: 7;
		stroke-linecap: round;
	}

	/*
	 * Green to red is the pair a red-green colour blindness confuses. The ring
	 * thickens and the number grows with it: both survive greyscale.
	 */
	.ring.urgent circle {
		stroke-width: 10;
	}

	.ring.urgent .value {
		font-size: var(--text-5);
	}

	.track {
		stroke: var(--border);
	}

	.arc {
		stroke: currentColor;
	}

	.value {
		position: absolute;
		inset: 0;
		display: grid;
		place-items: center;
		color: var(--text);
		font-family: var(--font-display);
		font-size: var(--text-4);
		font-weight: 700;
		font-variant-numeric: tabular-nums;
	}
</style>
