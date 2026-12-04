import { describe, expect, it } from 'vitest';

import {
  contrastRatio,
  CVD_TYPES,
  desaturate,
  hueDistance,
  oklabDistance,
  oklchOf,
  oklchToRgb,
  parseColour,
  parseTokens,
  relativeLuminance,
  simulateCvd,
  type Rgb,
} from './contrast';

/** A channel at an absolute tolerance: the sRGB conversion is not exact. */
const expectRgb = (rgb: Rgb, expected: readonly [number, number, number]): void => {
  rgb.forEach((channel, index) => expect(channel).toBeCloseTo(expected[index] ?? 0, 2));
};

describe('parseColour', () => {
  // Ottosson's published OKLCH values for the sRGB primaries.
  it.each<{ value: string; expected: readonly [number, number, number] }>([
    { value: 'oklch(100% 0 0)', expected: [1, 1, 1] },
    { value: 'oklch(0% 0 0)', expected: [0, 0, 0] },
    { value: 'oklch(62.796% 0.25768 29.234)', expected: [1, 0, 0] },
    { value: 'oklch(86.644% 0.29483 142.5)', expected: [0, 1, 0] },
    { value: 'oklch(45.201% 0.31321 264.05)', expected: [0, 0, 1] },
    { value: '#fff', expected: [1, 1, 1] },
    { value: '#000000', expected: [0, 0, 0] },
  ])('converts $value', ({ value, expected }) => {
    expectRgb(parseColour(value), expected);
  });

  it('reads a long hex literal', () => {
    expectRgb(parseColour('#336699'), [0x33 / 255, 0x66 / 255, 0x99 / 255]);
  });

  it('clamps an out-of-gamut colour instead of returning a channel above one', () => {
    // Chroma 0.4 at hue 140 is far outside sRGB; the green channel clips.
    expect(parseColour('oklch(80% 0.4 140)').every((channel) => channel >= 0 && channel <= 1)).toBe(true);
  });

  it.each(['rgb(1,2,3)', '#ffff', 'rebeccapurple', 'oklch(50%)'])('refuses %s', (value) => {
    expect(() => parseColour(value)).toThrow(/unsupported/);
  });

  it.each(['#0g0000', '#0g0', '#12345z'])('refuses the malformed hex %s', (value) => {
    // `parseInt` stops at the first non-hex digit, so a typo would otherwise
    // measure as black — and a contrast check against white would pass.
    expect(() => parseColour(value)).toThrow(/unsupported hex/);
  });

  it('refuses an alpha it cannot measure', () => {
    // `Rgb` has three channels; a translucent token measured as opaque reports
    // a ratio the screen never paints.
    expect(() => parseColour('oklch(0% 0 0 / 0)')).toThrow(/alpha/);
    expect(() => parseColour('oklch(50% 0.02 80 / 45%)')).toThrow(/alpha/);
  });
});

describe('contrastRatio', () => {
  it('measures the WCAG anchors', () => {
    expect(contrastRatio('#000', '#fff')).toBeCloseTo(21, 5);
    expect(contrastRatio('#fff', '#fff')).toBeCloseTo(1, 5);
  });

  it('is symmetric and indifferent to argument type', () => {
    const forward = contrastRatio('#123456', 'oklch(90% 0.02 80)');
    const backward = contrastRatio('oklch(90% 0.02 80)', '#123456');
    expect(forward).toBeCloseTo(backward, 10);
  });

  it('is the luminance formula, not the sRGB average', () => {
    // sRGB mid-grey is 0.5 encoded but 0.214 luminance: 3.95 against white, not
    // the 3.0 an average of the encoded channels would give.
    expect(contrastRatio('#808080', '#fff')).toBeCloseTo(3.95, 2);
    expect(relativeLuminance([0.5, 0.5, 0.5])).toBeCloseTo(0.214, 3);
  });
});

