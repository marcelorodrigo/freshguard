import { readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

import { describe, expect, it } from 'vitest';

import {
  CVD_TYPES,
  desaturate,
  oklabDistance,
  parseTokens,
  simulateCvd,
  type Cvd,
} from './contrast';

/*
  ADR 0002 §5 and its state-mark table: the three marks are never drawn alone —
  each sits beside its word — but the colour must still be skimmable for a
  reader who cannot separate two hues. Fresh, today and expired stay ≥ 0.08
  OKLab apart under each dichromacy and again with hue removed entirely, so the
  legend is a lightness ladder rather than a palette a red-green reader cannot
  read.

  This is the "state-mark test" ADR 0002's consequences name. It uses the same
  instrument the pair test does (`contrast.ts`), and it is why painting a state
  dot with `--danger` or `--warn-ink` is a regression only this gate catches.
*/

const SOURCE_ROOT = dirname(fileURLToPath(import.meta.url));
const TOKENS = parseTokens(readFileSync(join(SOURCE_ROOT, 'style.css'), 'utf8'));

/** One pair of marks and the separation ADR 0002 records per scheme. */
interface MarkPair {
  first: string;
  second: string;
  recorded: {
    light: [protanopia: number, deuteranopia: number, tritanopia: number, greyscale: number];
    dark: [protanopia: number, deuteranopia: number, tritanopia: number, greyscale: number];
  };
}

const MARK_PAIRS: readonly MarkPair[] = [
  {
    first: '--mark-fresh',
    second: '--mark-today',
    recorded: { light: [0.145, 0.125, 0.118, 0.084], dark: [0.241, 0.276, 0.244, 0.236] },
  },
  {
    first: '--mark-fresh',
    second: '--mark-expired',
    recorded: { light: [0.287, 0.201, 0.245, 0.219], dark: [0.086, 0.171, 0.203, 0.129] },
  },
  {
    first: '--mark-today',
    second: '--mark-expired',
    recorded: { light: [0.185, 0.119, 0.128, 0.135], dark: [0.155, 0.105, 0.138, 0.107] },
  },
];

/** The separation in OKLab, after simulating a dichromacy or removing hue. */
function separation(first: string, second: string, view: Cvd | 'greyscale'): number {
  if (view === 'greyscale') {
    return oklabDistance(desaturate(first), desaturate(second));
  }
  return oklabDistance(simulateCvd(first, view), simulateCvd(second, view));
}

const VIEWS: readonly (Cvd | 'greyscale')[] = [...CVD_TYPES, 'greyscale'];

describe.each(['light', 'dark'] as const)('the state marks in the %s scheme', (scheme) => {
  it.each(MARK_PAIRS)('$first and $second stay four steps apart', (pair) => {
    VIEWS.forEach((view, index) => {
      const distance = separation(
        TOKENS[scheme][pair.first] ?? '',
        TOKENS[scheme][pair.second] ?? '',
        view,
      );

      // 0.08 OKLab is the bar in ADR 0002 §5; the recorded value is the evidence.
      expect(distance).toBeGreaterThanOrEqual(0.08);
      expect(Math.abs(distance - (pair.recorded[scheme][index] ?? 0))).toBeLessThan(0.01);
    });
  });
});
