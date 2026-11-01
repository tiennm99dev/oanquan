<script>
	import { endReasonMessages, fill, t } from '$lib/i18n/vi.js';
	import { scrollBehavior } from '$lib/motion.js';
	import { GameEndReason, GameMode, Seat } from '$lib/proto/oanquan/v1/game_pb.js';
	import { game } from '$lib/stores/game.svelte.js';
	import { seatLabel } from '$lib/stores/seat-labels.js';

	/**
	 * The end of a game. The verdict is `result.winner` and nothing else: this
	 * panel never compares nets, because a forfeit's winner can hold the lower
	 * one. The reason comes above the numbers, so a forfeit reads as a forfeit
	 * before anybody looks at a count that did not decide it.
	 *
	 * `onrematch` is for bot and same-device games. An online room has no such
	 * control: `next` carries what starts the next game there, inside the panel
	 * so a phone player sees it with the verdict and does not have to find it.
	 * @type {{ onrematch?: () => void, onhome?: () => void, next?: import('svelte').Snippet }}
	 */
	let { onrematch, onhome, next } = $props();

	const s = $derived(game.state);
	const result = $derived(s.result);
	const forfeit = $derived(result?.reason === GameEndReason.OPPONENT_LEFT);
	const local = $derived(s.mode === GameMode.LOCAL);
	const nameA = $derived(seatLabel(s, Seat.A));
	const nameB = $derived(seatLabel(s, Seat.B));

	const winnerKey = $derived(
		result?.winner === Seat.A ? 'a' : result?.winner === Seat.B ? 'b' : 'draw'
	);

	/**
	 * Stable names for `data-reason`, read by the browser tests.
	 * @type {Record<number, string>}
	 */
	const REASON_KEYS = {
		[GameEndReason.UNSPECIFIED]: 'unspecified',
		[GameEndReason.BOTH_QUAN_CAPTURED]: 'both_quan_captured',
		[GameEndReason.NO_SUPPLY]: 'no_supply',
		[GameEndReason.REPETITION]: 'repetition',
		[GameEndReason.NO_PROGRESS]: 'no_progress',
		[GameEndReason.TURN_LIMIT]: 'turn_limit',
		[GameEndReason.OPPONENT_LEFT]: 'opponent_left'
	};

	const headline = $derived.by(() => {
		if (!result) return '';
		if (result.winner === Seat.UNSPECIFIED) return t.resultDraw;
		const iKnowMySeat = !local && s.yourSeat !== Seat.UNSPECIFIED;
		if (iKnowMySeat) {
			const iWon = result.winner === s.yourSeat;
			if (forfeit) return iWon ? t.resultForfeitYou : t.resultForfeitLose;
			return iWon ? t.resultWinYou : t.resultLoseYou;
		}
		const name = result.winner === Seat.A ? nameA : nameB;
		return fill(forfeit ? t.resultForfeitNamed : t.resultWinNamed, { name });
	});

	const hasDebts = $derived(!!result && result.a.debt + result.b.debt > 0);

	/** @type {HTMLElement | undefined} */
	let panel = $state();

	// On a phone the panel opens below the board. The verdict is what the player
	// is waiting to read, so it comes into view by itself.
	$effect(() => {
		panel?.scrollIntoView?.({ block: 'nearest', behavior: scrollBehavior() });
	});
</script>

