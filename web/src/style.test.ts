import { readFileSync, readdirSync } from 'node:fs';
import { dirname, join, relative } from 'node:path';
import { fileURLToPath } from 'node:url';

import { describe, expect, it } from 'vitest';

/*
  The colour vocabulary lives in `style.css`: a screen names what a colour is
  for (`bg-surface`, `text-ink-strong`), never a palette colour. That rule is
  only worth stating if something enforces it, so the sweep that introduced the
  tokens is pinned here: reintroducing `bg-white`, `text-slate-700` or a
  `dark:` twin fails this test instead of quietly bypassing the dark branch.

  This is a source gate rather than a component test, which is why it reads
  class strings: a rendered `[data-test]` assertion cannot see a utility on a
  branch the test does not exercise, and a raw colour in dead markup is exactly
  the drift the gate exists to catch.
*/

/** Every palette family Tailwind 4.3 ships, so a new raw colour cannot slip in. */
const PALETTE =
  'white|black|slate|gray|zinc|neutral|stone|mauve|olive|mist|taupe|red|orange|amber|yellow|lime|green|emerald|teal|cyan|sky|blue|indigo|violet|purple|fuchsia|pink|rose';

/** The utility roots that paint a colour, including the offset variants. */
const ROOTS =
  'bg|text|border|ring|divide|outline|placeholder|from|via|to|fill|stroke|decoration|caret|accent|shadow|inset-ring|inset-shadow|text-shadow';

/** The roots that take a side before the colour: `border-t-red-500`, `divide-y-red-500`. */
const SIDES = 'border|divide';

/**
 * A shade suffix — `50` … `900`, plus `950` — with an optional alpha, or one of
 * the two nameless colours. Variants (`hover:`, `focus-within:`), a side
 * (`border-t-`), an offset (`ring-offset-`) and the important modifier — on
 * either end — are all allowed to surround it, since only the colour name is
 * forbidden.
 */
const RAW_COLOUR = new RegExp(
  `(?:^|[\\s"'\`:!])(?:(?:${ROOTS})(?:-offset)?|(?:${SIDES})-[trblxyse])-(?:(?:${PALETTE})(?:-(?:50|[1-9]00|950))?)(?:/\\d{1,3})?!?(?=[\\s"'\`]|$)`,
);

/** A `dark:` variant, which the tickets reserve for what a token cannot say. */
const DARK_VARIANT = /\bdark:/;

/** A paint utility inside a line of markup, with or without a variant prefix. */
const UTILITY =
  /(?:[a-z[\]&=_-]+:)*(?:bg|text|border|ring|divide|outline|placeholder|from|via|to|fill|stroke|decoration|caret|accent|shadow|inset-ring|inset-shadow|text-shadow)-([a-z][a-z0-9/!-]*)/g;

/** The source tree this test guards, resolved from the test file itself. */
const SOURCE_ROOT = dirname(fileURLToPath(import.meta.url));

/**
 * The tokens `style.css` declares. A utility whose name starts like one of these
 * families but is not one of them is a typo: Tailwind emits nothing for it, no
 * tool fails, and the element silently loses its colour.
 */
function declaredTokens(): Set<string> {
  const css = readFileSync(join(SOURCE_ROOT, 'style.css'), 'utf8');
  const block = /@theme inline \{([\s\S]*?)\n\}/.exec(css)?.[1] ?? '';
  return new Set([...block.matchAll(/--color-([a-z-]+):/g)].flatMap((match) => match[1] ?? []));
}

/** A typo of a token: same family stem, no such token. */
function unknownToken(utility: string, tokens: ReadonlySet<string>): boolean {
  const suffix = UTILITY.exec(utility)?.[1];
  UTILITY.lastIndex = 0;
  if (suffix === undefined) {
    return false;
  }
  const bare = suffix.replace(/[/!].*$/, '');
  const family = bare.split('-')[0] ?? '';
  return tokens.has(bare) === false && [...tokens].some((token) => token.startsWith(`${family}-`));
}

function vueFiles(directory: string): string[] {
  return readdirSync(directory, { withFileTypes: true }).flatMap((entry) => {
    const path = join(directory, entry.name);
    if (entry.isDirectory()) {
      return vueFiles(path);
    }
    return entry.name.endsWith('.vue') ? [path] : [];
  });
}

/** `path:line: text` for every line of every SFC that matches. */
function offendingLines(pattern: RegExp): string[] {
  return vueFiles(SOURCE_ROOT).flatMap((file) =>
    readFileSync(file, 'utf8')
      .split('\n')
      .map((text, index) => ({ text, number: index + 1 }))
      .filter(({ text }) => pattern.test(text))
      .map(({ text, number }) => `${relative(SOURCE_ROOT, file)}:${number}: ${text.trim()}`),
  );
}

/** Shapes the gate must catch, and semantic shapes it must leave alone. */
const MATCHES: [className: string, caught: boolean][] = [
  ['bg-white', true],
  ['text-white', true],
  ['bg-slate-50', true],
  ['text-slate-700', true],
  ['bg-slate-900/40', true],
  ['bg-mauve-500', true],
  ['bg-taupe-950', true],
  ['border-t-red-500', true],
  ['divide-y-slate-200', true],
  ['ring-offset-sky-200', true],
  ['text-shadow-amber-500', true],
  ['bg-red-500!', true],
  ['hover:!bg-red-500', true],
  ['focus:border-emerald-500', true],
  ['bg-surface', false],
  ['bg-surface-raised', false],
  ['text-ink-strong', false],
  ['border-line-strong', false],
  ['bg-accent-surface', false],
  ['hover:bg-surface-inverse-hover', false],
  ['bg-surface!', false],
  ['focus:border-accent-focus', false],
  ['border-y-2', false],
  ['text-sm', false],
  ['bg-transparent', false],
  ['text-current', false],
  ['size-10', false],
];

describe('colour tokens', () => {
  it('walks the tree it claims to guard', () => {
    // Without this, a broken walk would make both gates below pass vacuously.
    expect(vueFiles(SOURCE_ROOT).map((file) => relative(SOURCE_ROOT, file))).toEqual(
      expect.arrayContaining(['App.vue', 'components/AppShell.vue', 'views/DashboardView.vue']),
    );
  });

  it.each(MATCHES)('reads %s as a raw palette colour: %s', (className, caught) => {
    expect(RAW_COLOUR.test(`class="${className}"`)).toBe(caught);
  });

  it('keeps every screen on the semantic tokens', () => {
    expect(offendingLines(RAW_COLOUR)).toEqual([]);
  });

  it.each([
    ['bg-surface-raisde', true],
    ['text-ink-strongg', true],
    ['border-accent-linee', true],
    ['hover:bg-surface-sunken', false],
    ['bg-surface', false],
    ['text-sm', false],
    ['bg-transparent', false],
    ['border-dashed', false],
    ['shadow-lg', false],
  ])('reads %s as a token typo: %s', (className, typo) => {
    expect(unknownToken(className, declaredTokens())).toBe(typo);
  });

  it('names a token the stylesheet no longer declares', () => {
    const tokens = declaredTokens();
    const offenders = offendingLines(UTILITY).filter((line) =>
      [...line.matchAll(UTILITY)].some((match) => unknownToken(match[0], tokens)),
    );

    expect(offenders).toEqual([]);
  });

  it('needs no dark: variant, because the tokens carry both schemes', () => {
    expect(offendingLines(DARK_VARIANT)).toEqual([]);
  });
});
