<script>
	import ConnectionBadge from '$lib/components/ConnectionBadge.svelte';
	import LobbyActions from '$lib/components/LobbyActions.svelte';
	import PlayerStatus from '$lib/components/PlayerStatus.svelte';
	import RoomCodePanel from '$lib/components/RoomCodePanel.svelte';
	import { fill, t } from '$lib/i18n/vi.js';
	import { game } from '$lib/stores/game.svelte.js';

	/**
	 * The room between games. Everything it renders comes from the last
	 * RoomState the server sent, and every button is a request the server is
	 * free to refuse — which is why none of them predict the answer by
	 * changing the screen first.
	 *
	 * `compact` is the lobby that appears under a finished game's result rather
	 * than as the whole screen: the room code shrinks to one line and the board
	 * above already carries the connection state and the away banners, and the
	 * result carries the button that starts the next game.
	 *
	 * `actionHeld`, `onready` and `onstart` go to LobbyActions, so only the full
	 * lobby needs them.
	 * @type {{
	 *   compact?: boolean,
	 *   actionHeld?: boolean,
	 *   onready?: (ready: boolean) => boolean,
	 *   onstart?: () => boolean,
	 *   onleave: () => void
	 * }}
	 */
	let {
		compact = false,
		actionHeld = false,
		onready = () => false,
		onstart = () => false,
		onleave
	} = $props();

	const s = $derived(game.state);
	// The seats nobody is in yet, drawn so a room that is waiting on people
	// looks like one rather than like a room that is simply small.
	// Not under a finished game: the count line above already says so, and an
	// empty row between the result and the button that starts the next game only
	// pushes that button down the screen.
	const empties = $derived(
		compact ? [] : Array.from({ length: game.freeSeats }, (_, i) => i)
	);
</script>

<section class="lobby" class:compact aria-label={t.lobbyTitle}>
	<!-- The board carries these in the compact case, and two connection badges
	     on one screen say nothing the first one did not. -->
	{#if !compact}
		<div class="top">
			<ConnectionBadge />
			<!-- A new tab: this screen leaves the room when it unmounts, so an in-page
			     navigation to the rules would give up the seat. -->
			<a class="rules-link" href="/rules" target="_blank" rel="noopener">{t.rulesLink}</a>
		</div>
		<RoomCodePanel code={s.roomCode} />
	{:else}
		<RoomCodePanel code={s.roomCode} compact />
	{/if}

	<p class="count" data-testid="player-count">
		{fill(t.playerCount, { n: s.roomPlayers.length, max: s.maxPlayers })}
	</p>

	<ul class="seats">
		{#each s.roomPlayers as player (player.playerId)}
			<!-- Owner and ready are different facts about a seat, so they are
			     drawn differently: the owner has no readiness to declare, and
			     painting their row as ready made the highlight read as a claim
			     nobody had made. -->
			<li
				class="seat"
				class:ready={player.ready}
				class:owner={player.isOwner}
				class:me={player.isMe}
			>
				<span class="name">{player.isMe ? s.nickname || t.you : player.name}</span>
				<span class="role">{player.isOwner ? t.owner : t.guest}</span>

				<span class="right">
					{#if !player.connected}
						<span class="state offline">{t.offline}</span>
					{:else if !player.isOwner}
						<!-- The owner has no readiness to show: starting is the statement. -->
						<span class="state" data-testid={player.isMe ? 'my-ready' : `ready-${player.playerId}`}>
							{player.ready ? t.isReady : t.notReady}
						</span>
					{/if}
				</span>
			</li>
		{/each}

		{#each empties as index (index)}
			<li class="seat empty">
				<span class="name muted">{t.emptySeat}</span>
			</li>
		{/each}
	</ul>

	<!-- The grace countdown for a player who dropped. Rendered here too, not
	     only on the board: a room waits in the lobby as often as it plays in
	     it, and "Mất kết nối" on a row says nothing about how long the seat is
	     held. -->
	{#if !compact}
		<PlayerStatus />
	{/if}

	{#if !compact}
		<LobbyActions {actionHeld} {onready} {onstart} />
	{/if}

	<!-- Disabled rather than hidden while ready: the rule is worth seeing, and
	     a button that vanishes reads as a bug. Not gated on the connection —
	     giving up the seat is something the player can always do locally. -->
	<button type="button" class="leave" data-testid="leave-room" disabled={game.isReady} onclick={onleave}>
		{t.leaveRoom}
	</button>
	{#if game.isReady}
		<p class="note">{t.unreadyToLeave}</p>
	{/if}
</section>

<style>
	.lobby {
		display: flex;
		flex-direction: column;
		align-items: stretch;
		gap: var(--space-3);
	}

	.top {
		display: flex;
		align-items: center;
		justify-content: space-between;
	}

	.count {
		margin: 0;
		color: var(--text-muted);
		font-size: var(--text-2);
		font-weight: 600;
	}

	.seats {
		display: flex;
		flex-direction: column;
		gap: var(--space-2);
		margin: 0;
		padding: 0;
		list-style: none;
	}

	.seat {
		display: flex;
		flex-wrap: wrap;
		align-items: baseline;
		gap: var(--space-3);
		/* A seat is a row to read, not a target to hit, so it keeps the type and
		   gives up the padding. */
		padding: var(--space-2) var(--space-4);
		border: 1px solid var(--border);
		border-radius: var(--radius-sm);
		background: var(--surface);
	}

	/* Tighter still under a finished game, where the list is competing with a
	   result panel for the same screen. */
	.compact .seat {
		padding: var(--space-1) var(--space-4);
	}

	/* Readiness is a tint. Being the owner is a marker down the edge: a fact
	   about the seat, not a state it has entered. */
	.seat.ready {
		border-color: var(--accent);
		background: var(--accent-soft);
	}

	.seat.owner {
		border-inline-start: 3px solid var(--accent);
	}

	.seat.empty {
		border-style: dashed;
		background: var(--surface-alt);
	}

	.name {
		font-weight: 600;
	}

	.name.muted {
		color: var(--text-muted);
		font-weight: 400;
	}

	.role {
		padding: 1px var(--space-2);
		border-radius: var(--radius-pill);
		background: var(--surface-alt);
		color: var(--text-muted);
		font-size: var(--text-1);
	}

	/* One right-hand group, so a row keeps its shape whether or not it has a
	   readiness to show. */
	.right {
		display: inline-flex;
		align-items: center;
		gap: var(--space-2);
		margin-left: auto;
	}


	.state {
		color: var(--text-muted);
		font-size: var(--text-2);
	}

	.state.offline {
		color: var(--danger);
	}


	.leave {
		align-self: center;
		min-height: 36px;
		padding: var(--space-1) var(--space-4);
		border: 1px solid var(--border-strong);
		border-radius: var(--radius-sm);
		background: transparent;
		color: var(--text-muted);
		font-size: var(--text-2);
	}

	.leave:disabled {
		opacity: 0.5;
	}

	.note {
		margin: 0;
		color: var(--text-muted);
		font-size: var(--text-2);
		text-align: center;
	}
</style>
