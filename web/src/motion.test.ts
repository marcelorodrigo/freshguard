import { readFileSync, readdirSync } from 'node:fs';
import { dirname, join, relative } from 'node:path';
import { fileURLToPath } from 'node:url';

import { describe, expect, it } from 'vitest';

/*
  `docs/ux-criteria.md` §5, as a source sweep in the shape of `style.test.ts`.
  Every transform, scale or rotate stays behind `motion-safe:`; opacity and
  colour transitions are exempt because reduced-motion readers still need state
  feedback; `scroll-behavior: smooth` is banned outright.

  It scans sources rather than rendered markup on purpose: a transform on a
  branch no test opens is exactly the drift a rendered assertion cannot see.
*/

const SOURCE_ROOT = dirname(fileURLToPath(import.meta.url));

/** The utilities that animate geometry, and so owe a `motion-safe:` prefix. */
const GEOMETRY =
  /^(?:animate-(?!none$).+|transition|transition-(?:transform|all)|transition-\[[^\]]*(?:translate|scale|rotate|transform)[^\]]*\])$/;

/**
 * The bare `transition` shorthand animates transform, translate, scale and
 * rotate too. It is matched only inside a quoted class string, so prose in a
 * comment is not a utility and `:transition="true"` is not a class.
 */
const BARE_TRANSITION = /^(?:[A-Za-z0-9_-]+:)*transition$/;

/** A utility token, with its variant chain and a possible leading minus. */
const UTILITY = /(?:[A-Za-z0-9_[\]%&=-]+:)*-?(?:animate|transition)-[A-Za-z0-9_[\]().,%=!-]*/g;

/** A smooth scroll, as the property or as Tailwind's utility for it. */
const SMOOTH_SCROLL = /scroll-behavior\s*:\s*smooth|(?:^|[\s"'])(?:[A-Za-z0-9_-]+:)*scroll-smooth(?:[\s"']|$)/;

/** A source file and its text, so the sweep can be tested without a tree. */
export type SourceFile = { path: string; text: string };

const stripDecoration = (token: string): string => token.replace(/^!/, '').replace(/!$/, '');

/** The utilities in one line that animate geometry without a `motion-safe:` variant. */
function offenceTokens(text: string): string[] {
  const hyphenated = [...text.matchAll(UTILITY)].map((match) => stripDecoration(match[0]));
  const bare = [...text.matchAll(/["'`]([^"'`]*)["'`]/g)]
    // A Vue binding expression (`[a, transition ? b : c]`) is not a class string.
    .filter((match) => !/^\s*\[|\s\?\s/.test(match[1] ?? ''))
    .flatMap((match) =>
      (match[1] ?? '')
        .split(/\s+/)
        .map(stripDecoration)
        .filter((token) => BARE_TRANSITION.test(token)),
    );

  return [...hyphenated, ...bare].filter((token) => {
    const base = token.split(':').at(-1) ?? token;
    if (!GEOMETRY.test(base)) {
      return false;
    }
    return !token.split(':').includes('motion-safe');
  });
}

/** Every source line that breaks §5, as `path:line: offence`. */
export function motionOffences(sources: readonly SourceFile[]): string[] {
  return sources.flatMap(({ path, text }) => {
    const lines = text.split('\n');
    const offences: string[] = [];

    lines.forEach((line, index) => {
      const where = `${path}:${index + 1}`;
      offences.push(...offenceTokens(line).map((token) => `${where}: ${token}`));
      if (SMOOTH_SCROLL.test(line)) {
        offences.push(`${where}: smooth scroll`);
      }
    });

    return offences;
  });
}

const SOURCE_EXTENSIONS = ['.vue', '.ts', '.css'] as const;

function isSource(name: string): boolean {
  return SOURCE_EXTENSIONS.some((extension) => name.endsWith(extension)) && !name.endsWith('.test.ts');
}

/** Every non-test source file the sweep claims to guard. */
function sourceFiles(directory: string = SOURCE_ROOT): SourceFile[] {
  return readdirSync(directory, { withFileTypes: true }).flatMap((entry) => {
    const path = join(directory, entry.name);
    if (entry.isDirectory()) {
      return sourceFiles(path);
    }
    if (!isSource(entry.name)) {
      return [];
    }
    return [{ path: relative(SOURCE_ROOT, path), text: readFileSync(path, 'utf8') }];
  });
}

/** Shapes the sweep must catch, and the prefixed or exempt shapes it must leave alone. */
const cases: [description: string, markup: string, caught: boolean][] = [
  ['an unprefixed transform transition', 'class="transition-transform duration-200"', true],
  ['an unprefixed all-transition', 'class="transition-all"', true],
  // The bare shorthand names transform, translate, scale and rotate too.
  ['an unprefixed shorthand transition', 'class="transition"', true],
  ['an unprefixed animation', 'class="animate-spin"', true],
  ['an unprefixed arbitrary transform transition', 'class="transition-[translate,opacity]"', true],
  ['a prefixed transform transition', 'class="motion-safe:transition-transform"', false],
  ['a prefixed animation', 'class="lg:motion-safe:animate-pulse"', false],
  ['an opacity-only transition', 'class="transition-opacity duration-200"', false],
  ['a colour transition', 'class="transition-colors"', false],
  ['an animate-none reset', 'class="animate-none"', false],
  ['a vibe prop named transition', ':transition="true"', false],
];

describe('the motion sweep', () => {
  it('walks the tree it claims to guard', () => {
    // Without this, a broken walk would make the gate below pass vacuously.
    expect(sourceFiles().map((file) => file.path)).toEqual(
      expect.arrayContaining(['App.vue', 'components/AppShell.vue', 'views/DashboardView.vue']),
    );
  });

  it.each(cases)('reads %s: %s', (_description, markup, caught) => {
    expect(motionOffences([{ path: 'fixture.vue', text: markup }]).length > 0).toBe(caught);
  });

  it('bans scroll-behavior: smooth in a stylesheet and the utility in markup', () => {
    expect(motionOffences([{ path: 'fixture.css', text: 'html { scroll-behavior: smooth; }' }])).toEqual([
      'fixture.css:1: smooth scroll',
    ]);
    expect(motionOffences([{ path: 'fixture.vue', text: '<div class="scroll-smooth" />' }])).toHaveLength(1);
  });

  it('finds no unprefixed motion in the source tree', () => {
    expect(motionOffences(sourceFiles())).toEqual([]);
  });
});
