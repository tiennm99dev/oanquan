<script>
	import { rulesSections, t } from '$lib/i18n/vi.js';
</script>

<svelte:head>
	<title>{t.titleRules}</title>
</svelte:head>

<section class="rules">
	<h1>{t.rulesLink}</h1>
	<p class="intro">{t.rulesIntro}</p>

	<nav class="toc" aria-label={t.rulesLink}>
		{#each rulesSections as section (section.id)}
			<a href="#{section.id}">{section.title}</a>
		{/each}
	</nav>

	{#each rulesSections as section (section.id)}
		<section id={section.id}>
			<h2>{section.title}</h2>
			{#each section.paragraphs as paragraph, i (i)}
				<p>{paragraph}</p>
			{/each}
		</section>
	{/each}

	<a class="back" href="/">{t.back}</a>
</section>

<style>
	.rules {
		display: flex;
		flex-direction: column;
		gap: var(--space-4);
		padding-block: var(--space-4);
	}

	h1 {
		margin: 0;
		font-size: var(--text-6);
	}

	.intro {
		margin: 0;
		color: var(--text-muted);
	}

	.toc {
		display: flex;
		flex-wrap: wrap;
		gap: var(--space-2);
	}

	.toc a {
		padding: var(--space-1) var(--space-3);
		border: 1px solid var(--border-strong);
		border-radius: var(--radius-pill);
		background: var(--surface);
		color: inherit;
		font-size: var(--text-2);
		text-decoration: none;
	}

	.rules section {
		scroll-margin-top: var(--space-4);
	}

	h2 {
		margin: 0 0 var(--space-2);
		font-size: var(--text-5);
	}

	.rules section p {
		margin: 0 0 var(--space-2);
	}

	.back {
		align-self: flex-start;
		color: var(--text-muted);
		font-size: var(--text-2);
	}
</style>
