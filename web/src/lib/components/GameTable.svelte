<script>
	import { untrack } from 'svelte';
	import AlertBanner from '$lib/components/AlertBanner.svelte';
	import ArmedButton from '$lib/components/ArmedButton.svelte';
	import Board from '$lib/components/Board.svelte';
	import ConnectionBadge from '$lib/components/ConnectionBadge.svelte';
	import CountdownRing from '$lib/components/CountdownRing.svelte';
	import DirectionPicker from '$lib/components/DirectionPicker.svelte';
	import ReplayLayer from '$lib/components/ReplayLayer.svelte';
	import ScorePanel from '$lib/components/ScorePanel.svelte';
	import { typingElsewhere } from '$lib/focus.js';
	import { isRotated } from '$lib/game/board-view.js';
	import { fill, t } from '$lib/i18n/vi.js';
	import { Seat } from '$lib/proto/oanquan/v1/game_pb.js';
	import { game } from '$lib/stores/game.svelte.js';
	import { seatLabel, turnAnnouncement, turnLine } from '$lib/stores/seat-labels.js';
	import { Status, connection, sendMove } from '$lib/ws/connection.svelte.js';

	/**
	 * Everything around a running game, shared by all three game screens: who is
	 * on turn, the two trays, the board with its replay layer, and the arrows.
	 *
	 * The only state of its own is which square is chosen, which the server has
	 * no interest in until a direction goes with it.
	 * @type {{
	 *   onleave: () => void,
	 *   leaveConfirm?: string,
	 *   banner?: import('svelte').Snippet,
	 *   after?: import('svelte').Snippet
	 * }}
	 */
	let { onleave, leaveConfirm = t.leaveGameSure, banner, after } = $props();

	/** @type {number | null} */
	let chosen = $state(null);
	// A move the socket would not take. The buttons look live until the status
	// catches up, and pressing one must not simply do nothing.
	let notSent = $state(false);
	/** @type {HTMLElement | undefined} */
	let table = $state();

	const s = $derived(game.state);
	const board = $derived(s.board);
	const online = $derived(connection.status === Status.OPEN);
	const enabled = $derived(online ? game.enabledSquares : []);
	const myTurn = $derived(enabled.length > 0);
	const rotated = $derived(isRotated(s.yourSeat));
	const playing = $derived(s.phase === 'playing');

	// Your own row runs along the bottom, so your tray is the one below it. A
	// same-device board stays fixed with A at the bottom.
	const bottomSeat = $derived(rotated ? Seat.B : Seat.A);
	const topSeat = $derived(rotated ? Seat.A : Seat.B);

	const prompt = $derived.by(() => {
		if (game.animating) return t.sowing;
		if (s.moveSent) return t.waitingForMove;
		return playing && board ? turnLine(s) : '';
	});

	const announcement = $derived(game.animating ? '' : turnAnnouncement(s, s.lastTurn));

	// A choice only stands while the square can still be chosen.
	$effect(() => {
		if (chosen !== null && !enabled.includes(chosen)) chosen = null;
	});

	$effect(() => {
		if (online) notSent = false;
	});

	// Choosing a move unmounts the arrows that held the focus, which leaves a keyboard
	// player at the top of the page. When a turn comes round with the focus nowhere,
	// it goes to the board. Focus anywhere else is the player's own doing and stays.
	$effect(() => {
		if (!myTurn) return;
		untrack(() => {
			const active = document.activeElement;
			if (active && active !== document.body) return;
			focusIn('[data-legal="true"]');
		});
	});

	/** @param {string} selector */
	function focusIn(selector) {
		const element = table?.querySelector(selector);
		if (element instanceof HTMLElement) element.focus({ preventScroll: true });
	}

	/** @param {number} square */
	function choose(square) {
		chosen = chosen === square ? null : square;
	}

	/** @param {number} direction */
	function pick(direction) {
		if (chosen === null) return;
		notSent = !sendMove(chosen, direction);
		if (!notSent) chosen = null;
	}

	/** @param {KeyboardEvent} event */
	function onkeydown(event) {
		if (event.key !== 'Escape' || chosen === null) return;
		const square = chosen;
		chosen = null;
		// The arrows holding the focus are about to go, so it returns to the square
		// the player changed their mind about.
		if (!typingElsewhere()) {
			focusIn(`[data-testid="square-${square}"]`);
		}
	}