describe('simulateCvd', () => {
  it.each(CVD_TYPES)('leaves a grey untouched under %s — no cone response, no change', (type) => {
    expectRgb(simulateCvd('#808080', type), [0.5, 0.5, 0.5]);
  });

  it('collapses red and green onto one hue under red-green dichromacy', () => {
    // A protanope or deuteranope still separates red from green by lightness,
    // so distance is the wrong measure: what collapses is the hue itself, and
    // that is why hue alone may never carry meaning.
    const red = oklchToRgb(0.62796, 0.25768, 29.234);
    const green = oklchToRgb(0.86644, 0.29483, 142.5);
    expect(hueDistance(oklchOf(red).hue, oklchOf(green).hue)).toBeGreaterThan(100);
    for (const type of ['protanopia', 'deuteranopia'] as const) {
      const seen = hueDistance(oklchOf(simulateCvd(red, type)).hue, oklchOf(simulateCvd(green, type)).hue);
      expect(seen).toBeLessThan(25);
    }
  });

  it('keeps blue and yellow apart under red-green dichromacy', () => {
    const blue = parseColour('oklch(55% 0.16 250)');
    const yellow = parseColour('oklch(80% 0.16 90)');
    expect(
      oklabDistance(simulateCvd(blue, 'deuteranopia'), simulateCvd(yellow, 'deuteranopia')),
    ).toBeGreaterThan(0.2);
  });
});

describe('desaturate', () => {
  it('keeps luminance and drops hue', () => {
    const colour = parseColour('oklch(60% 0.15 30)');
    const grey = desaturate(colour);
    expect(grey[0]).toBeCloseTo(grey[1], 10);
    expect(grey[1]).toBeCloseTo(grey[2], 10);
    expect(relativeLuminance(grey)).toBeCloseTo(relativeLuminance(colour), 10);
  });
});

describe('oklchOf', () => {
  it('round-trips every hue a stylesheet can declare', () => {
    // Generated rather than sampled: the hue axis has no shape worth guessing
    // at, and the wrap at 360 is exactly where a hand-picked list goes blind.
    const hues = Array.from({ length: 360 }, (_, hue) => hue);
    const seen = hues.map((hue) => oklchOf(parseColour(`oklch(60% 0.1 ${String(hue)})`)).hue);
    for (const [index, hue] of seen.entries()) {
      expect(hueDistance(hue, hues[index] ?? 0)).toBeLessThan(1);
    }
  });

  it('reads a pure white as chromaless', () => {
    expect(oklchOf('#ffffff').chroma).toBeCloseTo(0, 4);
  });

  it('measures hue distance as the short arc', () => {
    expect(hueDistance(0, 340)).toBeCloseTo(20, 6);
    expect(hueDistance(10, 200)).toBeCloseTo(170, 6);
    expect(hueDistance(85, 85)).toBe(0);
  });
});

describe('parseTokens', () => {
  const SHEET = `
    @theme inline {
      --color-brand: var(--brand);
    }
    :root {
      --surface: #ffffff;
      --brand: oklch(48% 0.11 122);
      --ink: var(--fallback-ink, #111111);
      --alias: var(--brand);
    }
    .dark {
      --surface: oklch(22% 0.01 80);
      --brand: oklch(72% 0.13 122);
    }
  `;

  it('splits the two branches and keeps the light value in both', () => {
    const { light, dark } = parseTokens(SHEET);
    expect(light['--surface']).toBe('#ffffff');
    expect(dark['--surface']).toBe('oklch(22% 0.01 80)');
    expect(dark['--ink']).toBe('#111111');
  });

  it('resolves a reference chain inside its own branch', () => {
    const { light, dark } = parseTokens(SHEET);
    expect(light['--alias']).toBe(light['--brand']);
    expect(dark['--alias']).toBe('oklch(72% 0.13 122)');
  });

  it('fails on a typo rather than measuring an unresolved string', () => {
    expect(() => parseTokens(':root { --a: var(--missing); }')).toThrow(/undeclared/);
    expect(() => parseTokens(':root { --a: var(--b); --b: var(--a); }')).toThrow(/cycle/);
  });
});
