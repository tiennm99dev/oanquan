import { errorMessage, rejectMessage } from '$lib/i18n/vi.js';
import { GameMode, Seat, StepKind } from '$lib/proto/oanquan/v1/game_pb.js';
import { applyStep } from './replay.js';

/**
 * The client's whole model of a game, and every way it changes.
 *
 * A pure `(state, message) -> state`: no timers, no DOM, no runes, so the same
 * code runs under plain Vitest and behind the store. The board on screen and
 * the server's latest word are deliberately not the same thing. A `TurnPlayed`
 * goes onto `queue` when it arrives and only reaches `board` as the replay
 * player plays it out, so a position, its legal squares and its turn number are
 * always adopted together, at the moment the stones have stopped moving.
 * @typedef {import('$lib/proto/oanquan/v1/game_pb.js').ServerMessage} ServerMessage
 * @typedef {import('$lib/proto/oanquan/v1/game_pb.js').ChatMessage} WireChatMessage
 * @typedef {import('$lib/proto/oanquan/v1/game_pb.js').Position} WirePosition
 * @typedef {import('$lib/proto/oanquan/v1/game_pb.js').PlayerSlot} WirePlayerSlot
 * @typedef {import('./replay.js').BoardView} BoardView
 * @typedef {import('./replay.js').StepLike} StepLike
 * @typedef {{ playerId: string, name: string, isMe: boolean, isOwner: boolean, ready: boolean, connected: boolean }} PlayerSlot
 * @typedef {{ seat: number, name: string, isMe: boolean, connected: boolean }} GamePlayer
 * @typedef {{ n: number, fromMe: boolean, playerId: string, author: string, text: string, atMs: number }} ChatLine
 * @typedef {{ captured: number, row: number, debt: number, net: number }} SeatCount
 * @typedef {{ reason: number, winner: number, a: SeatCount, b: SeatCount, uncounted: number }} GameResult
 * @typedef {object} QueuedTurn
 * @property {'turn'} kind
 * @property {number} seat
 * @property {number} square
 * @property {number} direction
 * @property {boolean} auto
 * @property {StepLike[]} steps
 * @property {number} animationMs
 * @property {BoardView} board - the authoritative result
 * @property {number} turnSeq
 * @typedef {{ kind: 'over', result: GameResult }} QueuedOver
 * @typedef {QueuedTurn | QueuedOver} QueueEntry
 * @typedef {{ seat: number, gained: number, tookQuan: boolean, auto: boolean, spread: boolean }} TurnSummary
 * @typedef {object} GameState
 * @property {'idle' | 'lobby' | 'playing' | 'over'} phase
 * @property {string} nickname - as the server accepted it, never as typed
 * @property {string} roomCode
 * @property {PlayerSlot[]} roomPlayers
 * @property {boolean} canStart
 * @property {number} maxPlayers
 * @property {number} minPlayers
 * @property {number} graceMs
 * @property {boolean} queued - waiting in the quick-match queue
 * @property {ChatLine[]} chat - oldest first, capped at CHAT_WINDOW
 * @property {number} chatCount - how many lines this connection was told about
 * @property {number} chatKey - the last list key handed to a chat line
 * @property {string | null} error
 * @property {string | null} rejection - why the last move was refused
 * @property {number} mode - a GameMode enum value
 * @property {number} yourSeat - a Seat enum value
 * @property {GamePlayer[]} players
 * @property {BoardView | null} board - the position on screen
 * @property {number} turnSeq - the turn `board` shows, and what a move is tagged with
 * @property {number} deadlineMs - the server's latest deadline, 0 with no clock
 * @property {number} turnLimitMs - 0 with no clock
 * @property {boolean} lastAuto - the clock played the last move on screen
 * @property {boolean} moveSent - a move is on its way and unanswered
 * @property {number | null} lastLift
 * @property {number[]} lastCaptures
 * @property {TurnSummary | null} lastTurn
 * @property {QueueEntry[]} queue - the head is the one playing while `replayNext` is set
 * @property {number | null} replayNext - the next step of the head to apply
 * @property {GameResult | null} result
 */

/**
 * How many messages the panel holds. The same window the server keeps, so the
 * two can never disagree about what the conversation is.
 */
export const CHAT_WINDOW = 20;

/**
 * The longest line the server keeps. The field stops here, so a long message is
 * not cut short with no warning. The server counts runes and the field UTF-16
 * units, which only ever errs towards the field stopping first.
 */
export const CHAT_MAX_LENGTH = 200;

/**
 * Error codes that also end this connection's membership of the room, so the
 * model has to stop describing one.
 */
