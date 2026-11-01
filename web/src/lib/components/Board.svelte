<script>
	import ChalkLines from '$lib/components/ChalkLines.svelte';
	import Square from '$lib/components/Square.svelte';
	import { cells, isRotated } from '$lib/game/board-view.js';
	import { quanIndex } from '$lib/game/replay.js';
	import { t } from '$lib/i18n/vi.js';
	import { Seat, StepKind } from '$lib/proto/oanquan/v1/game_pb.js';
	import { game } from '$lib/stores/game.svelte.js';

	/**
	 * The board: every square, by true index, in the cell the view maps it to.
	 * It reads the position straight from the store, and the only squares it
	 * enables are the ones the store lists.
	 * @type {{ chosen?: number | null, online?: boolean, onchoose?: (square: number) => void }}
	 */
	let { chosen = null, online = true, onchoose } = $props();

	const board = $derived(game.state.board);
	const layout = $derived(cells(isRotated(game.state.yourSeat)));
	const enabled = $derived(online ? game.enabledSquares : []);

	const cue = $derived(game.player.cue);
	const landing = $derived(
		cue && cue.kind === StepKind.DROP ? { square: cue.square, ms: cue.durationMs } : null
	);

	/** @param {number | undefined} seat */
	function seatName(seat) {
		return seat === Seat.A ? 'a' : seat === Seat.B ? 'b' : '';
	}
</script>

{#if board}
	<div
		class="board"
		role="group"
		aria-label={t.boardLabel}
		data-testid="board"
		data-animating={game.animating}
		data-turn-seq={game.state.turnSeq}
		data-to-move={seatName(board.toMove)}
		data-last-auto={game.state.lastAuto}
	>
		<ChalkLines />
		<div class="grid">
			{#each layout as cell (cell.square)}
				{@const isQuanSquare = cell.row === 'cap'}
				<Square
					square={cell.square}
					count={board.small[cell.square]}
					{isQuanSquare}
					hasQuan={isQuanSquare && board.hasQuan[quanIndex(cell.square)]}
					legal={enabled.includes(cell.square)}
					chosen={chosen === cell.square}
					lifted={game.state.lastLift === cell.square}
					captured={game.state.lastCaptures.includes(cell.square)}
					landingMs={landing?.square === cell.square ? landing.ms : 0}
					style="grid-column: {cell.column + 1}; grid-row: {isQuanSquare
						? '1 / span 2'
						: cell.row === 'top'
							? 1
							: 2};"
					{onchoose}
				/>
			{/each}
		</div>
	</div>
{/if}

<style>
	/*
	 * Packed earth, swept but never smooth: two scales of noise over a warm
	 * gradient. The noise is an inline SVG so there is no image to fetch. The
	 * outline is not a rectangle, because nobody chalks a game onto a rectangle
	 * of ground.
	 */
	.board {
		position: relative;
		container-type: inline-size;
		width: 100%;
		aspect-ratio: 700 / 280;
		border-radius: 26px 22px 28px 20px / 22px 28px 20px 26px;
		background-color: var(--earth-2);
		background-image:
			url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='240' height='240'%3E%3Cfilter id='n'%3E%3CfeTurbulence type='fractalNoise' baseFrequency='.8' numOctaves='3'/%3E%3CfeColorMatrix values='0 0 0 0 .12 0 0 0 0 .07 0 0 0 0 .03 0 0 0 .75 -.12'/%3E%3C/filter%3E%3Crect width='240' height='240' filter='url(%23n)'/%3E%3C/svg%3E"),
			radial-gradient(ellipse at 28% 18%, var(--earth-1), transparent 65%),
			radial-gradient(ellipse at 78% 88%, var(--earth-3), transparent 70%);
		box-shadow:
			inset 0 0 26px rgb(20 10 2 / 60%),
			var(--shadow);
		--pebble-size: min(3.9cqw, 22px);
		--quan-size: min(11cqw, 66px);
	}

	.grid {
		position: absolute;
		inset: 3%;
		display: grid;
		grid-template-columns: repeat(7, minmax(0, 1fr));
		grid-template-rows: repeat(2, minmax(0, 1fr));
	}
</style>
