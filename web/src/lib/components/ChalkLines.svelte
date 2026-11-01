<script>
	/**
	 * The board as children draw it: a rectangle of ten squares with a bulging
	 * half-moon at each end, in chalk on the ground. Each line is drawn twice,
	 * slightly apart, the way a hand goes back over a chalk line, and a filter
	 * roughens the edge and breaks up the stroke. Purely a picture; the squares
	 * themselves are real buttons laid over it.
	 *
	 * The viewBox has the board's own proportions: seven columns of 100, and the
	 * board's CSS aspect ratio matches, so nothing is stretched.
	 */
	const id = `chalk-${Math.random().toString(36).slice(2, 8)}`;
</script>

<svg class="chalk" viewBox="0 0 700 280" preserveAspectRatio="none" aria-hidden="true">
	<defs>
		<filter {id} x="-2%" y="-4%" width="104%" height="108%">
			<feTurbulence type="fractalNoise" baseFrequency="0.035" numOctaves="2" seed="4" result="wobble" />
			<feDisplacementMap in="SourceGraphic" in2="wobble" scale="4" result="drawn" />
			<feTurbulence type="fractalNoise" baseFrequency="0.85" numOctaves="2" seed="11" result="grain" />
			<feColorMatrix
				in="grain"
				type="matrix"
				values="0 0 0 0 0  0 0 0 0 0  0 0 0 0 0  0 0 0 -2 1.7"
				result="dust"
			/>
			<feComposite in="drawn" in2="dust" operator="in" />
		</filter>
	</defs>

	<g filter="url(#{id})" fill="none" stroke-linecap="round" stroke-linejoin="round">
		<g class="pass-one">
			<path d="M100 9 C 240 5, 460 13, 600 8" />
			<path d="M99 271 C 250 275, 450 267, 601 272" />
			<path d="M100 9 C 34 18, 8 78, 7 140 C 7 203, 36 262, 99 271" />
			<path d="M600 8 C 667 18, 693 80, 693 140 C 693 201, 665 263, 601 272" />
			<path d="M100 8 C 103 90, 97 190, 100 272" />
			<path d="M200 7 C 197 95, 203 185, 200 273" />
			<path d="M300 8 C 303 90, 298 195, 301 272" />
			<path d="M400 8 C 398 92, 402 188, 399 272" />
			<path d="M500 8 C 503 88, 497 190, 500 272" />
			<path d="M600 8 C 597 92, 603 192, 601 272" />
			<path d="M100 140 C 250 136, 455 144, 600 139" />
		</g>
		<g class="pass-two">
			<path d="M102 12 C 250 9, 450 9, 598 11" />
			<path d="M101 268 C 240 271, 460 271, 598 269" />
			<path d="M98 13 C 40 26, 13 82, 12 141 C 12 198, 42 256, 97 267" />
			<path d="M602 12 C 660 26, 688 84, 688 139 C 688 196, 660 256, 603 268" />
			<path d="M204 10 C 202 100, 206 190, 203 270" />
			<path d="M402 11 C 404 96, 398 186, 402 270" />
			<path d="M104 142 C 240 145, 460 136, 596 142" />
		</g>
	</g>
</svg>

<style>
	.chalk {
		position: absolute;
		inset: 0;
		width: 100%;
		height: 100%;
		pointer-events: none;
	}

	.pass-one {
		stroke: var(--chalk);
		stroke-width: 4.4;
		opacity: 0.92;
	}

	.pass-two {
		stroke: var(--chalk);
		stroke-width: 2.6;
		opacity: 0.45;
	}
</style>
