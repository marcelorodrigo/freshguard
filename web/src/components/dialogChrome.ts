/*
  The two dialog wrappers paint one shell, so its placement lives here rather
  than in either of them. That placement is ours to declare: a popover's
  user-agent style centres it with `inset: 0; margin: auto`, and Tailwind's
  preflight resets every margin to zero. See ADR 0006.
*/
export const dialogBackdrop = 'fixed inset-0 z-50 bg-overlay';

export const dialogPanel =
  'fixed inset-0 z-50 m-auto flex h-fit max-h-[calc(100dvh-2rem)] w-[calc(100vw-2rem)] flex-col overflow-hidden rounded-2xl bg-surface-raised p-0 text-ink shadow-2xl outline-none';

/* Motion is opt-in, so the reduced-motion path is the one with no transition at all. */
export const dialogPanelMotion =
  'motion-safe:transition-[opacity,scale] motion-safe:duration-200 motion-safe:ease-out motion-safe:data-starting-style:scale-95 motion-safe:data-starting-style:opacity-0 motion-safe:data-ending-style:scale-95 motion-safe:data-ending-style:opacity-0';

export const dialogBackdropMotion =
  'motion-safe:transition-opacity motion-safe:duration-200 motion-safe:data-starting-style:opacity-0 motion-safe:data-ending-style:opacity-0';
