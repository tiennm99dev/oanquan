import { fromBinary, toBinary } from '@bufbuild/protobuf';
import { ClientMessageSchema, ServerMessageSchema } from '$lib/proto/oanquan/v1/game_pb.js';
import { hello, ping } from './messages.js';

/**
 * @typedef {import('$lib/proto/oanquan/v1/game_pb.js').ClientMessage} ClientMessage
 * @typedef {import('$lib/proto/oanquan/v1/game_pb.js').ServerMessage} ServerMessage
 */

/** Connection states surfaced to the UI. */
export const Status = {
	CONNECTING: 'connecting',
	OPEN: 'open',
	RECONNECTING: 'reconnecting',
	CLOSED: 'closed'
};

/**
 * Reconnect delays in milliseconds, capped rather than unbounded. The last
 * value repeats forever: a server that has been down for a minute is being
 * restarted or redeployed, and hammering it does not bring it back sooner.
 */
export const BACKOFF_MS = [500, 1000, 2000, 4000, 8000];

/** How often the clock-offset probe is sent while the socket is open. */
export const PING_INTERVAL_MS = 5000;

/**
 * How long the client waits for any frame before deciding the socket is dead.
 *
 * A connection that fails without closing — a phone leaving coverage, a laptop
 * suspending, a network dropping every packet — leaves `onclose` unfired, so
 * the page would keep showing a live connection and a running countdown over a
 * socket nothing can reach. Waiting on the browser is not enough either: closing
 * such a socket holds `onclose` back until its closing handshake gives up, which
 * outlasts the server's reconnect window. So past this the socket is abandoned on
 * the spot and a new one started, inside the window that keeps the seat.
 */
export const LIVENESS_TIMEOUT_MS = 3 * PING_INTERVAL_MS;

/**
 * How long a socket gets to answer a probe when there is reason to doubt it: the
 * network just came back, or the page just became visible. Silence on a socket
 * that stopped working is the likely outcome of both, and the player is looking.
 */
export const WAKE_PROBE_MS = 3000;

/**
 * Server errors that reconnecting cannot fix.
 *
 * The server closes the socket after refusing a `Hello` it cannot speak to, and
 * the next attempt would send the same rejected handshake. Without this the
 * client reconnects every half second forever after a deploy that bumps the
 * protocol. A socket closed for sitting idle with no game is the same: coming
 * straight back would just start the same wait, and the next request opens a new
 * one anyway.
 */
const TERMINAL_ERROR_CODES = new Set(['protocol_version_mismatch', 'session_idle']);

const RESUME_KEY = 'oanquan.resumeToken';

/**
 * How many recent clock probes are kept. The offset comes from the one with
 * the shortest round trip among them, because its one-way delay estimate
 * (half the round trip) can be wrong by the least.
 */
const CLOCK_SAMPLES = 5;

/**
 * Resolves the socket URL from the page's own origin.
 *
 * The dev server proxies /ws to the Go binary and production serves both from
 * one origin, so the client never has an environment-specific URL to get
 * wrong. That divergence is the one thing that would work under `npm run dev`
 * and break the moment the binary serves the bundle.
 * @param {{ protocol: string, host: string }} loc
 * @returns {string}
 */
export function socketUrl(loc) {
	const scheme = loc.protocol === 'https:' ? 'wss:' : 'ws:';
	return `${scheme}//${loc.host}/ws`;
}

/**
 * Session storage, not local: a resume token belongs to one tab's game, and
 * two tabs sharing one token would fight over the same seat. Access is guarded
 * because a private-mode browser can throw on the property itself, not only on
 * the call.
 * @returns {Storage | null}
 */
function safeSessionStorage() {
	try {
		return globalThis.sessionStorage ?? null;
	} catch {
		return null;
	}
}

/**
 * Whether this tab held a seat the server might still be able to restore.
 *
 * A screen that would otherwise wait for the player to ask for something uses
 * this to reconnect straight away, so refreshing the page mid-game returns to
 * the game rather than to the lobby.
 * @returns {boolean}
 */