const LEAVES_ROOM = new Set(['internal_error', 'room_idle_closed', 'session_not_resumable']);

/**
 * A match the server could not open leaves nobody queued, and the only frame
 * that says so is one of these refusals.
 */
const ENDS_THE_QUEUE = new Set(['server_full', 'room_start_failed', 'server_restarting']);

/** @returns {GameState} */
export function initialState() {
	return {
		phase: 'idle',
		nickname: '',
		roomCode: '',
		roomPlayers: [],
		canStart: false,
		maxPlayers: 0,
		minPlayers: 0,
		graceMs: 0,
		queued: false,
		chat: [],
		chatCount: 0,
		chatKey: 0,
		error: null,
		rejection: null,
		...freshGame()
	};
}

/**
 * Everything that belongs to one game rather than to the room it is in.
 * @returns {Pick<GameState, 'mode' | 'yourSeat' | 'players' | 'board' | 'turnSeq' | 'deadlineMs' | 'turnLimitMs' | 'lastAuto' | 'moveSent' | 'lastLift' | 'lastCaptures' | 'lastTurn' | 'queue' | 'replayNext' | 'result'>}
 */
function freshGame() {
	return {
		mode: GameMode.UNSPECIFIED,
		yourSeat: Seat.UNSPECIFIED,
		players: [],
		board: null,
		turnSeq: 0,
		deadlineMs: 0,
		turnLimitMs: 0,
		lastAuto: false,
		moveSent: false,
		lastLift: null,
		lastCaptures: [],
		lastTurn: null,
		queue: [],
		replayNext: null,
		result: null
	};
}

/**
 * Back to the pre-game shape, keeping the identity fields and the room. A game
 * ending, or a new one starting, does not change which room this is.
 * @param {GameState} state
 * @returns {GameState}
 */
export function withoutGame(state) {
	return { ...state, ...freshGame(), phase: 'idle', error: null, rejection: null };
}

/**
 * This connection is not in a room any more. The name and the list keys
 * survive: the first still belongs to the session, and reusing the second would
 * hand a new line the key of one still on its way out of the DOM.
 * @param {GameState} state
 * @returns {GameState}
 */
export function withoutRoom(state) {
	return { ...initialState(), nickname: state.nickname, chatKey: state.chatKey };
}

/**
 * Reads a position off the wire. This is the boundary: a board of any other
 * shape cannot be drawn or replayed, so it is refused here, and the store logs
 * and drops the message rather than rendering half of it.
 * @param {WirePosition | undefined} position
 * @returns {BoardView}
 */
function toBoard(position) {
	if (
		!position ||
		position.small.length !== 12 ||
		position.hasQuan.length !== 2 ||
		position.captured.length !== 2 ||
		position.debt.length !== 2
	) {
		throw new Error('malformed position');
	}
	return {
		small: [...position.small],
		hasQuan: [...position.hasQuan],
		captured: [...position.captured],
		debt: [...position.debt],
		toMove: position.toMove,
		legalSquares: [...position.legalSquares]
	};
}

/**
 * @param {WirePlayerSlot} p
 * @returns {PlayerSlot}
 */
function toSlot(p) {
	return {
		playerId: p.playerId,
		name: p.name,
		isMe: p.isMe,
		isOwner: p.isOwner,
		ready: p.ready,
		connected: p.connected
	};
}

/**
 * @param {import('$lib/proto/oanquan/v1/game_pb.js').SeatResult | undefined} r
 * @returns {SeatCount}
 */
function toSeatCount(r) {
	return { captured: r?.captured ?? 0, row: r?.row ?? 0, debt: r?.debt ?? 0, net: r?.net ?? 0 };
}

/**
 * @param {WireChatMessage} m
 * @param {number} n - the list key
 * @returns {ChatLine}
 */
function toChatLine(m, n) {
	return {
		n,
		fromMe: m.fromMe,
		playerId: m.playerId,
		author: m.author,
		text: m.text,
		// int64 on the wire, which the runtime hands over as a bigint. Nothing
		// downstream expects one.
		atMs: Number(m.sentUnixMs)
	};
}

/**
 * Applies one ServerMessage. Every arm of the oneof is handled here and nowhere
 * else, so adding a message to the protocol has one place in the client that
 * has to learn about it.
 * @param {GameState} state
 * @param {ServerMessage} msg
 * @returns {GameState}
 */
