<script>
	import { difficultyHints, difficultyLabels, difficultyOrder, t } from '$lib/i18n/vi.js';
	import { Difficulty } from '$lib/proto/oanquan/v1/game_pb.js';

	/** @type {Record<number, string>} */
	const TESTIDS = {
		[Difficulty.EASY]: 'difficulty-easy',
		[Difficulty.MEDIUM]: 'difficulty-medium',
		[Difficulty.HARD]: 'difficulty-hard'
	};

	/** @type {{ value: number, onselect?: (difficulty: number) => void }} */
	let { value = $bindable(), onselect } = $props();
</script>

<!--
	Real radio inputs rather than buttons wearing role="radio". Arrow-key
	movement, the single tab stop and the grouping all come from the platform,
	which is a lot of behaviour to reimplement and get subtly wrong.
-->
<fieldset class="picker">
	<legend>{t.difficultyLabel}</legend>
	<div class="options">
		{#each difficultyOrder as difficulty (difficulty)}
			<label class="option" class:selected={value === difficulty} data-testid={TESTIDS[difficulty]}>
				<input
					type="radio"
					name="difficulty"
					class="sr-only"
					checked={value === difficulty}
					onchange={() => {
						value = difficulty;
						onselect?.(difficulty);
					}}
				/>
				<span class="name">{difficultyLabels[difficulty]}</span>
				<span class="best">{difficultyHints[difficulty]}</span>
			</label>
		{/each}
	</div>
</fieldset>

<style>
	.picker {
		border: 0;
		margin: 0;
		padding: 0;
	}

	legend {
		padding: 0 0 var(--space-2);
		font-weight: 600;
		font-size: var(--text-2);
	}

	/* auto-fit rather than three fixed columns, so they stack on a very narrow
	   screen instead of wrapping inside each option. */
	.options {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(96px, 1fr));
		gap: var(--space-2);
	}

	.option {
		display: flex;
		flex-direction: column;
		gap: 2px;
		min-height: 44px;
		padding: var(--space-3) var(--space-2);
		border: 1px solid var(--border-strong);
		border-radius: var(--radius-sm);
		background: var(--surface);
		cursor: pointer;
		text-align: center;
	}

	.option.selected {
		border-color: var(--accent);
		background: var(--accent-soft);
	}

	/* The input is visually hidden, so its focus ring has to land on the label
	   the player can actually see. */
	.option:focus-within {
		outline: 2px solid var(--accent);
		outline-offset: 1px;
	}

	.name {
		font-weight: 600;
	}

	.best {
		color: var(--text-muted);
		font-size: var(--text-1);
	}
</style>
