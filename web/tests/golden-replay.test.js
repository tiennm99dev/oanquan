// The proof that the client holds no rules and needs none. These are real games
// from the real engine, frame by frame, as the server would send them. Applying
// each step with nothing but arithmetic has to land exactly on the position the
// server sent with that turn.

import { readFileSync, readdirSync } from 'node:fs';
import { join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { describe, expect, it } from 'vitest';
import { fromBinary } from '@bufbuild/protobuf';
import { ServerMessageSchema, StepKind } from '../src/lib/proto/oanquan/v1/game_pb.js';
import { createGameStore } from '../src/lib/stores/game.svelte.js';
import { applyNextStep, beginReplay, finishEntry, initialState, reduce } from '../src/lib/game/reducer.js';

const goldenDir = fileURLToPath(new URL('../../proto/testdata/golden', import.meta.url));

const scenarios = readdirSync(goldenDir, { withFileTypes: true })
	.filter((entry) => entry.isDirectory())
	.map((entry) => entry.name);

/**
 * @param {string} scenario
 * @returns {import('../src/lib/proto/oanquan/v1/game_pb.js').ServerMessage[]}
 */
function frames(scenario) {
	const dir = join(goldenDir, scenario);
	return readdirSync(dir)
		.filter((f) => f.endsWith('.bin'))
		.sort()
		.map((f) => fromBinary(ServerMessageSchema, readFileSync(join(dir, f))));
}

/** @param {import('../src/lib/proto/oanquan/v1/game_pb.js').Position} p */
function wireBoard(p) {
	return {
		small: [...p.small],
		hasQuan: [...p.hasQuan],
		captured: [...p.captured],
		debt: [...p.debt],
		toMove: p.toMove,
		legalSquares: [...p.legalSquares]
	};
}

describe('the golden games', () => {
	it('are there, both of them, so an empty directory cannot pass as agreement', () => {
		expect(scenarios.sort()).toEqual(['borrow', 'real-game']);
	});

	it('cover every step kind, a borrow and a captured quan stone', () => {
		const steps = scenarios.flatMap((name) =>
			frames(name).flatMap((m) => (m.payload.case === 'turnPlayed' ? m.payload.value.steps : []))
		);
		expect(new Set(steps.map((s) => s.kind))).toEqual(
			new Set([StepKind.LIFT, StepKind.DROP, StepKind.CAPTURE, StepKind.SPREAD])
		);
		expect(steps.some((s) => s.borrowed === 1)).toBe(true);
		expect(steps.some((s) => s.quan)).toBe(true);
	});
});

describe.each(scenarios)('replaying %s', (scenario) => {
	it('lands on the server snapshot after every turn, by arithmetic alone', () => {
		let state = initialState();
		let turns = 0;

		for (const msg of frames(scenario)) {
			state = reduce(state, msg);
			if (msg.payload.case === 'gameOver') {
				state = finishEntry(state);
				continue;
			}
			if (msg.payload.case !== 'turnPlayed') continue;

			const value = msg.payload.value;
			state = beginReplay(state);
			for (let i = 0; i < value.steps.length; i += 1) state = applyNextStep(state);

			// Compared before the snapshot overwrites it. Only the two fields that
			// no step touches, whose turn it is and what may be played, can differ.
			const wanted = wireBoard(value.position);
			expect(state.board).toEqual({
				...wanted,
				toMove: state.board?.toMove,
				legalSquares: state.board?.legalSquares
			});

			state = finishEntry(state);
			expect(state.board).toEqual(wanted);
			expect(state.turnSeq).toBe(value.turnSeq);
			turns += 1;
		}

		expect(turns).toBeGreaterThan(0);
		expect(state.phase).toBe('over');
		expect(state.result).not.toBeNull();
	});

	it('reaches the same end through the player, under reduced motion', () => {
		const store = createGameStore({ reducedMotion: () => true, hidden: () => false });
		const all = frames(scenario);

		for (const msg of all) {
			store.apply(msg);
			// Nothing is ever left queued: reduced motion jumps straight to the
			// snapshot, one message at a time.
			expect(store.animating).toBe(false);
			if (msg.payload.case === 'turnPlayed') {
				expect(store.state.board).toEqual(wireBoard(msg.payload.value.position));
			}
		}

		expect(store.state.phase).toBe('over');
		const last = all[all.length - 1];
		if (last.payload.case !== 'gameOver') throw new Error('a game ends with its result');
		expect(store.state.result?.uncounted).toBe(last.payload.value.uncounted);
	});
});