export function reduce(state, msg) {
	const payload = msg.payload;

	switch (payload.case) {
		case 'welcome':
			// The server sanitizes the requested name, so what it returns is the
			// only name safe to display. A place in the quick-match queue belongs
			// to one connection, so a new one is never holding one.
			return { ...state, nickname: payload.value.acceptedNickname, queued: false };

		case 'roomState': {
			const value = payload.value;
			// The room says no game is running, this client is still drawing one,
			// and no result is on its way through the replay queue: the frames that
			// ended it were lost with an old socket. What is on screen is stale.
			const staleGame =
				!value.gameInProgress &&
				state.phase === 'playing' &&
				!state.queue.some((entry) => entry.kind === 'over');
			const base = staleGame ? withoutGame(state) : state;
			return {
				...base,
				// A room existing is proof the wait is over, whether or not a
				// quickMatchStatus already said so.
				queued: false,
				// One snapshot, applied wholesale. Merging fields selectively is
				// how a client ends up believing a mixture of two states the
				// server was never in.
				roomCode: value.roomCode,
				canStart: value.canStart,
				maxPlayers: value.maxPlayers,
				minPlayers: value.minPlayers,
				graceMs: value.graceMs,
				roomPlayers: value.players.map(toSlot),
				// The lobby is where a room sits when no game is on. `over` keeps
				// its result panel, which the lobby appears beneath.
				phase: base.phase === 'idle' ? 'lobby' : base.phase
			};
		}

		case 'gameStarted': {
			const value = payload.value;
			// Also the snapshot on a resume: there is no trace replay after one,
			// so whatever was still queued is simply superseded.
			return {
				...withoutGame(state),
				phase: 'playing',
				queued: false,
				mode: value.mode,
				yourSeat: value.yourSeat,
				players: value.players.map((p) => ({
					seat: p.seat,
					name: p.name,
					isMe: p.isMe,
					connected: p.connected
				})),
				board: toBoard(value.position),
				turnSeq: value.turnSeq,
				deadlineMs: Number(value.deadlineUnixMs),
				turnLimitMs: value.turnLimitMs
			};
		}

		case 'turnPlayed': {
			const value = payload.value;
			return {
				...state,
				// The deadline is taken now rather than at the end of the replay.
				// It already allows for the animation, and the old one has passed.
				deadlineMs: Number(value.deadlineUnixMs),
				moveSent: false,
				rejection: null,
				queue: [
					...state.queue,
					{
						kind: 'turn',
						seat: value.seat,
						square: value.square,
						direction: value.direction,
						auto: value.auto,
						steps: value.steps.map((s) => ({
							kind: s.kind,
							square: s.square,
							count: s.count,
							quan: s.quan,
							seat: s.seat,
							borrowed: s.borrowed,
							atMs: s.atMs
						})),
						animationMs: value.animationMs,
						board: toBoard(value.position),
						turnSeq: value.turnSeq
					}
				]
			};
		}

		case 'gameOver': {
			const value = payload.value;
			return {
				...state,
				queue: [
					...state.queue,
					{
						kind: 'over',
						result: {
							reason: value.reason,
							winner: value.winner,
							a: toSeatCount(value.a),
							b: toSeatCount(value.b),
							uncounted: value.uncounted
						}
					}
				]
			};
		}

		case 'moveRejected':
			return {
				...state,
				moveSent: false,
				rejection: rejectMessage(payload.value.reason)
			};

		case 'chatMessage': {
			const key = state.chatKey + 1;
			return {
				...state,
				chatKey: key,
				chatCount: state.chatCount + 1,
				// Trimmed to the server's window, so a long conversation and a
				// replayed one are the same list.
				chat: [...state.chat, toChatLine(payload.value, key)].slice(-CHAT_WINDOW)
			};
		}

		case 'chatHistory': {
			// A snapshot replaces; it never merges. A line already on screen keeps
			// its key, though. The replay after every reconnect resends the whole
			// window, and re-keying every row inside a live region reads to a
			// screen reader as twenty new messages.
			const unclaimed = [...state.chat];
			let key = state.chatKey;
			const chat = payload.value.messages.map((m) => {
				const line = toChatLine(m, key + 1);
				const at = unclaimed.findIndex(
					(old) =>
						old.atMs === line.atMs && old.playerId === line.playerId && old.text === line.text
				);
				if (at >= 0) return { ...line, n: unclaimed.splice(at, 1)[0].n };
				key += 1;
				return line;
			});
			return { ...state, chat, chatKey: key, chatCount: chat.length };
		}

		case 'error': {
			const code = payload.value.code;
			const base = LEAVES_ROOM.has(code) ? withoutRoom(state) : state;
			return {
				...base,
				moveSent: false,
				queued: ENDS_THE_QUEUE.has(code) ? false : base.queued,
				error: errorMessage(code)
			};
		}

		case 'quickMatchStatus':
			// Queued means seated nowhere: a pairing that fell through hands back a
			// player who may already have been shown a room.
			if (payload.value.queued) return { ...withoutRoom(state), queued: true };
			return { ...state, queued: false };

		case 'pong':
			// Handled by the transport, which owns the clock offset.
			return state;

		default:
			// A message this build does not know. Silence would make the next
			// contract addition look like a network problem, so say so.
			console.warn('unhandled server message', payload.case);
			return state;
	}
}

