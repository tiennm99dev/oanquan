<script>
	import SoloGame from '$lib/components/SoloGame.svelte';
	import { t } from '$lib/i18n/vi.js';
	import { GameMode } from '$lib/proto/oanquan/v1/game_pb.js';
	import { startLocalGame } from '$lib/ws/messages.js';
</script>

<svelte:head>
	<title>{t.titleLocal}</title>
</svelte:head>

<h1 class="sr-only">{t.modeLocal}</h1>

<SoloGame mode={GameMode.LOCAL} choice={() => 0} start={() => startLocalGame()}>
	{#snippet setup(begin, busy)}
		<section class="setup">
			<h2>{t.modeLocal}</h2>
			<p>{t.localIntro}</p>
			<button
				type="button"
				class="primary"
				data-testid="start-local"
				disabled={busy}
				onclick={begin}
			>
				{t.startLocal}
			</button>
			<a class="back" href="/">{t.back}</a>
		</section>
	{/snippet}
</SoloGame>

<style>
	.setup {
		display: flex;
		flex-direction: column;
		gap: var(--space-4);
		width: 100%;
		max-width: 480px;
		margin-inline: auto;
		padding-block: var(--space-4);
	}

	h2 {
		margin: 0;
		font-size: var(--text-5);
	}

	p {
		margin: 0;
		color: var(--text-muted);
	}

	.primary {
		min-height: 48px;
		padding: var(--space-3);
		border: 0;
		border-radius: var(--radius-sm);
		font-weight: 600;
	}

	.back {
		align-self: flex-start;
		color: var(--text-muted);
		font-size: var(--text-2);
	}
</style>
