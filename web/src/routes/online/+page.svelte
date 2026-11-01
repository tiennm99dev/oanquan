<script>
	import { untrack } from 'svelte';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import AlertBanner from '$lib/components/AlertBanner.svelte';
	import ChatPanel from '$lib/components/ChatPanel.svelte';
	import ConnectionBadge from '$lib/components/ConnectionBadge.svelte';
	import GameTable from '$lib/components/GameTable.svelte';
	import Lobby from '$lib/components/Lobby.svelte';
	import LobbyActions from '$lib/components/LobbyActions.svelte';
	import NicknameInput from '$lib/components/NicknameInput.svelte';
	import PlayerStatus from '$lib/components/PlayerStatus.svelte';
	import ResultPanel from '$lib/components/ResultPanel.svelte';
	import { errorMessage, fill, t } from '$lib/i18n/vi.js';
	import { GameMode } from '$lib/proto/oanquan/v1/game_pb.js';
	import { isRoomCode, looksComposed, normalizeRoomCode } from '$lib/room-code.js';
	import { game } from '$lib/stores/game.svelte.js';
	import { createRoomSession } from '$lib/stores/room-session.svelte.js';
	import { settings } from '$lib/stores/settings.svelte.js';
	import {
		cancelQuickMatch,
		createRoom,
		joinRoom,
		leaveRoom,
		quickMatch,
		sendChat,
		setReady,
		startGame
	} from '$lib/ws/messages.js';
	import {
		Status,
		connect,
		connection,
		disconnect,
		forgetSession,
		hasStoredSession,
		renamedSinceHello,
		send
	} from '$lib/ws/connection.svelte.js';

	/**
	 * The join/resume/quick-match/leave machine. Extracted to its own store so
	 * the resume time-box below is something Vitest can drive directly instead
	 * of only through a mounted page.
	 */
	const session = createRoomSession();

	/**
	 * How long the wait runs before the screen offers the bot instead. A quick
	 * match with nobody to pair with would otherwise be a dead end of its own.
	 */
	const QUICK_MATCH_NUDGE_S = 20;

	/**
	 * How long a held request waits before the screen stops saying "connecting"
	 * and starts saying something the player can act on. The backoff is capped
	 * at eight seconds and never gives up, so without this the screen would
	 * claim to be connecting for as long as the player was willing to watch it.
	 */
	const STALL_MS = 5000;

	/**
	 * How long `resuming` waits, once the socket is actually open, before the
	 * join form comes back on its own. The backstop for a resume that gets no
	 * answer; a refusal clears it sooner, through the ordinary error path below.
	 */
	const RESUME_TIMEOUT_MS = 5000;

	/**
	 * Where the two-column layout starts. The media queries in the styles below
	 * are the same decision expressed in CSS, so the two must agree: the columns
	 * are drawn there, and what goes in them is decided here.
	 */
	const WIDE = '(min-width: 1000px)';

	// Whether the room is being drawn as two columns. Read from the browser
	// rather than assumed, because the chat panel behaves differently in each:
	// stacked under the board it folds behind an unread count, and beside it
	// there is nothing to fold out of the way of.
	let wide = $state(false);

	$effect(() => {
		const mq = window.matchMedia(WIDE);
		wide = mq.matches;
		/** @param {MediaQueryListEvent} event */
		const onChange = (event) => (wide = event.matches);
		mq.addEventListener('change', onChange);
		return () => mq.removeEventListener('change', onChange);
	});

	// Open in the lobby, where talking is what people are there to do, and folded
	// the moment a game starts, so the board is not pushed off a phone screen by
	// the conversation under it.
	let chatFolded = $state(false);

	// Through a derived, so this runs when the phase changes and not on every
	// message: the store replaces its whole state on each one, and folding the panel
	// then would snap it shut under a player in the middle of typing.
	const phase = $derived(game.state.phase);

	$effect(() => {
		if (phase === 'playing') chatFolded = true;
		else if (phase === 'over') chatFolded = false;
	});

	let codeInput = $state(normalizeRoomCode(page.url.searchParams.get('code') ?? ''));
	let codeError = $state('');

	const inviteCode = $derived(normalizeRoomCode(page.url.searchParams.get('code') ?? ''));
	const playing = $derived(game.state.phase === 'playing' || game.state.phase === 'over');
	// A seat in a room, whichever phase it is in. Both are the same layout: the
	// game or the lobby on one side, the conversation on the other.
	const inRoom = $derived(playing || game.state.phase === 'lobby');
	const named = $derived(settings.state.nickname.trim().length > 0);

	// The resume worked, so nothing that happens from here is its fault, and an
	// invite code held behind it has been answered by arriving in a room.
	$effect(() => {
		if (inRoom) untrack(() => session.noteRoom());
	});

	// A tab holding a token for a bot or same-device game, reached by typing this
	// address. This screen cannot show that game, so it gives it up.
	$effect(() => {
		const wrongGame = game.state.phase === 'playing' && game.state.mode !== GameMode.ONLINE;
		if (wrongGame) untrack(leave);
	});

	// Owns the socket while this screen is on. An invite link is a request to
	// join, so it is honoured on arrival rather than making the player press a
	// button they did not ask for.
	$effect(() => {
		const code = inviteCode;
		untrack(() => {
			game.leave();
			// Deliberately not connecting yet. The nickname is typed on this
			// screen, and Hello carries it once: a socket opened on arrival would
			// introduce the player under whatever name was stored before they got
			// here.
			if (hasStoredSession()) {
				// This tab was already in a game. Reconnecting restores it, which is
				// what a player who refreshed mid-game is expecting.
				//
				// The resume comes first even when the URL carries a code: Hello
				// takes the token with it either way, so joining as well would have
				// the room refuse a second seat to somebody it had just given their
				// old one back to. The code is held instead, and only spent if the
				// resume is refused.
				session.startResume();
				if (isRoomCode(code)) session.holdPendingJoin({ kind: 'join', code });
				connect();
			} else if (isRoomCode(code)) {
				if (named) {
					request({ kind: 'join', code });
				} else {
					// Held, not sent. The name field is already on this screen and the
					// code is already in its field, so this is one button.
					session.setNeedName(true);
				}
			}
		});

		return () => {
			// Leaving this screen is leaving the room, not pausing it: the seat is
			// freed, a game still running is forfeited, and the stored session goes
			// with it so the next visit arrives as a stranger who can join again.
			//
			// A reload is the other thing entirely and never reaches this cleanup,
			// so a refresh still restores the game.
			untrack(() => {
				if (game.state.phase !== 'idle') {
					sendLeave();
					forgetSession();
				}
				if (game.state.queued) send(cancelQuickMatch());
				session.clearPending();
				session.clearAction();
				disconnect();
				game.leave();
			});
		};
	});

	/**
	 * Tells the room this player is going. A ready guest takes it back first,
	 * because the lobby refuses to let a ready player leave: that friction is for
	 * somebody the other player is waiting on, and this is more deliberate than
	 * that. Readiness means nothing during a game, and leaving one is a forfeit.
	 */
	function sendLeave() {
		if (game.state.phase !== 'playing' && game.isReady) send(setReady(false));
		send(leaveRoom());
	}

	// Held requests go out once the handshake has landed: both the one that opens
	// or joins a room, and any lobby action the socket refused while it was down.
	//
	// A lobby action is held back further while the seat is being reclaimed. After
	// a drop the socket is open as soon as Hello is out, but the server re-attaches
	// the seat afterwards, so an action sent in between is answered "not in a room"
	// and lost. The RoomState the resume sends is the proof the seat is back, and
	// it replaces the roster, so a new roster object is what releases the action.
	//
	// Plain lets, not state: they only steer this effect, which already re-runs on
	// the two things it reads.
	let seatLost = false;
	/** @type {unknown} */
	let staleRoster = null;

	$effect(() => {
		const open = connection.status === Status.OPEN;
		const roster = game.state.roomPlayers;
		untrack(() => {
			flush(open);
			if (!open) {
				if (inRoom) seatLost = true;
				// The place in the queue went with the socket, and the player still
				// wants a match: the next connection asks again.
				if (game.state.queued) session.holdPendingJoin({ kind: 'quickMatch' });
				return;
			}
			if (seatLost) {
				if (!inRoom) {
					// The resume was refused and the room is gone: an action aimed at
					// it has nothing left to act on.
					seatLost = false;
					session.clearAction();
					return;
				}
				if (staleRoster === null) staleRoster = roster;
				if (roster === staleRoster) return;
				seatLost = false;
				staleRoster = null;
			}
			session.flushAction(open, dispatchAction);
		});
	});

	// Counts up while queued, for the waiting panel's elapsed time and the bot
	// nudge. Restarted from zero each time the wait begins.
	$effect(() => {
		session.resetQueued();
		if (!game.state.queued) return;
		const id = setInterval(() => session.tickQueued(), 1000);
		return () => clearInterval(id);
	});

	// A request that has been waiting on a socket for longer than a player will
	// believe. Timed from the request rather than from the status, because a
	// backoff cycles between "reconnecting" and "connecting" indefinitely and
	// neither of them is news.
	$effect(() => {
		const waiting = !!session.state.pending && connection.status !== Status.OPEN;
		if (!waiting) {
			session.setStalled(false);
			return;
		}
		const timer = setTimeout(() => session.setStalled(true), STALL_MS);
		return () => clearTimeout(timer);
	});

	// The bound this screen puts on how long a resume may run once the socket is
	// open.
	$effect(() => {
		if (!(session.state.resuming && connection.status === Status.OPEN)) return;
		const timer = setTimeout(abandonResume, RESUME_TIMEOUT_MS);
		return () => clearTimeout(timer);
	});

	// A resume that the server cannot honour is not something the player did.
	// Reporting it would open the form with a red banner about a game they have
	// already left behind, so the token is dropped quietly instead, and an invite
	// code held behind the resume is spent now.
	$effect(() => {
		if (!(session.state.resuming && game.state.error)) return;
		untrack(() => {
			game.clearError();
			abandonResume();
		});
	});

	/**
	 * Gives up on a resume, whichever of the two paths above noticed first: the
	 * token is spent, and an invite code held behind it either goes out now or
	 * waits on the name the player has not typed yet.
	 */
	function abandonResume() {
		session.noteResumeFailed(named);
		forgetSession();
		if (session.state.pending && !session.state.needName) {
			openUnderCurrentName();
			flush(connection.status === Status.OPEN);
		}
	}

	/**
	 * Gets a socket that introduced the player by the name in the field. Hello
	 * carries the name once, so a socket left open by a refused join or a cancelled
	 * queue has to go if the player has renamed themselves since. Only called with no
	 * seat at stake.
	 */
	function openUnderCurrentName() {
		if (renamedSinceHello()) disconnect();
		connect();
	}

	/** @param {import('$lib/stores/room-session.svelte.js').RoomRequest} req */
	function request(req) {
		codeError = '';
		game.clearError();
		session.request(req);
		// The handshake carries the nickname as it stands now, which is why the
		// connection waits until the player has actually asked for a room.
		openUnderCurrentName();
		flush(connection.status === Status.OPEN);
	}

	/** @param {boolean} isOpen */
	function flush(isOpen) {
		session.flush(isOpen, {
			create: () => send(createRoom()),
			join: (code) => send(joinRoom(code)),
			quickMatch: () => send(quickMatch())
		});
	}

	/**
	 * Sends a lobby action. Every one of these is safe to resend regardless of
	 * what happened in between: the server refuses whichever no longer apply
	 * rather than misapplying them, which is why this is also what a held action
	 * is retried through once the socket reopens.
	 * @param {import('$lib/stores/room-session.svelte.js').RoomAction} action
	 * @returns {boolean} whether it reached the server
	 */
	function dispatchAction(action) {
		switch (action.kind) {
			case 'cancelQueue':
				return send(cancelQuickMatch());
			case 'leaveRoom':
				return send(leaveRoom());
			case 'setReady':
				return send(setReady(action.ready));
			case 'startGame':
				return send(startGame());
			default:
				return false;
		}
	}

	/**
	 * Sends a lobby action now, or holds it for the socket to carry once it
	 * reopens. Reports which, so the lobby can say a request is waiting rather
	 * than looking like a button that does nothing.
	 * @param {import('$lib/stores/room-session.svelte.js').RoomAction} action
	 * @returns {boolean} whether it reached the server
	 */
	function act(action) {
		const sent = dispatchAction(action);
		if (!sent) session.holdAction(action);
		return sent;
	}

	function join() {
		const code = normalizeRoomCode(codeInput);
		if (!isRoomCode(code)) {
			codeError = looksComposed(code) ? t.roomCodeComposed : t.roomCodeInvalid;
			return;
		}
		// A blank name is allowed, as the field's hint says: the server gives it the
		// default. Pressing the button is the player's answer to the name prompt.
		request({ kind: 'join', code });
	}

	function create() {
		request({ kind: 'create' });
	}

	function playQuickMatch() {
		request({ kind: 'quickMatch' });
	}

	/** Withdraws from the pairing queue without leaving the page. */
	function cancelQueue() {
		act({ kind: 'cancelQueue' });
		session.clearPending();
	}

	function goHome() {
		goto('/');
	}

	/** @param {boolean} value */
	function ready(value) {
		return act({ kind: 'setReady', ready: value });
	}

	function start() {
		return act({ kind: 'startGame' });
	}

	/**
	 * Gives up the seat without leaving the page: the room may still be there to
	 * rejoin, and the join form is the natural place to land. In a running game
	 * this is the forfeit.
	 *
	 * The local state goes with it. The server sends nothing back to somebody who
	 * is no longer in the room to be told about. The socket closes too, because
	 * the next Hello has to carry the name in the field at that point.
	 */
	function leave() {
		// Sent if the socket can carry it and otherwise dropped, never held: the
		// token is forgotten below, so a held LeaveRoom would be flushed on a fresh
		// session and answered "not in a room". The seat is freed by the reconnect
		// window running out either way.
		sendLeave();
		session.clearPending();
		session.clearAction();
		disconnect();
		game.leave();
	}

	/**
	 * @param {string} text
	 * @returns {boolean} whether the line reached the server
	 */
	function say(text) {
		return send(sendChat(text));
	}
