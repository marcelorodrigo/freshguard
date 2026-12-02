import { readFileSync, readdirSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

import { describe, expect, it } from 'vitest';

/*
  The colour vocabulary lives in `style.css`: a screen names what a colour is
  for (`bg-surface`, `text-ink-strong`), never a palette colour. That rule is
  only worth stating if something enforces it, so the sweep that introduced the
  tokens is pinned here: reintroducing `bg-white`, `text-slate-700` or a
  `dark:` twin fails this test instead of quietly bypassing the dark branch.
*/

/** Every palette family Tailwind ships, so a new raw colour cannot slip in. */
const PALETTE =
  'white|black|slate|gray|zinc|neutral|stone|red|orange|amber|yellow|lime|green|emerald|teal|cyan|sky|blue|indigo|violet|purple|fuchsia|pink|rose';

/** The utility roots that paint a colour. */
const ROOTS =
  'bg|text|border|ring|divide|outline|placeholder|from|via|to|fill|stroke|decoration|caret|accent|shadow';

/**
 * A shade suffix — `50` … `900`, plus `950` — with an optional alpha, or one of
 * the two nameless colours. Variants such as `hover:` and `focus-within:` are
 * allowed to precede it, since only the colour name is forbidden.
 */
const RAW_COLOUR = new RegExp(
  `(?:^|[\\s"'\`:])(?:${ROOTS})-(?:(?:${PALETTE})(?:-(?:50|[1-9]00|950))?)(?:/\\d{1,3})?(?=[\\s"'\`]|$)`,
);

/** The source tree this test guards, resolved from the test file itself. */
const SOURCE_ROOT = dirname(fileURLToPath(import.meta.url));

function vueFiles(directory: string): string[] {
  return readdirSync(directory, { withFileTypes: true }).flatMap((entry) => {
    const path = join(directory, entry.name);
    if (entry.isDirectory()) {
      return vueFiles(path);
    }
    return entry.name.endsWith('.vue') ? [path] : [];
  });
}

describe('colour tokens', () => {
  it('finds the single-file components to check', () => {
    expect(vueFiles(SOURCE_ROOT).length).toBeGreaterThanOrEqual(18);
  });

  it('keeps every screen on the semantic tokens', () => {
    const offenders = vueFiles(SOURCE_ROOT).flatMap((file) =>
      readFileSync(file, 'utf8')
        .split('\n')
        .map((line, index) => ({ file, line: index + 1, text: line }))
        .filter(({ text }) => RAW_COLOUR.test(text))
        .map(({ file, line, text }) => `${file}:${line}: ${text.trim()}`),
    );

    expect(offenders).toEqual([]);
  });

  it('needs no dark: variant, because the tokens carry both schemes', () => {
    const offenders = vueFiles(SOURCE_ROOT).flatMap((file) =>
      readFileSync(file, 'utf8')
        .split('\n')
        .map((line, index) => ({ line: index + 1, text: line }))
        .filter(({ text }) => /\bdark:/.test(text))
        .map(({ line, text }) => `${file}:${line}: ${text.trim()}`),
    );

    expect(offenders).toEqual([]);
  });
});
