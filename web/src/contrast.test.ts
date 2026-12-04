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
  rgbToHex,
  simulateCvd,
} from './contrast';

/** A channel at an absolute tolerance: the sRGB conversion is not exact. */
const expectRgb = (rgb: readonly number[], expected: readonly number[]): void => {
  expect(rgb).toHaveLength(3);
  rgb.forEach((channel, index) => expect(channel).toBeCloseTo(expected[index] ?? 0, 2));
};

describe('parseColour', () => {
  it('converts the OKLCH anchors of sRGB', () => {
    // Ottosson's published values for the sRGB primaries, in OKLCH.
    const cases: readonly { value: string; expected: readonly number[] }[] = [
      { value: 'oklch(100% 0 0)', expected: [1, 1, 1] },
      { value: 'oklch(0% 0 0)', expected: [0, 0, 0] },
      { value: 'oklch(62.796% 0.25768 29.234)', expected: [1, 0, 0] },
      { value: 'oklch(86.644% 0.29483 142.5)', expected: [0, 1, 0] },
      { value: 'oklch(45.201% 0.31321 264.05)', expected: [0, 0, 1] },
    ];
    for (const { value, expected } of cases) expectRgb(parseColour(value), expected);
  });

  it('reads a hex literal, short or long', () => {
    expectRgb(parseColour('#fff'), [1, 1, 1]);
    expectRgb(parseColour('#000000'), [0, 0, 0]);
    expectRgb(parseColour('#336699'), [0x33 / 255, 0x66 / 255, 0x99 / 255]);
  });

  it('clamps an out-of-gamut colour instead of returning a channel above one', () => {
    // Chroma 0.4 at hue 140 is far outside sRGB; the green channel clips.
    const rgb = parseColour('oklch(80% 0.4 140)');
    expect(rgb.every((channel) => channel >= 0 && channel <= 1)).toBe(true);
  });

  it('refuses what it does not understand', () => {
    for (const value of ['rgb(1,2,3)', '#ffff', 'rebeccapurple', 'oklch(50%)']) {
      expect(() => parseColour(value)).toThrow(/unsupported/);
    }
  });
});

describe('contrastRatio', () => {
  it('measures the WCAG anchors', () => {
    expect(contrastRatio('#000', '#fff')).toBeCloseTo(21, 5);
    expect(contrastRatio('#fff', '#fff')).toBeCloseTo(1, 5);
  });

  it('is symmetric and indifferent to argument type', () => {
    const a = contrastRatio('#123456', 'oklch(90% 0.02 80)');
    const b = contrastRatio('oklch(90% 0.02 80)', '#123456');
    expect(a).toBeCloseTo(b, 10);
  });

  it('is the luminance formula, not the sRGB average', () => {
    // sRGB mid-grey is 0.5 encoded, ~0.21 luminance: 4.68 against white.
    expect(contrastRatio('#808080', '#fff')).toBeCloseTo(3.95, 2);
    expect(relativeLuminance([0.5, 0.5, 0.5])).toBeCloseTo(0.2140, 3);
  });
});

describe('simulateCvd', () => {
  it('leaves a grey untouched — no cone response means no change', () => {
    for (const type of CVD_TYPES) expectRgb(simulateCvd('#808080', type), [0.5, 0.5, 0.5]);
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
    expect(oklabDistance(simulateCvd(blue, 'deuteranopia'), simulateCvd(yellow, 'deuteranopia'))).toBeGreaterThan(0.2);
  });
});

describe('desaturate and oklchOf', () => {
  it('keeps luminance and drops hue', () => {
    const grey = desaturate('oklch(60% 0.15 30)');
    expect(grey[0]).toBeCloseTo(grey[1], 10);
    expect(grey[1]).toBeCloseTo(grey[2], 10);
    expect(relativeLuminance(grey)).toBeCloseTo(relativeLuminance(parseColour('oklch(60% 0.15 30)')), 10);
  });

  it('round-trips a hue it was given', () => {
    for (const hue of [0, 30, 85, 122, 195, 260, 315, 359]) {
      expect(oklchOf(parseColour(`oklch(60% 0.1 ${hue})`)).hue).toBeCloseTo(hue, 1);
    }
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
      --ink: var(--ansi-ink, #111111);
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

describe('rgbToHex', () => {
  it('prints the swatch value a stylesheet would', () => {
    expect(rgbToHex([1, 1, 1])).toBe('#ffffff');
    expect(rgbToHex([0, 0, 0])).toBe('#000000');
    expect(rgbToHex([0.2, 0.4, 0.6])).toBe('#336699');
  });
});
