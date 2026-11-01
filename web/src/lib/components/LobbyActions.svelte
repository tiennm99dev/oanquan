<script>
	import AlertBanner from '$lib/components/AlertBanner.svelte';
	import { fill, t } from '$lib/i18n/vi.js';
	import { game } from '$lib/stores/game.svelte.js';
	import { Status, connection } from '$lib/ws/connection.svelte.js';

	/**
	 * What this player does next in the room: the owner starts, a guest readies.
	 * It lives apart from the lobby so a finished game can show it inside the
	 * result, where a phone player is already looking, with the hint and any
	 * refusal staying beside the button they explain.
	 *
	 * The callbacks report whether the request actually reached the server. A
	 * socket that has just dropped answers `false` and holds the request for the
	 * caller to retry once the socket reopens: `actionHeld` is that retry showing
	 * here, so the banner clears itself once it lands.
	 * @type {{
	 *   actionHeld?: boolean,
	 *   onready: (ready: boolean) => boolean,
	 *   onstart: () => boolean
	 * }}
	 */
	let { actionHeld = false, onready, onstart } = $props();

	const s = $derived(game.state);
	const shortHanded = $derived(s.roomPlayers.length < s.minPlayers);
	const offline = $derived(connection.status !== Status.OPEN);
	// The owner is who everybody else is waiting on, so the hint has to stop
	// telling a ready guest to keep waiting once the owner has dropped.
	const ownerAway = $derived(s.roomPlayers.some((p) => p.isOwner && !p.connected));
</script>

<p class="hint">
	{#if ownerAway}
		{t.ownerAway}
	{:else if game.isOwner && shortHanded}
		{fill(t.ownerNeedsMore, { n: s.minPlayers })}
	{:else if game.isOwner}
		{t.ownerStartsHint}
	{:else if game.isReady}
		{t.waitingForStart}
	{:else}
		{t.guestReadyHint}
	{/if}
</p>

<!--
	Where the button is, not in the chat panel below the fold: every refusal
	the lobby can produce answers a button, and down there "Bắt đầu" would look
	broken.
-->
{#if s.error}
	<AlertBanner testid="lobby-error" ondismiss={() => game.clearError()}>{s.error}</AlertBanner>
{:else if actionHeld}
	<AlertBanner testid="lobby-unsent">{t.reconnecting}</AlertBanner>
{/if}

<div class="actions">
	{#if game.isOwner}
		<button
			type="button"
			class="primary"
			disabled={!s.canStart || offline}
			data-testid="start-game"
			onclick={() => onstart()}
		>
			{t.startGame}
		</button>
	{:else}
		<button
			type="button"
			class="primary"
			class:on={game.isReady}
			disabled={offline}
			data-testid="ready"
			onclick={() => onready(!game.isReady)}
		>
			{game.isReady ? t.unready : t.ready}
		</button>
	{/if}
</div>

<style>
	.hint {
		margin: 0;
		color: var(--text-muted);
		font-size: var(--text-2);
		text-align: center;
	}

	.actions {
		display: flex;
		gap: var(--space-2);
	}

	.actions button {
		flex: 1;
		/* Still a full 44px: readying and starting are what a player came
		   here to press. */
		min-height: 44px;
		padding: var(--space-3) var(--space-3);
		border: 1px solid var(--border-strong);
		border-radius: var(--radius-sm);
		background: var(--surface);
		font-weight: 600;
	}

	.actions .primary {
		border-color: transparent;
		background: var(--accent);
		color: var(--accent-text);
		transition: background-color 150ms ease-out;
	}

	.actions .primary:hover:not(:disabled) {
		background: var(--accent-hover);
	}

	.actions .primary:active:not(:disabled) {
		background: var(--accent-pressed);
	}

	.actions .primary.on,
	.actions .primary.on:hover:not(:disabled),
	.actions .primary.on:active:not(:disabled) {
		background: var(--surface-alt);
		color: var(--text-muted);
	}

	.actions button:disabled {
		background: var(--surface-alt);
		border-color: var(--border);
		color: var(--text-muted);
	}
</style>
