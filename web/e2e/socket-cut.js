/**
 * A controllable break in a page's WebSocket.
 *
 * Offline emulation is not usable here: Chromium's network conditions do not
 * apply to a loopback socket, so a test that "went offline" against a local
 * server kept playing quite happily. Routing the socket cuts it for real.
 *
 * The server does not reliably see it, though: closing a routed connection is
 * observed by the page but does not always reach the far end, so the grace
 * window may never start. That makes this the right tool for what the client
 * does about a dead socket, and the wrong one for what the server does about a
 * missing player. For that, take the page away instead.
 * @param {import('@playwright/test').Page} page
 */
export async function cuttableSocket(page) {
	/** @type {import('@playwright/test').WebSocketRoute | null} */
	let live = null;
	/** @type {import('@playwright/test').WebSocketRoute | null} */
	let upstream = null;
	let blocked = false;

	await page.routeWebSocket(/\/ws$/, (ws) => {
		if (blocked) {
			// Refuse without connecting, so the client keeps retrying and the
			// outage lasts as long as the test wants it to.
			ws.close({ code: 1006 });
			return;
		}
		live = ws;
		// With no message handlers registered, frames are proxied in both
		// directions, so the game runs against the real server as usual.
		upstream = ws.connectToServer();
	});

	return {
		/** Drops the current connection, optionally refusing reconnects too. */
		async cut({ sustained = false } = {}) {
			blocked = sustained;
			// Both halves. Closing only the page side leaves the server holding
			// a connection it thinks is fine, so it never starts the grace
			// window and the opponent is never told.
			await upstream?.close({ code: 1006 });
			await live?.close({ code: 1006 });
			upstream = null;
			live = null;
		},
		/** Lets the next reconnect through. */
		restore() {
			blocked = false;
		}
	};
}

/**
 * A network path that goes silent without closing, which `cuttableSocket` cannot show:
 * a frozen connection stays open at both ends while nothing crosses it, so the server
 * counts the player as connected and queues them frames they never receive. New
 * connections pass as usual, as they do when a phone has moved to another network.
 * @param {import('@playwright/test').Page} page
 */
export async function freezableSocket(page) {
	let connections = 0;
	/** @type {{ ws: import('@playwright/test').WebSocketRoute, frozen: boolean } | null} */
	let current = null;

	await page.routeWebSocket(/\/ws$/, (ws) => {
		connections += 1;
		const link = { ws, frozen: false };
		current = link;
		const server = ws.connectToServer();
		ws.onMessage((message) => {
			if (!link.frozen) server.send(message);
		});
		server.onMessage((message) => {
			if (!link.frozen) ws.send(message);
		});
	});

	return {
		/** How many sockets the page has opened so far. */
		connections: () => connections,
		/** Stops anything crossing the current connection in either direction. */
		freeze() {
			if (current) current.frozen = true;
		},
		/** Ends the browser's half only. The server goes on thinking it is connected. */
		async dropBrowserSide() {
			await current?.ws.close({ code: 1006 });
		}
	};
}
