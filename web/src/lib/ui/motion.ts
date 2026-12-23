import { cubicOut } from 'svelte/easing';
import { prefersReducedMotion } from 'svelte/motion';

// Motion explains a change (where a row went, what unfolded); it never decorates and never delays
// input. Svelte transitions do not see the reduced-motion rule in app.css, so they ask here.
const QUICK = 160;

/** Options for `transition:slide`, `animate:flip` and the like. */
export function motion() {
  return { duration: prefersReducedMotion.current ? 0 : QUICK, easing: cubicOut };
}

/** A new page settles in with a short fade, so a navigation reads as a change of place. */
export function enter(el: HTMLElement | undefined) {
  if (!el || prefersReducedMotion.current) return;
  el.animate(
    [
      { opacity: 0.4, transform: 'translateY(4px)' },
      { opacity: 1, transform: 'none' },
    ],
    { duration: QUICK, easing: 'ease-out' },
  );
}
