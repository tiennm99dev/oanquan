<script>
	import { untrack } from 'svelte';
	import { goto } from '$app/navigation';
	import AlertBanner from '$lib/components/AlertBanner.svelte';
	import GameTable from '$lib/components/GameTable.svelte';
	import ResultPanel from '$lib/components/ResultPanel.svelte';
	import { t } from '$lib/i18n/vi.js';
	import { createBotSession } from '$lib/stores/bot-session.svelte.js';
	import { game } from '$lib/stores/game.svelte.js';
	import { leaveRoom } from '$lib/ws/messages.js';
	import {
		Status,
		connect,
		connection,
		disconnect,
		forgetSession,
		hasStoredSession,
		send
	} from '$lib/ws/connection.svelte.js';

	/**
	 * A game with one socket, against the bot or on the same device. The two
	 * screens differ in what they ask for and what they show first, and share all
	 * of this: the socket's lifetime, resuming after a reload, and "Chơi lại",
	 * which opens a new room.
	 * @type {{
	 *   mode: number,
	 *   choice: () => number,
	 *   start: (choice: number) => import('$lib/proto/oanquan/v1/game_pb.js').ClientMessage,
	 *   setup: import('svelte').Snippet<[() => void, boolean]>
	 * }}
	 */
	let { mode, choice, start, setup } = $props();

	/** How long a resume may run on an open socket before the setup comes back. */
	const RESUME_TIMEOUT_MS = 5000;

	const session = createBotSession({ start: (c) => send(start(c)) });

	let resuming = $state(false);
	let starting = $state(false);

	const s = $derived(game.state);
	const inGame = $derived(s.phase === 'playing' || s.phase === 'over');
	const open = $derived(connection.status === Status.OPEN);

	function teardown() {
		// A game still running has to be given up, or its room would idle on with
		// nobody at the board. A finished one is held open for a reload to read its
		// result, and this says nobody is coming back for it.
		if (game.state.phase !== 'idle') send(leaveRoom());
		session.cancel();
		disconnect();
		game.leave();
		starting = false;
		resuming = false;
	}

	// Owns the socket for as long as this screen is on. A reload lands here with
	// a token, and comes back to the same board.
	$effect(() => {
		untrack(() => {
			game.leave();
			if (hasStoredSession()) {
				resuming = true;
				connect();
			}
		});
		return () => untrack(teardown);
	});

	$effect(() => {
		const isOpen = open;
		untrack(() => session.flush(isOpen));
	});

	$effect(() => {
		if (s.phase !== 'playing') return;
		untrack(() => {
			resuming = false;
			starting = false;
			// A tab holding a token for a different kind of game, reached by typing
			// the address. This screen cannot show that game, so it gives it up.
			if (s.mode !== mode) teardown();
		});
	});

	// The server closed the room, refused the start, or refused the resume. There
	// is no game coming, so the setup comes back, and only the resume stays quiet:
	// it is not something the player asked for.
	$effect(() => {
		if (!s.error) return;
		untrack(() => {
			starting = false;
			if (resuming) abandonResume();
		});
	});

	$effect(() => {
		if (!(resuming && open)) return;
		const timer = setTimeout(abandonResume, RESUME_TIMEOUT_MS);
		return () => clearTimeout(timer);
	});

	function abandonResume() {
		resuming = false;
		forgetSession();
		game.clearError();
		// The socket was opened to reclaim a seat, under an old session. Closing
		// it means a new game introduces the player under the name they have now.
		disconnect();
	}

	function begin() {
		starting = true;
		game.reset();
		session.request(choice());
		// The handshake carries the nickname as it stands now, which is why the
		// connection waits until the player has actually asked for a game.
		connect({ freshSession: true });
		session.flush(connection.status === Status.OPEN);
	}

	function goHome() {
		goto('/');
	}
</script>

{#if inGame}
	<GameTable onleave={teardown}>
		{#snippet after()}
			{#if s.phase === 'over'}
				<ResultPanel onrematch={begin} onhome={goHome} />
			{/if}
		{/snippet}
	</GameTable>
{:else if starting || resuming}
	<p class="waiting" role="status">{connection.status === Status.OPEN ? t.starting : t.connecting}</p>
{:else}
	{#if s.error}
		<AlertBanner testid="start-error" ondismiss={() => game.clearError()}>{s.error}</AlertBanner>
	{/if}
	{@render setup(begin, session.state.pending !== null)}
{/if}

<style>
	.waiting {
		margin: var(--space-8) 0;
		color: var(--text-muted);
		font-family: var(--font-display);
		font-size: var(--text-4);
		text-align: center;
	}
</style>