/**
 * Whether something is queued or playing, so the board on screen is behind the
 * server's latest word.
 * @param {GameState} state
 * @returns {boolean}
 */
export function isAnimating(state) {
	return state.queue.length > 0;
}

/**
 * How many turns wait behind the one at the head. A GameOver costs no time on
 * screen, so it does not count: the last turn of a game always arrives with one
 * behind it, and that must not read as a client falling behind.
 * @param {GameState} state
 * @returns {number}
 */
export function turnsBehind(state) {
	return state.queue.slice(1).filter((entry) => entry.kind === 'turn').length;
}

/**
 * Starts the replay of the turn at the head of the queue.
 * @param {GameState} state
 * @returns {GameState}
 */
export function beginReplay(state) {
	return { ...state, replayNext: 0 };
}

/**
 * Applies the next step of the turn being replayed.
 * @param {GameState} state
 * @returns {GameState}
 */
export function applyNextStep(state) {
	const head = state.queue[0];
	if (!head || head.kind !== 'turn' || state.replayNext === null || !state.board) return state;
	const step = head.steps[state.replayNext];
	if (!step) return state;
	return {
		...state,
		...highlights(head.steps.slice(0, state.replayNext + 1)),
		board: applyStep(state.board, step),
		replayNext: state.replayNext + 1
	};
}

/**
 * What the board marks after a list of steps: where stones were last lifted and
 * which squares were captured.
 * @param {StepLike[]} steps
 * @returns {Pick<GameState, 'lastLift' | 'lastCaptures'>}
 */
function highlights(steps) {
	const lifts = steps.filter((s) => s.kind === StepKind.LIFT);
	return {
		lastLift: lifts.length ? lifts[lifts.length - 1].square : null,
		lastCaptures: steps.filter((s) => s.kind === StepKind.CAPTURE).map((s) => s.square)
	};
}

/**
 * What the last turn did, for the sentence a screen reader is told. It adds up
 * what the steps say happened and works out nothing else.
 * @param {QueuedTurn} turn
 * @returns {TurnSummary}
 */
function summarize(turn) {
	const captures = turn.steps.filter((s) => s.kind === StepKind.CAPTURE);
	return {
		seat: turn.seat,
		gained: captures.reduce((sum, s) => sum + s.count + (s.quan ? 10 : 0), 0),
		tookQuan: captures.some((s) => s.quan),
		auto: turn.auto,
		spread: turn.steps.some((s) => s.kind === StepKind.SPREAD)
	};
}

/**
 * Finishes the head of the queue. A turn overwrites the board with its snapshot,
 * which is authoritative whatever the replay did or skipped. A GameOver opens
 * the result, and only ever after the replay before it.
 * @param {GameState} state
 * @returns {GameState}
 */
export function finishEntry(state) {
	const [head, ...queue] = state.queue;
	if (!head) return state;
	if (head.kind === 'over') {
		return {
			...state,
			queue,
			replayNext: null,
			phase: 'over',
			deadlineMs: 0,
			moveSent: false,
			result: head.result
		};
	}
	return {
		...state,
		...highlights(head.steps),
		queue,
		replayNext: null,
		board: head.board,
		turnSeq: head.turnSeq,
		lastAuto: head.auto,
		lastTurn: summarize(head)
	};
}

/**
 * Jumps past everything queued, straight to the last snapshot.
 * @param {GameState} state
 * @returns {GameState}
 */
export function flushQueue(state) {
	let next = state;
	while (next.queue.length > 0) next = finishEntry(next);
	return next;
}

/**
 * The squares a click may choose right now. The server's list is taken as it
 * stands and only ever narrowed: to nothing while the board on screen is behind
 * the server, while a move is unanswered, and when it is the other side's turn.
 * @param {GameState} state
 * @returns {number[]}
 */
export function enabledSquares(state) {
	const board = state.board;
	if (state.phase !== 'playing' || !board || isAnimating(state) || state.moveSent) return [];
	if (state.mode !== GameMode.LOCAL && state.yourSeat !== board.toMove) return [];
	return board.legalSquares;
}