</script>

<svelte:window {onkeydown} />

<section class="table" bind:this={table}>
	<div class="status">
		<p
			class="turn"
			class:mine={myTurn}
			data-testid="turn-indicator"
			data-my-turn={myTurn}
		>
			{prompt}
		</p>
		<CountdownRing />
		<ConnectionBadge compact />
	</div>

	{#if banner}{@render banner()}{/if}

	{#if notSent}
		<AlertBanner testid="move-not-sent">{t.moveNotSent}</AlertBanner>
	{/if}
	{#if s.rejection}
		<AlertBanner testid="move-rejected">{s.rejection}</AlertBanner>
	{/if}
	{#if s.error}
		<AlertBanner testid="game-error" ondismiss={() => game.clearError()}>{s.error}</AlertBanner>
	{/if}

	{#if board}
		<ScorePanel seat={topSeat} />
		<Board {chosen} {online} onchoose={choose} />
		<ScorePanel seat={bottomSeat} />
	{/if}

	<ReplayLayer scope={table} />

	<!-- Always the same height, so choosing a square does not move the board. -->
	{#if playing}
		<div class="chooser">
			{#if chosen !== null && board}
				<p class="hint">{fill(t.chooseDirection, { count: board.small[chosen] })}</p>
				<DirectionPicker
					square={chosen}
					count={board.small[chosen]}
					{rotated}
					onpick={pick}
				/>
			{:else if myTurn}
				<p class="hint">
					{game.isLocal
						? fill(t.choosePromptLocal, { name: seatLabel(s, board?.toMove ?? Seat.A) })
						: t.choosePrompt}
				</p>
			{/if}
		</div>
	{/if}

	{#if after}{@render after()}{/if}

	{#if playing}
		<div class="foot">
			<ArmedButton
				class="leave"
				label={t.leaveGame}
				confirmLabel={leaveConfirm}
				testid="leave-game"
				onconfirm={onleave}
			/>
			<!-- A new tab: leaving this screen leaves the game. -->
			<a class="rules-link" href="/rules" target="_blank" rel="noopener">{t.rulesLink}</a>
		</div>
	{/if}

	<p class="sr-only" role="status" aria-live="polite" data-testid="announcer">{announcement}</p>
</section>

<style>
	.table {
		position: relative;
		display: flex;
		flex-direction: column;
		gap: var(--space-2);
		width: 100%;
		max-width: 820px;
		margin-inline: auto;
		padding-bottom: var(--space-3);
	}

	.status {
		display: flex;
		align-items: center;
		gap: var(--space-2);
		min-height: 52px;
	}

	.turn {
		flex: 1;
		min-width: 0;
		margin: 0;
		color: var(--text-muted);
		font-family: var(--font-display);
		font-size: var(--text-4);
		font-weight: 700;
	}

	.turn.mine {
		color: var(--accent);
	}

	.chooser {
		display: flex;
		flex-direction: column;
		justify-content: center;
		gap: var(--space-1);
		min-height: 86px;
	}

	.hint {
		margin: 0;
		color: var(--text-muted);
		font-size: var(--text-2);
		text-align: center;
	}

	.foot {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: var(--space-3);
	}

	.foot :global(.leave) {
		min-height: 44px;
		padding: var(--space-2) var(--space-3);
		border: 1px solid var(--border-strong);
		border-radius: var(--radius-sm);
		background: transparent;
		color: var(--text-muted);
		font-size: var(--text-2);
	}

	.foot :global(.leave.arming) {
		border-color: var(--danger);
		background: var(--danger-soft);
		color: var(--danger);
		font-weight: 700;
	}
</style>
