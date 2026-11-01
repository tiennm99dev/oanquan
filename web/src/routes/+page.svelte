<script>
	import ChalkLines from '$lib/components/ChalkLines.svelte';
	import NicknameInput from '$lib/components/NicknameInput.svelte';
	import { layoutPebbles } from '$lib/game/pebbles.js';
	import { t } from '$lib/i18n/vi.js';

	const modes = [
		{ href: '/bot', testid: 'mode-bot', title: t.modeBot, hint: t.modeBotHint, stones: [0] },
		{ href: '/online', testid: 'mode-online', title: t.modeOnline, hint: t.modeOnlineHint, stones: [2, 3] },
		{ href: '/local', testid: 'mode-local', title: t.modeLocal, hint: t.modeLocalHint, stones: [1, 4] }
	];

	// The opening position, as a picture of the game rather than a logo for it.
	const squares = Array.from({ length: 10 }, (_, i) => ({
		column: (i % 5) + 2,
		row: i < 5 ? 1 : 2,
		stones: layoutPebbles(i + 1, 5)
	}));
</script>

<svelte:head>
	<title>{t.titleHome}</title>
</svelte:head>

<section class="home">
	<div class="hero" aria-hidden="true">
		<ChalkLines />
		<div class="grid">
			<span class="cap" style:grid-column="1"><span class="quan-stone"></span></span>
			{#each squares as square, i (i)}
				<span class="cell" style:grid-column={square.column} style:grid-row={square.row}>
					{#each square.stones as p, n (n)}
						<span
							class="pebble t{p.tone}"
							style:left="{p.x}%"
							style:top="{p.y}%"
							style:--turn="{p.turn}deg"
						></span>
					{/each}
				</span>
			{/each}
			<span class="cap" style:grid-column="7"><span class="quan-stone"></span></span>
		</div>
	</div>

	<h1>{t.tagline}</h1>

	<NicknameInput />

	<nav class="modes" aria-label={t.chooseMode}>
		{#each modes as mode (mode.testid)}
			<a class="mode" href={mode.href} data-testid={mode.testid}>
				<span class="glyph" aria-hidden="true">
					{#each mode.stones as tone (tone)}
						<span class="pebble t{tone}"></span>
					{/each}
				</span>
				<span class="words">
					<strong>{mode.title}</strong>
					<span>{mode.hint}</span>
				</span>
			</a>
		{/each}
	</nav>

	<p class="how">{t.howToPlay}</p>
	<a class="rules-link" href="/rules">{t.rulesLink}</a>
</section>

<style>
	.home {
		display: flex;
		flex-direction: column;
		gap: var(--space-3);
		padding-block: var(--space-3);
	}

	.hero {
		position: relative;
		container-type: inline-size;
		width: 100%;
		aspect-ratio: 700 / 280;
		border-radius: 26px 22px 28px 20px / 22px 28px 20px 26px;
		background:
			radial-gradient(ellipse at 28% 18%, var(--earth-1), transparent 65%),
			radial-gradient(ellipse at 78% 88%, var(--earth-3), transparent 70%),
			var(--earth-2);
		box-shadow:
			inset 0 0 26px rgb(20 10 2 / 60%),
			var(--shadow);
		--pebble-size: min(3.9cqw, 18px);
		--quan-size: min(11cqw, 56px);
	}

	.grid {
		position: absolute;
		inset: 3%;
		display: grid;
		grid-template-columns: repeat(7, minmax(0, 1fr));
		grid-template-rows: repeat(2, minmax(0, 1fr));
	}

	.cell {
		position: relative;
		margin: 8%;
	}

	.cell .pebble {
		position: absolute;
		transform: translate(-50%, -50%) rotate(var(--turn));
	}

	.cap {
		display: grid;
		grid-row: 1 / span 2;
		place-items: center;
	}

	h1 {
		margin: 0;
		font-size: var(--text-4);
	}

	.how {
		margin: 0;
		color: var(--text-muted);
	}

	.modes {
		display: flex;
		flex-direction: column;
		gap: var(--space-2);
	}

	.mode {
		display: flex;
		align-items: center;
		gap: var(--space-2);
		min-height: 60px;
		padding: var(--space-1) var(--space-3);
		border: 2px solid var(--border-strong);
		border-radius: 18px 14px 20px 12px / 14px 20px 12px 18px;
		background: var(--surface);
		color: inherit;
		text-decoration: none;
		transition:
			transform 120ms ease-out,
			background-color 120ms ease-out;
	}

	.mode:hover {
		background: var(--accent-soft);
		transform: translateY(-1px);
	}

	.glyph {
		display: flex;
		align-items: center;
		justify-content: center;
		flex: none;
		gap: 3px;
		width: 44px;
		--pebble-size: 19px;
	}

	.words {
		display: flex;
		flex-direction: column;
	}

	.words strong {
		font-family: var(--font-display);
		font-size: var(--text-4);
	}

	.words span {
		color: var(--text-muted);
		font-size: var(--text-2);
	}

	.rules-link {
		align-self: center;
	}
</style>
