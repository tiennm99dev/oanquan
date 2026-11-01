<script>
	import DifficultyPicker from '$lib/components/DifficultyPicker.svelte';
	import NicknameInput from '$lib/components/NicknameInput.svelte';
	import SoloGame from '$lib/components/SoloGame.svelte';
	import { t } from '$lib/i18n/vi.js';
	import { Difficulty, GameMode } from '$lib/proto/oanquan/v1/game_pb.js';
	import { settings } from '$lib/stores/settings.svelte.js';
	import { startBotGame } from '$lib/ws/messages.js';

	// Resumes the level last played rather than always opening on Vừa, so choosing
	// a difficulty is not a step repeated every visit.
	let difficulty = $state(settings.state.lastDifficulty ?? Difficulty.MEDIUM);
</script>

<svelte:head>
	<title>{t.titleBot}</title>
</svelte:head>

<h1 class="sr-only">{t.modeBot}</h1>

<SoloGame mode={GameMode.BOT} choice={() => difficulty} start={startBotGame}>
	{#snippet setup(begin, busy)}
		<section class="setup">
			<h2>{t.modeBot}</h2>
			<p>{t.botIntro}</p>
			<NicknameInput />
			<DifficultyPicker bind:value={difficulty} onselect={(d) => settings.setLastDifficulty(d)} />
			<button type="button" class="primary" data-testid="start-bot" disabled={busy} onclick={begin}>
				{t.startBot}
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