</script>

<svelte:head>
	<title
		>{inRoom && game.state.roomCode
			? fill(t.titleRoom, { code: game.state.roomCode })
			: t.titleOnline}</title
	>
</svelte:head>

<section class="online" class:room={inRoom}>
	{#if inRoom}
		<h1 class="sr-only">{t.onlineTitle}</h1>

		<!-- Two columns where there is room for them. One chat panel across both
		     phases, kept by staying in the same place in the markup: a panel
		     remounted on the way into a game would reopen having read nothing, and
		     the lobby's conversation would come back as unread mail. -->
		<div class="pane game">
			{#if playing}
				<GameTable onleave={leave}>
					{#snippet banner()}
						<PlayerStatus />
					{/snippet}
					{#snippet after()}
						{#if game.state.phase === 'over'}
							<!-- No rematch control: the room is still here, and the next game is
							     agreed the same way the last one was, from inside the result. -->
							<ResultPanel onhome={goHome}>
								{#snippet next()}
									<LobbyActions
										actionHeld={!!session.state.heldAction}
										onready={ready}
										onstart={start}
									/>
								{/snippet}
							</ResultPanel>
							<Lobby
								compact
								onleave={leave}
							/>
						{/if}
					{/snippet}
				</GameTable>
			{:else}
				<Lobby
					actionHeld={!!session.state.heldAction}
					onready={ready}
					onstart={start}
					onleave={leave}
				/>
			{/if}
		</div>

		<div class="pane talk">
			<ChatPanel
				collapsible={!wide}
				column={wide}
				onsend={say}
				bind:folded={chatFolded}
			/>
		</div>
	{:else}
		<h1>{t.onlineTitle}</h1>
		<p class="intro">{t.onlineIntro}</p>

		<div class="status">
			<ConnectionBadge />
		</div>

		<NicknameInput />

		{#if session.state.needName}
			<AlertBanner tone="notice" testid="name-needed">{t.nicknameNeeded}</AlertBanner>
		{/if}

		{#if game.state.error}
			<AlertBanner testid="join-error" ondismiss={() => game.clearError()}>
				{game.state.error}
			</AlertBanner>
		{/if}

		{#if session.state.resumeFailed}
			<!-- Not an error from the store: the message is the same whether the
			     server actually said `session_not_resumable` or simply never
			     answered. -->
			<AlertBanner tone="notice" testid="resume-failed">
				{errorMessage('session_not_resumable')}
			</AlertBanner>
		{/if}

		{#if session.state.stalled}
			<AlertBanner testid="connect-stalled">{t.connectStalled}</AlertBanner>
		{/if}

		{#if game.state.queued}
			<!-- The wait itself. Ends on its own: RoomState replaces this whole branch
			     the moment a match is found, so the only button here is the way out.
			     The running seconds sit outside the live region: inside it, a screen
			     reader announced "n giây" on every tick. -->
			<div class="waiting">
				<p role="status" aria-live="polite">{t.quickMatchWaiting}</p>
				<p class="counter" aria-hidden="true">
					{fill(t.secondsLeft, { n: session.state.queuedForS })}
				</p>
				<button type="button" data-testid="cancel-quick-match" onclick={cancelQueue}>
					{t.quickMatchCancel}
				</button>
				{#if session.state.queuedForS >= QUICK_MATCH_NUDGE_S}
					<p class="hint">
						{t.quickMatchNudge}
						<a href="/bot">{t.quickMatchNudgeLink}</a>
					</p>
				{/if}
			</div>
		{:else}
			<!-- Disabled while a request is in flight. Every impatient tap would send
			     a real request, and the fifth one would come back as "too quickly" to
			     a player who thought they had tapped nothing at all. -->
			<div class="choice">
				<button
					type="button"
					class="primary"
					data-testid="quick-match"
					disabled={!!session.state.pending}
					onclick={playQuickMatch}
				>
					{session.state.pending?.kind === 'quickMatch' ? t.connecting : t.quickMatch}
				</button>
				<p class="choice-hint">{t.quickMatchHint}</p>
			</div>

			<div class="choice">
				<button
					type="button"
					class="primary"
					data-testid="create-room"
					disabled={!!session.state.pending}
					onclick={create}
				>
					{session.state.pending?.kind === 'create' ? t.connecting : t.createRoom}
				</button>
				<p class="choice-hint">{t.createRoomHint}</p>
			</div>

			<form
				class="join"
				onsubmit={(event) => {
					event.preventDefault();
					join();
				}}
			>
				<label for="room-code">{t.roomCodeLabel}</label>
				<div class="row">
					<input
						id="room-code"
						type="text"
						inputmode="text"
						autocapitalize="characters"
						autocomplete="off"
						spellcheck="false"
						data-testid="join-code"
						placeholder={t.roomCodePlaceholder}
						bind:value={codeInput}
						oninput={() => (codeError = '')}
					/>
					<button type="submit" data-testid="join-submit" disabled={!!session.state.pending}>
						{session.state.pending?.kind === 'join' ? t.connecting : t.joinRoom}
					</button>
				</div>
				<p class="hint" class:invalid={codeError}>{codeError || t.roomCodeHint}</p>
			</form>
		{/if}

		<a class="back" href="/">{t.back}</a>
	{/if}
</section>

<style>
	.online {
		display: flex;
		flex-direction: column;
		flex: 1;
		gap: var(--space-3);
		min-height: 0;
		padding-top: var(--space-2);
	}

	/* Joining is a form, not a room: it keeps a form's width whatever the screen
	   the two columns were widened for. */
	.online:not(.room) {
		width: 100%;
		max-width: 480px;
		margin-inline: auto;
		padding-block: var(--space-4);
	}

	.status {
		display: flex;
		align-items: center;
	}

	.pane {
		display: flex;
		flex-direction: column;
		min-width: 0;
	}

	.pane.game {
		gap: var(--space-3);
	}

	/* Stacked: a divider does the work the second column's whitespace does. */
	.pane.talk {
		flex: none;
		padding-top: var(--space-2);
		padding-bottom: var(--space-3);
		border-top: 1px solid var(--border);
	}

	/* Must match WIDE in the script above. */
	@media (min-width: 1000px) {
		.online.room {
			display: grid;
			grid-template-columns: minmax(0, 1fr) minmax(0, 300px);
			align-items: stretch;
			gap: var(--space-5);
		}

		/* Each column scrolls on its own, so a long conversation does not push the
		   board off the screen. */
		.pane {
			min-height: 0;
			overflow-y: auto;
		}

		.pane.talk {
			padding-top: 0;
			padding-left: var(--space-5);
			border-top: 0;
			border-left: 1px solid var(--border);
			overflow: hidden;
		}
	}

	h1 {
		margin: 0;
		font-size: var(--text-5);
	}

	.intro {
		margin: 0;
		color: var(--text-muted);
	}

	.choice {
		display: flex;
		flex-direction: column;
		gap: var(--space-1);
	}

	.choice-hint {
		margin: 0;
		color: var(--text-muted);
		font-size: var(--text-1);
	}

	.primary {
		min-height: 48px;
		padding: var(--space-3);
		border: 0;
		border-radius: var(--radius-sm);
		font-weight: 600;
	}

	.join {
		display: flex;
		flex-direction: column;
		gap: var(--space-2);
	}

	.waiting {
		display: flex;
		flex-direction: column;
		align-items: flex-start;
		gap: var(--space-2);
		padding: var(--space-3);
		border: 1px solid var(--border-strong);
		border-radius: var(--radius-sm);
		background: var(--surface-alt);
	}

	.waiting p {
		margin: 0;
	}

	.waiting .counter {
		color: var(--text-muted);
		font-variant-numeric: tabular-nums;
	}

	.waiting button {
		min-height: 44px;
		padding: var(--space-3) var(--space-4);
		border: 1px solid var(--border-strong);
		border-radius: var(--radius-sm);
		background: var(--surface);
		font-weight: 600;
	}

	label {
		font-weight: 600;
		font-size: var(--text-2);
	}

	.row {
		display: flex;
		gap: var(--space-2);
	}

	input {
		flex: 1;
		min-width: 0;
		padding: var(--space-3) var(--space-4);
		border: 1px solid var(--border-strong);
		border-radius: var(--radius-sm);
		background: var(--surface);
		font-size: var(--text-3);
		letter-spacing: 0.1em;
		text-transform: uppercase;
	}

	.row button {
		min-height: 44px;
		padding: var(--space-3) var(--space-4);
		border: 1px solid var(--border-strong);
		border-radius: var(--radius-sm);
		background: var(--surface-alt);
		font-weight: 600;
	}

	.row button:disabled {
		color: var(--text-muted);
	}

	.hint {
		margin: 0;
		color: var(--text-muted);
		font-size: var(--text-2);
	}

	.hint.invalid {
		color: var(--danger);
	}

	.back {
		align-self: flex-start;
		color: var(--text-muted);
		font-size: var(--text-2);
	}
</style>