export function hasStoredSession() {
	try {
		return !!safeSessionStorage()?.getItem(RESUME_KEY);
	} catch {
		return false;
	}
}

/**
 * Drops this tab's resume token so the next Hello starts a fresh session.
 *
 * Module-level rather than a client method because a screen that wants a
 * fresh game has to forget a token left by an earlier tab or game before it
 * has a client to ask.
 */
export function forgetStoredSession() {
	try {
		safeSessionStorage()?.removeItem(RESUME_KEY);
	} catch {
		// Same as storeToken: nothing to recover.
	}
}

/**
 * Creates the socket client.
 *
 * Everything environment-shaped is injected, so the reconnect schedule and the
 * clock offset can be tested without a real socket or a real clock.
 * @param {object} options
 * @param {() => string} options.nickname - read at each connect, so a name
 *   changed between attempts is the one the server is told about
 * @param {(msg: ServerMessage) => void} options.onMessage
 * @param {(status: string) => void} [options.onStatus]
 * @param {() => void} [options.onResumeRefused] - the server answered a Hello
 *   that carried a resume token with an error instead of restoring the seat,
 *   so whatever room the UI still shows is gone
 * @param {string} [options.url]
 * @param {(url: string) => WebSocket} [options.socketFactory]
 * @param {() => number} [options.now]
 * @param {() => number} [options.random] - jitter source
 * @param {typeof setTimeout} [options.schedule]
 * @param {(id: ReturnType<typeof setTimeout>) => void} [options.cancel]
 */