{#if result}
	<section
		bind:this={panel}
		class="result"
		data-testid="result"
		data-winner={winnerKey}
		data-reason={REASON_KEYS[result.reason] ?? 'unspecified'}
	>
		<!-- Only the verdict is announced: a live region holding the buttons would
		     read them out again whenever a readiness hint beside them changes. -->
		<div class="verdict" role="status">
			<h2>{headline}</h2>
			<p class="reason">{endReasonMessages[result.reason] ?? ''}</p>
		</div>

		<table>
			<caption>{forfeit ? t.breakdownForfeitTitle : t.breakdownTitle}</caption>
			<thead>
				<tr>
					<td></td>
					<th scope="col">{nameA}</th>
					<th scope="col">{nameB}</th>
				</tr>
			</thead>
			<tbody>
				<tr>
					<th scope="row">{t.rowCaptured}</th>
					<td>{result.a.captured}</td>
					<td>{result.b.captured}</td>
				</tr>
				<tr>
					<th scope="row">{t.rowOnRow}</th>
					<td>{result.a.row}</td>
					<td>{result.b.row}</td>
				</tr>
				{#if hasDebts}
					<tr>
						<th scope="row">{t.rowPaid}</th>
						<td>−{result.a.debt}</td>
						<td>−{result.b.debt}</td>
					</tr>
					<tr>
						<th scope="row">{t.rowReceived}</th>
						<td>+{result.b.debt}</td>
						<td>+{result.a.debt}</td>
					</tr>
				{/if}
				<tr class="total">
					<th scope="row">{t.rowNet}</th>
					<td data-testid="result-net-a">{result.a.net}</td>
					<td data-testid="result-net-b">{result.b.net}</td>
				</tr>
			</tbody>
		</table>

		<p class="uncounted">
			<span class="line">
				<strong>{t.uncountedLabel}:</strong>
				<strong data-testid="result-uncounted">{result.uncounted}</strong>
			</span>
			<span class="hint">{t.uncountedHint}</span>
		</p>

		{#if next}{@render next()}{/if}

		{#if onrematch || onhome}
			<div class="actions">
				{#if onrematch}
					<button type="button" class="primary" data-testid="rematch" onclick={onrematch}>
						{t.rematch}
					</button>
				{/if}
				{#if onhome}
					<button type="button" onclick={onhome}>{t.home}</button>
				{/if}
			</div>
		{/if}
	</section>
{/if}

<style>
	.result {
		display: flex;
		flex-direction: column;
		gap: var(--space-2);
		padding: var(--space-4);
		border: 2px solid var(--border-strong);
		border-radius: var(--radius);
		background: var(--surface);
		box-shadow: var(--shadow);
	}

	.verdict {
		display: flex;
		flex-direction: column;
		gap: var(--space-2);
	}

	h2 {
		margin: 0;
		color: var(--accent);
		font-size: var(--text-5);
		text-align: center;
	}

	.reason {
		margin: 0;
		color: var(--text-muted);
		text-align: center;
	}

	table {
		width: 100%;
		border-collapse: collapse;
		font-variant-numeric: tabular-nums;
	}

	caption {
		padding-bottom: var(--space-1);
		color: var(--text-muted);
		font-size: var(--text-2);
		font-weight: 600;
		text-align: left;
	}

	th,
	td {
		padding: var(--space-1) var(--space-2);
		border-bottom: 1px solid var(--border);
		font-weight: 400;
		text-align: right;
	}

	/* A name wraps, at word boundaries first, and only a very long word breaks. */
	thead th {
		font-size: var(--text-2);
		font-weight: 600;
		overflow-wrap: anywhere;
		vertical-align: bottom;
	}

	/* The row labels keep their width, or long names squeeze them to a letter a line. */
	tbody th {
		color: var(--text-muted);
		text-align: left;
		white-space: nowrap;
	}

	.total th,
	.total td {
		border-bottom: 0;
		color: var(--text);
		font-family: var(--font-display);
		font-size: var(--text-4);
		font-weight: 700;
	}

	.uncounted {
		display: flex;
		flex-direction: column;
		margin: 0;
		padding: var(--space-2);
		border-radius: var(--radius-sm);
		background: var(--surface-alt);
	}

	.line {
		display: flex;
		justify-content: space-between;
	}

	.hint {
		color: var(--text-muted);
		font-size: var(--text-1);
	}

	.actions {
		display: flex;
		flex-wrap: wrap;
		gap: var(--space-2);
	}

	.actions button {
		flex: 1;
		min-width: 120px;
		min-height: 44px;
		padding: var(--space-2) var(--space-3);
		border: 1px solid var(--border-strong);
		border-radius: var(--radius-sm);
		font-weight: 600;
	}

	.actions button:not(.primary) {
		background: var(--surface);
	}
</style>
