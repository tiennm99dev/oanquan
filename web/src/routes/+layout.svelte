<script>
	import '../app.css';
	import { afterNavigate } from '$app/navigation';
	import { page } from '$app/state';
	import ThemeToggle from '$lib/components/ThemeToggle.svelte';
	import { t } from '$lib/i18n/vi.js';

	let { children } = $props();

	// A game needs the width where the screen has it. Every other screen is one
	// column of reading, which is what the narrower shell is for.
	const wide = $derived(['/online', '/bot', '/local'].includes(page.route.id ?? ''));

	/** @type {HTMLElement | undefined} */
	let main = $state();

	// `main` is the scroller and it outlives every route, while the router only
	// resets the window's scroll. Going back restores a position, so it is left alone,
	// and so is a link to a heading.
	afterNavigate(({ type, to }) => {
		if (type === 'popstate' || to?.url.hash) return;
		if (main) main.scrollTop = 0;
	});
</script>

<div class="shell" class:wide>
	<a class="skip" href="#main">{t.skipToContent}</a>

	<header>
		<a class="brand" href="/">
			<span class="mark" aria-hidden="true">
				<span class="quan-stone"></span>
				<span class="pebble t1"></span>
				<span class="pebble t3"></span>
			</span>
			{t.appName}
		</a>
		<ThemeToggle />
	</header>

	<main id="main" bind:this={main}>
		{@render children()}
	</main>
</div>

<style>
	/*
	 * A definite height, not a minimum, so `main` scrolls inside it and the page
	 * itself never does. That keeps the viewport-sized board in place on a phone.
	 */
	.shell {
		display: flex;
		flex-direction: column;
		height: 100vh;
		height: 100dvh;
		max-width: 560px;
		margin: 0 auto;
	}

	.shell.wide {
		max-width: 1180px;
	}

	/* viewport-fit=cover is opted into for the notch, which means the gutters
	   have to clear it themselves. */
	header {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 12px;
		padding-block: var(--space-1);
		padding-left: max(8px, env(safe-area-inset-left));
		padding-right: max(8px, env(safe-area-inset-right));
		border-bottom: 3px double var(--border-strong);
	}

	.brand {
		display: inline-flex;
		align-items: center;
		gap: var(--space-2);
		color: inherit;
		font-family: var(--font-display);
		font-size: var(--text-5);
		font-weight: 700;
		text-decoration: none;
	}

	.mark {
		position: relative;
		display: block;
		width: 36px;
		height: 30px;
		--quan-size: 26px;
		--pebble-size: 11px;
	}

	.mark > * {
		position: absolute;
	}

	.mark .quan-stone {
		left: 0;
		top: 3px;
	}

	.mark .t1 {
		right: 1px;
		top: 2px;
	}

	.mark .t3 {
		right: 2px;
		bottom: 2px;
	}

	/*
	 * The last resort, and only that: whatever does not fit a short screen
	 * scrolls here, so nothing is ever clipped out of reach. The gutters are
	 * narrow so that seven columns still give 46px a cell at 360px wide.
	 */
	main {
		display: flex;
		flex-direction: column;
		flex: 1;
		min-height: 0;
		overflow-x: hidden;
		overflow-y: auto;
		padding-left: max(8px, env(safe-area-inset-left));
		padding-right: max(8px, env(safe-area-inset-right));
	}
</style>
