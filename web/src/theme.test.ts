import { afterEach, describe, expect, it, vi } from 'vitest';

import {
  applyTheme,
  initialTheme,
  installTheme,
  resolveDark,
  setTheme,
  storedTheme,
  THEME_EVENT,
  THEME_STORAGE_KEY,
  type Theme,
} from './theme';

afterEach(() => {
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
  // Storage is the only thing the module still shares between tests; the live
  // preference lives in `installTheme`'s closure and dies with its disposer.
  setTheme('system');
  localStorage.clear();
  document.documentElement.classList.remove('dark');
});

describe('storedTheme', () => {
  it.each([
    ['dark', 'dark'],
    ['light', 'light'],
    ['system', 'system'],
    ['fr', null],
    ['', null],
  ])('reads %s as %s', (stored, expected) => {
    if (stored !== '') {
      localStorage.setItem(THEME_STORAGE_KEY, stored);
    }

    expect(storedTheme()).toBe(expected);
  });

  it('answers null when storage throws', () => {
    vi.spyOn(Storage.prototype, 'getItem').mockImplementation(() => {
      throw new Error('blocked');
    });

    expect(storedTheme()).toBeNull();
  });

  it('answers null when the storage getter itself throws', () => {
    // A blocked-third-party-cookies browser throws on the accessor, before any
    // `typeof` guard could run; `storedTheme()` is called during startup.
    const original = Object.getOwnPropertyDescriptor(window, 'localStorage');
    Object.defineProperty(window, 'localStorage', {
      configurable: true,
      get() {
        throw new Error('SecurityError');
      },
    });

    try {
      expect(storedTheme()).toBeNull();
    } finally {
      if (original !== undefined) {
        Object.defineProperty(window, 'localStorage', original);
      }
    }
  });
});

describe('initialTheme', () => {
  it('defaults to system with nothing stored', () => {
    expect(initialTheme()).toBe('system');
  });

  it('prefers what a previous visit stored', () => {
    localStorage.setItem(THEME_STORAGE_KEY, 'dark');

    expect(initialTheme()).toBe('dark');
  });
});

describe('resolveDark', () => {
  it.each<[Theme, boolean, boolean]>([
    ['system', true, true],
    ['system', false, false],
    ['light', true, false],
    ['light', false, false],
    ['dark', true, true],
    ['dark', false, true],
  ])('resolves %s with the device answering %s to %s', (theme, prefersDark, dark) => {
    expect(resolveDark(theme, prefersDark)).toBe(dark);
  });
});

describe('applyTheme', () => {
  it('toggles the root class and nothing else', () => {
    applyTheme('dark');
    expect(document.documentElement.classList.contains('dark')).toBe(true);

    applyTheme('light');
    expect(document.documentElement.classList.contains('dark')).toBe(false);

    applyTheme('system');
    expect(document.documentElement.classList.contains('dark')).toBe(false);
  });
});

describe('setTheme', () => {
  it('applies the theme and remembers it', () => {
    setTheme('dark');

    expect(localStorage.getItem(THEME_STORAGE_KEY)).toBe('dark');
    expect(document.documentElement.classList.contains('dark')).toBe(true);
  });

  it('still applies the theme when storage refuses to remember it', () => {
    vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => {
      throw new Error('blocked');
    });

    setTheme('dark');

    expect(document.documentElement.classList.contains('dark')).toBe(true);
  });
});

/** A `MediaQueryList` double: jsdom's answers never change, and this one has to. */
function fakeDarkQuery(matches: boolean) {
  const listeners = new Set<() => void>();
  const query = {
    matches,
    media: '(prefers-color-scheme: dark)',
    onchange: null,
    addEventListener: (_type: string, listener: () => void) => listeners.add(listener),
    removeEventListener: (_type: string, listener: () => void) => listeners.delete(listener),
    addListener: (listener: () => void) => listeners.add(listener),
    removeListener: (listener: () => void) => listeners.delete(listener),
    dispatchEvent: () => true,
  };

  // jsdom ships no `matchMedia`; this double is the device's answer.
  vi.stubGlobal('matchMedia', () => query as unknown as MediaQueryList);

  return {
    query,
    /** Simulates the device flipping scheme. */
    flip: (dark: boolean) => {
      query.matches = dark;
      for (const listener of [...listeners]) {
        listener();
      }
    },
    listenerCount: () => listeners.size,
  };
}

