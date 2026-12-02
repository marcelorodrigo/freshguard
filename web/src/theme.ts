/** The three preferences a browser can hold, in the order the control shows them. */
export const THEMES = ['system', 'light', 'dark'] as const;

/** A stored preference: follow the device, or pin one scheme. */
export type Theme = (typeof THEMES)[number];

/**
 * Where the preference lives. `web/index.html` repeats this string, because the
 * pre-paint script cannot import a module; `themeDocument.test.ts` is what keeps
 * the two copies agreeing.
 */
export const THEME_STORAGE_KEY = 'freshguard.theme';

const DARK_QUERY = '(prefers-color-scheme: dark)';

/** Reads the preference a previous visit stored, when storage is available. */
export function storedTheme(): Theme | null {
  try {
    // Inside the `try` on purpose: a browser that blocks storage can throw on
    // the `localStorage` getter itself, before a `typeof` guard could run, and
    // this reads during startup.
    if (typeof localStorage === 'undefined') {
      return null;
    }

    const value = localStorage.getItem(THEME_STORAGE_KEY);
    return THEMES.includes(value as Theme) ? (value as Theme) : null;
  } catch {
    // Private modes can block storage; the device preference still works.
    return null;
  }
}

/** The preference to start from: the stored one, `system` on a first visit. */
export function initialTheme(): Theme {
  return storedTheme() ?? 'system';
}

/**
 * The preference the page is painted with: the stored one where storage works,
 * and the in-page choice where it does not. The media listener needs it,
 * because storage cannot be relied on to give a pinned choice back.
 */
let applied: Theme = 'system';

/** Whether the device asks for a dark scheme; false where there is no browser. */
export function systemPrefersDark(): boolean {
  const query = darkQuery();

  return query !== null && query.matches;
}

/**
 * The one guarded `matchMedia` read: both the boolean and the subscription come
 * through here, so nothing else has to know whether a browser is present.
 */
function darkQuery(): MediaQueryList | null {
  if (typeof window === 'undefined' || typeof window.matchMedia !== 'function') {
    return null;
  }

  return window.matchMedia(DARK_QUERY);
}

/** Turns a preference plus the device's answer into "dark or not". */
export function resolveDark(theme: Theme, prefersDark: boolean): boolean {
  if (theme === 'system') {
    return prefersDark;
  }

  return theme === 'dark';
}

/** Paints the resolved scheme onto the root element; nothing else is touched. */
export function applyTheme(theme: Theme): void {
  if (typeof document === 'undefined') {
    return;
  }

  document.documentElement.classList.toggle('dark', resolveDark(theme, systemPrefersDark()));
}

/** Applies a preference and remembers it, as far as the browser allows. */
export function setTheme(theme: Theme): void {
  applied = theme;
  applyTheme(theme);

  try {
    localStorage.setItem(THEME_STORAGE_KEY, theme);
  } catch {
    // The switch still works for this page; persistence is best effort.
  }
}

/**
 * Paints the starting preference and keeps a `system` one live: the media query
 * is subscribed in this closure, and the returned disposer is how a caller —
 * or a test — proves the subscription is gone.
 */
export function installTheme(): () => void {
  applied = initialTheme();
  applyTheme(applied);

  const query = darkQuery();
  if (query === null) {
    return () => {};
  }

  // The preference — not the resolved scheme — is what the listener keeps, so a
  // device flip re-resolves `system` live while an explicit choice survives a
  // browser that refuses to persist it.
  const onChange = (): void => {
    applyTheme(applied);
  };

  query.addEventListener('change', onChange);

  return () => {
    query.removeEventListener('change', onChange);
  };
}
