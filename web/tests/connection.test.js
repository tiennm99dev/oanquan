// @vitest-environment jsdom

// The module-level connection is what a screen actually calls. These tests
// drive it through a stubbed WebSocket, because what they pin is which resume
// token a screen's socket carries and what happens to the board when the
// server refuses one.

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { create, fromBinary, toBinary } from '@bufbuild/protobuf';
import {
	ClientMessageSchema,
	ServerMessageSchema
} from '../src/lib/proto/oanquan/v1/game_pb.js';
import { game } from '../src/lib/stores/game.svelte.js';
import { settings } from '../src/lib/stores/settings.svelte.js';
import {
	Status,
	connect,
	connection,
	disconnect,
	renamedSinceHello
} from '../src/lib/ws/connection.svelte.js';
import { receive } from './component-support.js';

const RESUME_KEY = 'oanquan.resumeToken';

/** @type {FakeWebSocket[]} */
let sockets = [];

class FakeWebSocket {
	/** @param {string} url */
	constructor(url) {
		this.url = url;
		this.readyState = 0;
		this.binaryType = '';
		/** @type {Uint8Array[]} */
		this.sent = [];
		this.onopen = () => {};
		this.onmessage = (/** @type {{ data: ArrayBuffer }} */ _event) => {};
		this.onclose = () => {};
		this.onerror = () => {};
		sockets.push(this);
	}

	send(/** @type {Uint8Array} */ bytes) {
		this.sent.push(bytes);
	}

	close() {}

	open() {
		this.readyState = 1;
		this.onopen();
	}

	/**
	 * @param {string} kind
	 * @param {object} value
	 */
	deliver(kind, value) {
		const msg = create(ServerMessageSchema, { payload: { case: kind, value } });
		this.onmessage({ data: toBinary(ServerMessageSchema, msg).buffer });
	}

	helloToken() {
		const [first] = this.sent.map((b) => fromBinary(ClientMessageSchema, new Uint8Array(b)));
		return first.payload.case === 'hello' ? first.payload.value.resumeToken : null;
	}
}

const greeting = { sessionId: 's1', resumeToken: 'fresh-token', protocolVersion: 1, acceptedNickname: 'Minh' };

beforeEach(() => {
	sockets = [];
	sessionStorage.clear();
	vi.stubGlobal('WebSocket', FakeWebSocket);
	game.leave();
});

afterEach(() => {
	disconnect();
	vi.unstubAllGlobals();
});

describe('opening a socket for a game of its own', () => {
	it('does not replay a token left by an earlier game or tab', () => {
		sessionStorage.setItem(RESUME_KEY, 'left-behind');

		connect({ freshSession: true });
		sockets[0].open();

		expect(sockets[0].helloToken()).toBe('');
	});

	it('replays the stored token when nothing asked for a fresh session', () => {
		sessionStorage.setItem(RESUME_KEY, 'left-behind');

		connect();
		sockets[0].open();

		expect(sockets[0].helloToken()).toBe('left-behind');
	});

	it('keeps the token this game was given, so a dropped socket still resumes', () => {
		sessionStorage.setItem(RESUME_KEY, 'left-behind');
		connect({ freshSession: true });
		sockets[0].open();
		sockets[0].deliver('welcome', greeting);
		sockets[0].deliver('gameStarted', { players: [] });

		// A rematch asks again on the socket that already exists. That must
		// not throw away the token the game in progress is resumable by.
		connect({ freshSession: true });

		expect(sessionStorage.getItem(RESUME_KEY)).toBe('fresh-token');
		expect(sockets).toHaveLength(1);
	});
});

describe('getting the network back', () => {
	it('reconnects at once when the browser says it is online', () => {
		connect();
		sockets[0].open();
		sockets[0].readyState = 3;
		sockets[0].onclose();

		window.dispatchEvent(new Event('online'));

		expect(sockets).toHaveLength(2);
	});

	it('reconnects at once when the page becomes visible again', () => {
		connect();
		sockets[0].open();
		sockets[0].readyState = 3;
		sockets[0].onclose();

		document.dispatchEvent(new Event('visibilitychange'));

		expect(sockets).toHaveLength(2);
	});
});

describe('a client the server stopped for good', () => {
	it('is replaced by the next request for a socket', () => {
		connect();
		sockets[0].open();
		sockets[0].deliver('error', { code: 'session_idle', message: '' });
		sockets[0].readyState = 3;
		sockets[0].onclose();
		expect(connection.status).toBe(Status.CLOSED);

		connect();

		expect(sockets).toHaveLength(2);
	});
});

describe('the name a socket said hello under', () => {
	it('is noticed when the field changes afterwards', () => {
		settings.setNickname('TenCu');
		connect();
		sockets[0].open();
		expect(renamedSinceHello()).toBe(false);

		settings.setNickname('TenMoi');

		expect(renamedSinceHello()).toBe(true);
	});
});

describe('a resume the server refuses', () => {
	it('clears the room the board still shows, and still says why', () => {
		receive('roomState', {
			roomCode: 'ABCD',
			canStart: false,
			maxPlayers: 2,
			minPlayers: 2,
			graceMs: 30_000,
			players: [{ playerId: 'p1', name: 'Minh', isMe: true, connected: true }]
		});
		expect(game.state.phase).toBe('lobby');
		sessionStorage.setItem(RESUME_KEY, 'old-token');

		connect();
		sockets[0].open();
		sockets[0].deliver('welcome', greeting);
		sockets[0].deliver('error', { code: 'session_not_resumable', message: '' });

		expect(game.state.phase).toBe('idle');
		expect(game.state.roomCode).toBe('');
		expect(game.state.error).toBe('Không khôi phục được ván đấu trước.');
	});
});