describe('installTheme', () => {
  it('paints the starting preference', () => {
    fakeDarkQuery(true);

    const dispose = installTheme();

    expect(document.documentElement.classList.contains('dark')).toBe(true);
    dispose();
  });

  it('follows the device while the preference is system', () => {
    const device = fakeDarkQuery(false);
    const dispose = installTheme();
    expect(document.documentElement.classList.contains('dark')).toBe(false);

    device.flip(true);
    expect(document.documentElement.classList.contains('dark')).toBe(true);

    device.flip(false);
    expect(document.documentElement.classList.contains('dark')).toBe(false);

    dispose();
  });

  it('keeps an explicit preference when the device flips', () => {
    const device = fakeDarkQuery(false);
    setTheme('dark');

    const dispose = installTheme();
    device.flip(false);
    expect(document.documentElement.classList.contains('dark')).toBe(true);

    dispose();
  });

  it('keeps a choice made while storage refuses to remember it', () => {
    const device = fakeDarkQuery(false);
    vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => {
      throw new Error('blocked');
    });

    const dispose = installTheme();
    setTheme('dark');

    device.flip(true);
    expect(document.documentElement.classList.contains('dark')).toBe(true);

    device.flip(false);
    expect(document.documentElement.classList.contains('dark')).toBe(true);

    dispose();
  });

  it('stops following the device once disposed', () => {
    const device = fakeDarkQuery(false);
    const dispose = installTheme();

    dispose();
    device.flip(true);

    expect(document.documentElement.classList.contains('dark')).toBe(false);
    expect(device.listenerCount()).toBe(0);
  });

  /** Another tab writing the preference: `storage` fires only in this one. */
  function otherTabStored(value: string): void {
    localStorage.setItem(THEME_STORAGE_KEY, value);
    window.dispatchEvent(new StorageEvent('storage', { key: THEME_STORAGE_KEY }));
  }

  describe('across tabs', () => {
    it('paints a preference another tab stored', () => {
      fakeDarkQuery(false);
      const dispose = installTheme();

      otherTabStored('dark');

      expect(document.documentElement.classList.contains('dark')).toBe(true);
      dispose();
    });

    it('broadcasts so every mounted switch follows, not just the root element', () => {
      fakeDarkQuery(false);
      const heard: Theme[] = [];
      const listener = (event: Event): void => {
        heard.push((event as CustomEvent<Theme>).detail);
      };
      document.addEventListener(THEME_EVENT, listener);
      const dispose = installTheme();

      otherTabStored('light');

      expect(heard).toEqual(['light']);
      document.removeEventListener(THEME_EVENT, listener);
      dispose();
    });

    it('falls back to system when the stored value is not a preference', () => {
      fakeDarkQuery(true);
      setTheme('light');
      const dispose = installTheme();

      otherTabStored('fr');

      expect(document.documentElement.classList.contains('dark')).toBe(true);
      dispose();
    });

    it('ignores a storage event for another key', () => {
      fakeDarkQuery(false);
      const dispose = installTheme();

      localStorage.setItem('freshguard.locale', 'pt-BR');
      window.dispatchEvent(new StorageEvent('storage', { key: 'freshguard.locale' }));

      expect(document.documentElement.classList.contains('dark')).toBe(false);
      dispose();
    });

    it('stops following other tabs once disposed', () => {
      fakeDarkQuery(false);
      const dispose = installTheme();

      dispose();
      otherTabStored('dark');

      expect(document.documentElement.classList.contains('dark')).toBe(false);
    });
  });
});
