/**
 * Motion that honours the reduced-motion setting.
 *
 * The CSS escape hatch in app.css cannot reach script: an explicit `behavior`
 * passed to scrollTo beats any `scroll-behavior` rule, and the sowing replay is
 * a timeline rather than a transition, so both ask here first.
 */

/** @returns {boolean} */
export function prefersReducedMotion() {
	return typeof matchMedia === 'function' && matchMedia('(prefers-reduced-motion: reduce)').matches;
}

/** @returns {ScrollBehavior} */
export function scrollBehavior() {
	return prefersReducedMotion() ? 'auto' : 'smooth';
}
