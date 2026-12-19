import { readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

import { describe, expect, it } from 'vitest';

import { contrastRatio, parseTokens } from './contrast';
import { customProperties } from './tokenParity';

/*
  ADR 0002 §4: the declared pair list is the contract. Thirty pairs, 22 at
  4.5:1 and 8 at 3:1, measured in both schemes. A new colour relationship enters
  the palette by adding a row here — not by looking right.

  This is the test `docs/ux-criteria.md` §2 promises. It reads the same
  `style.css` a screen paints from, so a token edit that drops a ratio below its
  threshold fails here instead of in a screenshot review.
*/

const SOURCE_ROOT = dirname(fileURLToPath(import.meta.url));
const STYLESHEET = readFileSync(join(SOURCE_ROOT, 'style.css'), 'utf8');

/** The 46 colour tokens ADR 0002's table declares, in its order. */
const COLOUR_TOKENS = [
  '--surface',
  '--surface-raised',
  '--surface-sunken',
  '--surface-muted',
  '--surface-inverse',
  '--surface-inverse-hover',
  '--ink',
  '--ink-strong',
  '--ink-muted',
  '--ink-subtle',
  '--ink-faint',
  '--line',
  '--line-strong',
  '--line-muted',
  '--accent',
  '--accent-strong',
  '--accent-ink',
  '--on-accent',
  '--accent-line',
  '--accent-focus',
  '--accent-surface',
  '--accent-surface-strong',
  '--accent-muted',
  '--accent-line-soft',
  '--accent-ink-strong',
  '--accent-highlight',
  '--danger',
  '--danger-strong',
  '--on-danger',
  '--danger-ink',
  '--danger-line',
  '--danger-surface',
  '--danger-surface-strong',
  '--danger-ink-strong',
  '--danger-line-strong',
  '--warn',
  '--warn-surface',
  '--warn-ink',
  '--warn-ink-strong',
  '--warn-muted',
  '--warn-line',
  '--warn-ink-soft',
  '--mark-fresh',
  '--mark-today',
  '--mark-expired',
  '--overlay',
] as const;

type ColourToken = (typeof COLOUR_TOKENS)[number];

/** One declared relationship: the text or mark, its immediate surface, and the bar. */
interface DeclaredPair {
  foreground: ColourToken;
  background: ColourToken;
  /** Where a screen composes the pair, from ADR 0002 §4. */
  where: string;
  /** 4.5 for text, 3 for non-text UI and state marks. */
  min: number;
  /** The ratio ADR 0002 records for each branch, to keep the table honest. */
  recorded: { light: number; dark: number };
}

const PAIRS: readonly DeclaredPair[] = [
  { foreground: '--ink', background: '--surface', where: 'body copy', min: 4.5, recorded: { light: 17.04, dark: 15.42 } },
  { foreground: '--ink-strong', background: '--surface', where: 'secondary paragraphs', min: 4.5, recorded: { light: 12.66, dark: 12.46 } },
  { foreground: '--ink-muted', background: '--surface', where: 'labels and meta', min: 4.5, recorded: { light: 8.14, dark: 9.59 } },
  { foreground: '--ink-subtle', background: '--surface', where: 'quiet meta, placeholders', min: 4.5, recorded: { light: 6.29, dark: 6.98 } },
  { foreground: '--ink', background: '--surface-raised', where: 'card and list text', min: 4.5, recorded: { light: 17.62, dark: 13.85 } },
  { foreground: '--ink-muted', background: '--surface-muted', where: 'text on a tinted row', min: 4.5, recorded: { light: 7.06, dark: 7.56 } },
  { foreground: '--ink-faint', background: '--surface', where: 'decorative glyph, disabled edge', min: 3, recorded: { light: 4.12, dark: 4.75 } },
  { foreground: '--on-accent', background: '--accent', where: 'primary button label', min: 4.5, recorded: { light: 6.55, dark: 8.76 } },
  { foreground: '--accent-ink', background: '--accent-surface', where: 'brand text on its tint', min: 4.5, recorded: { light: 8.6, dark: 9.41 } },
  { foreground: '--accent-ink-strong', background: '--accent-surface-strong', where: 'strong brand card', min: 4.5, recorded: { light: 10.88, dark: 9.57 } },
  { foreground: '--accent', background: '--surface', where: 'link, brand text', min: 4.5, recorded: { light: 6.46, dark: 8.45 } },
  { foreground: '--on-danger', background: '--danger', where: 'destructive button label', min: 4.5, recorded: { light: 6.39, dark: 5.62 } },
  { foreground: '--danger-ink', background: '--danger-surface', where: 'expired badge text', min: 4.5, recorded: { light: 6.93, dark: 7.13 } },
  { foreground: '--danger-ink-strong', background: '--danger-surface-strong', where: 'strong danger card', min: 4.5, recorded: { light: 8.11, dark: 8.08 } },
  { foreground: '--danger', background: '--surface', where: 'danger text on the page', min: 4.5, recorded: { light: 6.33, dark: 5.16 } },
  { foreground: '--warn-ink', background: '--warn-surface', where: 'expiry badge text', min: 4.5, recorded: { light: 8.1, dark: 9.67 } },
  { foreground: '--warn-ink-strong', background: '--warn-surface', where: 'expiring-today badge text', min: 4.5, recorded: { light: 10.7, dark: 11.38 } },
  { foreground: '--warn-muted', background: '--surface', where: 'expiry date text on the page', min: 4.5, recorded: { light: 6.97, dark: 9.17 } },
  { foreground: '--line-strong', background: '--surface-raised', where: 'control border on a card', min: 3, recorded: { light: 3.22, dark: 3.33 } },
  { foreground: '--line-strong', background: '--surface', where: 'input border on the page', min: 3, recorded: { light: 3.11, dark: 3.71 } },
  { foreground: '--accent-focus', background: '--surface', where: 'focus ring on the page', min: 3, recorded: { light: 4.03, dark: 10.38 } },
  { foreground: '--accent-focus', background: '--surface-raised', where: 'focus ring on a card', min: 3, recorded: { light: 4.17, dark: 9.32 } },
  { foreground: '--mark-fresh', background: '--surface', where: 'state dot: nothing to do', min: 3, recorded: { light: 3.5, dark: 4.39 } },
  { foreground: '--mark-today', background: '--surface', where: 'state dot: expires today', min: 3, recorded: { light: 4.95, dark: 10.48 } },
  { foreground: '--mark-expired', background: '--surface', where: 'state dot: expired', min: 3, recorded: { light: 8.82, dark: 7.21 } },
  { foreground: '--ink-muted', background: '--surface-raised', where: 'tile label and zero count', min: 4.5, recorded: { light: 8.42, dark: 8.61 } },
  { foreground: '--ink-strong', background: '--surface-raised', where: 'next-7-days count on a tile', min: 4.5, recorded: { light: 13.09, dark: 11.19 } },
  { foreground: '--danger', background: '--surface-raised', where: 'expired count on a tile', min: 4.5, recorded: { light: 6.54, dark: 4.63 } },
  { foreground: '--warn-muted', background: '--surface-raised', where: 'today count on a tile', min: 4.5, recorded: { light: 7.21, dark: 8.23 } },
  { foreground: '--accent', background: '--surface-raised', where: 'active tile border', min: 3, recorded: { light: 6.68, dark: 7.59 } },
];

const OKLCH = /^oklch\(\s*[\d.]+%?\s+[\d.]+\s+[\d.]+\s*(?:\/\s*[\d.]+%?\s*)?\)$/;

describe('the authored colour layer', () => {
  const sheet = parseTokens(STYLESHEET);

  it('declares 46 colour tokens, each as an OKLCH literal', () => {
    expect(COLOUR_TOKENS).toHaveLength(46);

    for (const scheme of ['light', 'dark'] as const) {
      const tokens = sheet[scheme];
      expect(COLOUR_TOKENS.filter((token) => tokens[token] === undefined)).toEqual([]);
      expect(COLOUR_TOKENS.filter((token) => !OKLCH.test(tokens[token] ?? ''))).toEqual([]);
    }
  });

  it('authors both branches, rather than letting dark inherit a value by accident', () => {
    const dark = customProperties(STYLESHEET, 'dark');

    expect(COLOUR_TOKENS.filter((token) => dark.get(token) === undefined)).toEqual([]);
  });

  it('references no palette colour, so a dependency bump cannot repaint the product', () => {
    expect(STYLESHEET).not.toMatch(/var\(--color-/);
  });

  it('retires info into accent and adds the warn and mark tokens', () => {
    expect(STYLESHEET).not.toContain('--info-');
    expect(STYLESHEET).toContain('--color-warn:');
    expect(STYLESHEET).toContain('--color-mark-fresh:');
    expect(STYLESHEET).toContain('--color-mark-today:');
    expect(STYLESHEET).toContain('--color-mark-expired:');
  });
});

describe.each(['light', 'dark'] as const)('the declared pairs in the %s scheme', (scheme) => {
  const tokens = parseTokens(STYLESHEET)[scheme];

  it.each(PAIRS)('$foreground on $background ($where) clears $min:1', (pair) => {
    const ratio = contrastRatio(tokens[pair.foreground] ?? '', tokens[pair.background] ?? '');

    expect(ratio).toBeGreaterThanOrEqual(pair.min);
    // A tolerance of 0.06 absorbs the parser's last digit, not a palette edit.
    expect(Math.abs(ratio - pair.recorded[scheme])).toBeLessThan(0.06);
  });
});
