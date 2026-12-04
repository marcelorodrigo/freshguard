import { describe, expect, it } from 'vitest';

import {
  colourPairs,
  comparePairs,
  declarationOf,
  lightProperties,
  resolveValue,
} from './tokenParity';

const BASE = `
:root, :host {
  --color-white: #fff;
  --color-slate-900: oklch(20% 0.04 265);
  --color-slate-800: oklch(28% 0.04 260);
  --color-slate-400: oklch(70% 0.04 257);
}
.bg-slate-900 { background-color: var(--color-slate-900); }
.bg-slate-900\\/40 { background-color: #0f172b66; }
.bg-slate-900\\/40 { background-color: color-mix(in oklab, var(--color-slate-900) 40%, transparent); }
.hover\\:bg-slate-800:hover { background-color: var(--color-slate-800); }
.text-slate-400 { color: var(--color-slate-400); }
.dark { --color-slate-900: oklch(98% 0.003 248); }
`;

const HEAD = `
:root, :host {
  --color-white: #fff;
  --color-slate-900: oklch(20% 0.04 265);
  --color-slate-800: oklch(28% 0.04 260);
  --color-slate-400: oklch(70% 0.04 257);
}
:root {
  --surface: var(--color-white);
  --overlay: color-mix(in oklab, var(--color-slate-900) 40%, transparent);
  --ink-faint: var(--color-slate-400);
  --surface-inverse-hover: var(--color-slate-800);
}
.bg-surface { background-color: var(--surface); }
.bg-overlay { background-color: var(--overlay); }
.hover\\:bg-surface-inverse-hover:hover { background-color: var(--surface-inverse-hover); }
.text-ink-faint { color: var(--ink-faint); }
.dark { --surface: oklch(20% 0.04 265); }
`;

const isRaw = (utility: string): boolean => /^(bg|text)-(white|slate|emerald)-\d+$/.test(utility);

describe('lightProperties', () => {
  it('collects the light branch and leaves the dark block alone', () => {
    const properties = lightProperties(HEAD);
    expect(properties.get('--surface')).toBe('var(--color-white)');
    // `.dark` sets --surface to something else; the light branch must win.
    expect(properties.get('--color-slate-900')).toBe('oklch(20% 0.04 265)');
  });
});

describe('declarationOf', () => {
  it('reads a class whose variants and slashes reach the stylesheet escaped', () => {
    expect(declarationOf(BASE, 'hover:bg-slate-800')).toBe('var(--color-slate-800)');
    expect(declarationOf(BASE, 'bg-slate-900/40')).toBe(
      'color-mix(in oklab, var(--color-slate-900) 40%, transparent)',
    );
  });

  it('takes the last declaration, because the first is only the fallback', () => {
    // #0f172b66 is the pre-color-mix form; comparing against it reports a false diff.
    expect(declarationOf(BASE, 'bg-slate-900/40')).not.toBe('#0f172b66');
  });

  it('does not answer for a longer class that starts the same way', () => {
    expect(declarationOf(BASE, 'bg-slate-9')).toBeNull();
    expect(declarationOf(BASE, 'bg-slate-9000')).toBeNull();
  });
});

describe('resolveValue', () => {
  it('follows the chain to the palette reference', () => {
    expect(resolveValue('var(--surface)', lightProperties(HEAD))).toBe('#fff');
  });

  it('leaves an undeclared reference visible instead of failing quietly', () => {
    expect(resolveValue('var(--nowhere)', lightProperties(HEAD))).toBe('undefined(--nowhere)');
  });
});

describe('colourPairs', () => {
  it('pairs a replaced block line by line, not front to back', () => {
    const diff = [
      'diff --git a/web/src/views/X.vue b/web/src/views/X.vue',
      '--- a/web/src/views/X.vue',
      '+++ b/web/src/views/X.vue',
      '@@ -44,3 +44,3 @@',
      "-  none: 'text-slate-400',",
      "-  soon: 'text-amber-500',",
      "-  later: 'text-emerald-600',",
      "+  none: 'text-ink-faint',",
      "+  soon: 'text-warn-ink-soft',",
      "+  later: 'text-amber-100',",
    ].join('\n');

    // Third line included on purpose: it is a restyle, and pairing it wrongly
    // would report it against the wrong neighbour.
    expect(colourPairs(diff, isRaw)).toEqual([
      { from: 'text-slate-400', to: 'text-ink-faint' },
      { from: 'text-emerald-600', to: 'text-amber-100' },
    ]);
  });

  it('ends a block at the file boundary', () => {
    const diff = [
      'diff --git a/web/src/A.vue b/web/src/A.vue',
      '--- a/web/src/A.vue',
      '+++ b/web/src/A.vue',
      '@@ -1 +1 @@',
      '-<p class="text-slate-700">',
      '+<p class="text-ink-strong">',
      'diff --git a/web/src/B.vue b/web/src/B.vue',
      '--- a/web/src/B.vue',
      '+++ b/web/src/B.vue',
      '@@ -1 +1 @@',
      '-<p class="text-slate-900">',
      '+<p class="text-ink">',
    ].join('\n');

    expect(colourPairs(diff, isRaw)).toEqual([
      { from: 'text-slate-700', to: 'text-ink-strong' },
      { from: 'text-slate-900', to: 'text-ink' },
    ]);
  });

  it('ignores a change that is not a palette rename', () => {
    const diff = [
      '@@ -1 +1 @@',
      '-  it <strong class="font-semibold">',
      '+  it <strong class="font-bold">',
    ].join('\n');

    expect(colourPairs(diff, isRaw)).toEqual([]);
  });
});

describe('comparePairs', () => {
  const [rename, restyle, unknown] = comparePairs(BASE, HEAD, [
    { from: 'text-slate-400', to: 'text-ink-faint' },
    { from: 'text-slate-400', to: 'bg-surface' },
    { from: 'text-slate-400', to: 'text-nowhere' },
  ]);

  it('calls a rename that kept its colour equal', () => {
    expect(rename?.before).toBe('oklch(70% 0.04 257)');
    expect(rename?.after).toBe(rename?.before);
  });

  it('shows a restyle as a difference', () => {
    expect(restyle?.before).toBe('oklch(70% 0.04 257)');
    expect(restyle?.after).toBe('#fff');
  });

  it('reports a token the stylesheet never declares', () => {
    expect(unknown?.after).toBeNull();
  });

  it('resolves a fallback that is itself a function, without leaking a parenthesis', () => {
    // The regex that stops at the first `)` leaves half of `oklch(...` in the
    // value, and `parseTokens` then hands a broken colour to the measurement.
    const properties = new Map([
      ['--brand', 'oklch(48% 0.11 122)'],
      ['--alias', 'var(--missing, oklch(72% 0.13 122))'],
    ]);
    expect(resolveValue('var(--missing, oklch(72% 0.13 122))', properties)).toBe(
      'oklch(72% 0.13 122)',
    );
    expect(resolveValue('var(--brand, oklch(48% 0.11 122))', properties)).toBe('oklch(48% 0.11 122)');
  });

  it('stops on a cycle instead of expanding to the round limit', () => {
    const properties = new Map([
      ['--a', 'var(--b)'],
      ['--b', 'var(--a)'],
    ]);
    expect(resolveValue('var(--a)', properties)).toContain('var(--');
  });

  it('leaves an undeclared reference visibly broken', () => {
    expect(resolveValue('var(--nope)', new Map())).toBe('undefined(--nope)');
  });
});