export function createClient({
	nickname,
	onMessage,
	onStatus = () => {},
	onResumeRefused = () => {},
	url = socketUrl(globalThis.location ?? { protocol: 'http:', host: 'localhost' }),
	socketFactory = (u) => new WebSocket(u),
	now = () => Date.now(),
	random = Math.random,
	schedule = setTimeout,
	cancel = clearTimeout
}) {
	/** @type {WebSocket | null} */
	let socket = null;
	let attempt = 0;
	// Set by a deliberate close and by a server error that reconnecting cannot
	// fix. Both mean the same thing to onclose: do not come back.
	let stopReconnecting = false;
	/** @type {ReturnType<typeof setTimeout> | null} */
	let reconnectTimer = null;
	/** @type {ReturnType<typeof setTimeout> | null} */
	let pingTimer = null;
	/** @type {ReturnType<typeof setTimeout> | null} */
	let probeTimer = null;
	let clockOffsetMs = 0;
	/** @type {{ rtt: number, offset: number }[]} */
	let clockSamples = [];
	// True from a Welcome that answered a token-carrying Hello until the next
	// frame that is not a Pong. A resume is answered with the Welcome and then
	// either the restored room or an error, in that order, so an error in this
	// window is the refusal.
	let awaitingResume = false;
	// Whether the Hello sent on the current socket carried a resume token.
	let helloResumed = false;
	// The token the current Welcome carried, until a frame shows it stands for a
	// seat. Until then the stored token stays what it was, because it is the one
	// the server still honours if this connection is lost, and a session with no
	// seat has nothing a reload could restore.
	let unseatedToken = '';
	let status = Status.CLOSED;
	// When a frame last arrived. Any frame counts: the point is whether the
	// socket still carries traffic, not which message proved it.
	let lastFrameAt = 0;

	/** @param {string} next */
	function setStatus(next) {
		if (status === next) return;
		status = next;
		onStatus(next);
	}

	function storedToken() {
		try {
			return safeSessionStorage()?.getItem(RESUME_KEY) ?? '';
		} catch {
			return '';
		}
	}

	/** @param {string} token */
	function storeToken(token) {
		try {
			safeSessionStorage()?.setItem(RESUME_KEY, token);
		} catch {
			// A browser refusing storage costs the player a reconnect, not the
			// session. There is nothing to recover here.
		}
	}

	function stopPing() {
		if (pingTimer !== null) {
			cancel(pingTimer);
			pingTimer = null;
		}
		stopProbe();
	}

	function stopProbe() {
		if (probeTimer !== null) {
			cancel(probeTimer);
			probeTimer = null;
		}
	}

	/**
	 * Gives up on the current socket without waiting for it to agree. Its handlers
	 * go first, so a late `onclose` cannot act on a client that has moved on.
	 */
	function abandonSocket() {
		const ws = socket;
		stopPing();
		socket = null;
		if (ws) {
			ws.onopen = null;
			ws.onmessage = null;
			ws.onclose = null;
			ws.onerror = null;
			ws.close();
		}
		scheduleReconnect();
	}

	function schedulePing() {
		stopPing();
		const due = now() + PING_INTERVAL_MS;

		pingTimer = schedule(() => {
			// A backgrounded tab has its timers throttled, so this can fire
			// minutes late through no fault of the connection. Judging silence
			// on a tick that was itself late would close a healthy socket every
			// time the player switched tabs; the next on-time tick decides.
			const onTime = now() - due <= PING_INTERVAL_MS;

			if (onTime && now() - lastFrameAt > LIVENESS_TIMEOUT_MS) {
				abandonSocket();
				return;
			}
			send(ping(now()));
			schedulePing();
		}, PING_INTERVAL_MS);
	}

	/**
	 * Backoff with jitter: several tabs dropped by one restart would otherwise
	 * come back in lockstep and arrive as a single burst.
	 */
	function nextDelay() {
		const base = BACKOFF_MS[Math.min(attempt, BACKOFF_MS.length - 1)];
		attempt += 1;
		return Math.round(base * (0.5 + 0.5 * random()));
	}

	function scheduleReconnect() {
		if (stopReconnecting || reconnectTimer !== null) return;
		setStatus(Status.RECONNECTING);
		reconnectTimer = schedule(() => {
			reconnectTimer = null;
			open();
		}, nextDelay());
	}

	function open() {
		stopReconnecting = false;
		setStatus(attempt === 0 ? Status.CONNECTING : Status.RECONNECTING);

		const ws = socketFactory(url);
		ws.binaryType = 'arraybuffer';
		socket = ws;

		ws.onopen = () => {
			lastFrameAt = now();
			// Hello goes out before the status is announced. The server refuses
			// every other message until the handshake lands, and a listener
			// reacting to "open" by sending something would otherwise race it.
			const token = storedToken();
			helloResumed = token !== '';
			awaitingResume = false;
			send(hello({ nickname: nickname(), resumeToken: token }));
			// Probe the clock immediately rather than waiting out the first
			// interval. GameStarted arrives about one round trip after Hello, so
			// a deferred first probe would leave the opening turn counting down
			// against the raw device clock.
			send(ping(now()));
			schedulePing();
			setStatus(Status.OPEN);
		};

		ws.onmessage = (event) => {
			let msg;
			try {
				msg = fromBinary(ServerMessageSchema, new Uint8Array(event.data));
			} catch {
				// An undecodable frame is a contract violation, not a game
				// event. Dropping it stops one bad frame from ending the
				// session; an incompatible peer is caught by the server's own
				// version check instead.
				return;
			}
			lastFrameAt = now();
			stopProbe();
			intercept(msg);
			onMessage(msg);
		};

		ws.onclose = () => {
			stopPing();
			socket = null;
			if (stopReconnecting) {
				setStatus(Status.CLOSED);
				return;
			}
			scheduleReconnect();
		};

		ws.onerror = () => {
			// onclose always follows, and that is where the reconnect is
			// scheduled. Handling both would schedule it twice.
		};
	}

	/**
	 * Some messages are the transport's own business before the UI sees them:
	 * Welcome carries the token a reconnect needs, the first frame that shows a
	 * seat makes that token worth storing, and Pong is the clock probe. All are
	 * still forwarded, because the UI shows the accepted nickname and the room.
	 * @param {ServerMessage} msg
	 */
	function intercept(msg) {
		const payload = msg.payload;
		if (awaitingResume && payload.case !== 'pong') {
			awaitingResume = false;
			if (payload.case === 'error') {
				// The token is spent, and the room the UI still shows is not
				// this connection's any more. Dropping the token keeps the next
				// reconnect from asking for the same refusal again.
				forgetStoredSession();
				onResumeRefused();
			}
		}
		if (payload.case === 'welcome') {
			// The backoff resets here, not when the socket opens. A server that
			// accepts the connection and then rejects the handshake would
			// otherwise look like a success to the schedule, and every retry
			// would start again from the shortest delay.
			attempt = 0;
			awaitingResume = helloResumed;
			unseatedToken = payload.value.resumeToken;
			return;
		}
		if (unseatedToken && (payload.case === 'roomState' || payload.case === 'gameStarted')) {
			storeToken(unseatedToken);
			unseatedToken = '';
		}
		if (payload.case === 'error' && TERMINAL_ERROR_CODES.has(payload.value.code)) {
			stopReconnecting = true;
			return;
		}
		if (payload.case === 'pong') {
			const sent = Number(payload.value.clientTimeMs);
			const serverTime = Number(payload.value.serverTimeMs);
			const received = now();
			// Half the round trip is the best estimate of the one-way delay, so
			// the server's timestamp is compared against the midpoint of the
			// exchange rather than against either end of it.
			const rtt = received - sent;
			clockSamples.push({ rtt, offset: serverTime + rtt / 2 - received });
			if (clockSamples.length > CLOCK_SAMPLES) clockSamples.shift();
			// A probe that crossed a congested moment overstates the delay by
			// an unknown, lopsided amount. The quickest recent probe is the
			// least contaminated, and using it keeps the countdown from
			// jumping by the jitter of whichever pong happened to land last.
			clockOffsetMs = clockSamples.reduce((best, s) => (s.rtt < best.rtt ? s : best)).offset;
		}
	}

	/** @param {ClientMessage} msg */
	function send(msg) {
		if (!socket || socket.readyState !== 1) return false;
		socket.send(toBinary(ClientMessageSchema, msg));
		return true;
	}

	return {
		connect: open,
		send,
		/** The server's clock as this client best estimates it. */
		serverNow: () => now() + clockOffsetMs,
		clockOffset: () => clockOffsetMs,
		status: () => status,
		/**
		 * Tries again now rather than waiting out the backoff.
		 *
		 * The delay is capped at eight seconds and jittered, which is right for
		 * a client nobody is watching and wrong for a player who is back on the
		 * train's wifi and can see their turn running out. The attempt counter
		 * is reset too: the player asking is new information about the network,
		 * so the schedule starts over rather than continuing to assume the worst.
		 * @returns {boolean} whether an attempt was actually started
		 */
		reconnectNow() {
			// A handshake the server refused outright would be refused again,
			// and a socket that already exists is either open or on its way.
			if (stopReconnecting || socket) return false;
			if (reconnectTimer !== null) {
				cancel(reconnectTimer);
				reconnectTimer = null;
			}
			attempt = 0;
			open();
			return true;
		},
		/**
		 * There is new reason to doubt the connection: the network came back, or
		 * the page became visible again. With no socket, try now. With one that
		 * looks open, make it prove it, because a socket from before a network
		 * change is usually dead without knowing it. A healthy one answers and is
		 * left alone, which a blind reconnect would not do.
		 */
		wake() {
			if (stopReconnecting) return;
			if (!socket) {
				this.reconnectNow();
				return;
			}
			if (socket.readyState !== 1 || probeTimer !== null) return;
			send(ping(now()));
			probeTimer = schedule(() => {
				probeTimer = null;
				abandonSocket();
			}, WAKE_PROBE_MS);
		},
		/** Deliberate teardown: no reconnect follows. */
		close() {
			stopReconnecting = true;
			stopPing();
			if (reconnectTimer !== null) {
				cancel(reconnectTimer);
				reconnectTimer = null;
			}
			socket?.close();
			socket = null;
			setStatus(Status.CLOSED);
		},
		/** Forgets the resume token so the next Hello starts a fresh session. */
		forgetSession: forgetStoredSession
	};
}
