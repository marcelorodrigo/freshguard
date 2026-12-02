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

/** A `dark:` variant, which the tickets reserve for what a token cannot say. */
const DARK_VARIANT = /\bdark:/;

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

describe('colour tokens', () => {
  it('walks the tree it claims to guard', () => {
    // Without this, a broken walk would make both gates below pass vacuously.
    expect(vueFiles(SOURCE_ROOT).map((file) => relative(SOURCE_ROOT, file))).toEqual(
      expect.arrayContaining(['App.vue', 'components/AppShell.vue', 'views/DashboardView.vue']),
    );
  });

  it('keeps every screen on the semantic tokens', () => {
    expect(offendingLines(RAW_COLOUR)).toEqual([]);
  });

  it('needs no dark: variant, because the tokens carry both schemes', () => {
    expect(offendingLines(DARK_VARIANT)).toEqual([]);
  });
});
