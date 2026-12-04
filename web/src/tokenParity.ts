/**
 * The pieces `web/scripts/token-parity.mjs` needs to answer one question: does
 * a utility renamed to a colour token still paint the same colour?
 *
 * It was a throwaway script twice before it was right, and each wrong version
 * was wrong silently — a CSS escape it could not match, a prefix it matched too
 * eagerly (`.bg-slate-900` swallowing `.bg-slate-900/40`), Tailwind's
 * fallback-then-`color-mix` pair read backwards, and a `git diff` hunk whose
 * replaced block it paired by first-and-last line. Each of those is pinned
 * below, so the next sweep — the dark branch — can trust the verdict.
 */

/** The `--token: value` pairs a stylesheet declares for the light scheme. */
export type CustomProperties = ReadonlyMap<string, string>;

/** A utility the sweep renamed: the raw palette name and the token that replaced it. */
export interface ColourPair {
  from: string;
  to: string;
}

/** What one pair resolves to on each side, and whether those agree. */
export interface PairVerdict extends ColourPair {
  before: string | null;
  after: string | null;
}

/** The two branches a token sheet declares. */
export type Scheme = 'light' | 'dark';

/**
 * Every custom property a stylesheet declares for one branch: `:root` / `:host`
 * for light, `.dark` for dark.
 *
 * One parser for both callers. The parity sweep asks what the light branch
 * paints; the contrast test asks the same of each branch, and a second hand-rolled
 * block scan is how the two would drift apart.
 */
export function customProperties(css: string, scheme: Scheme = 'light'): CustomProperties {
  const properties = new Map<string, string>();
  for (const [, selector = '', body = ''] of css.matchAll(/([^{}]+)\{([^{}]*)\}/g)) {
    const isBranch =
      scheme === 'light'
        ? /:root|:host/.test(selector) && !/\.dark/.test(selector)
        : /\.dark/.test(selector);
    if (!isBranch) {
      continue;
    }
    for (const [, name, value] of body.matchAll(/(--[a-z0-9-]+):([^;]+)/g)) {
      if (name !== undefined && value !== undefined) {
        properties.set(name, value.trim());
      }
    }
  }
  return properties;
}

/**
 * Every custom property declared on `:root` / `:host` in the light branch. The
 * `.dark` block is skipped on purpose: this asks what the light scheme paints.
 */
export function lightProperties(css: string): CustomProperties {
  return customProperties(css, 'light');
}

/**
 * The last declaration a stylesheet gives `className`, or null when it gives
 * none. Last, not first: Tailwind emits a plain fallback and then the
 * `color-mix` that carries the alpha, so the first declaration understates.
 *
 * Three escapes worth naming. A class name reaches the stylesheet with its
 * variants escaped (`.hover\:bg-x:hover`), so both sides are escaped before
 * matching. `/` and `!` are escaped too. And the lookahead refuses a longer
 * class that merely starts the same way — `.bg-slate-900` must not answer for
 * `.bg-slate-900/40`.
 */
export function declarationOf(css: string, className: string): string | null {
  const inStylesheet = className.replace(/[:/[\].!]/g, (character) => `\\${character}`);
  const pattern = inStylesheet.replace(/[.*+?^${}()|[\]\\/]/g, '\\$&');
  const declarations = [
    ...css.matchAll(new RegExp(`\\.${pattern}(?![\\w/!\\\\-])[^{}]*\\{([^{}]*)\\}`, 'g')),
  ];
  const body = declarations.at(-1)?.[1];
  if (body === undefined) {
    return null;
  }
  // The property name and the trailing semicolon are formatting; the value is the verdict.
  return body.replace(/^\s*[a-z-]+:\s*/, '').replace(/;\s*$/, '').trim();
}

/**
 * The index of the first top-level comma in `text`, or -1 when there is none.
 * A fallback may itself be a function — `var(--brand, oklch(48% 0.11 122))` —
 * so commas inside parentheses do not count.
 */
function topLevelComma(text: string): number {
  let depth = 0;
  for (let index = 0; index < text.length; index += 1) {
    const character = text[index];
    if (character === '(') depth += 1;
    else if (character === ')') depth -= 1;
    else if (character === ',' && depth === 0) return index;
  }
  return -1;
}

/**
 * Expand the first `var(…)` in `value`, or null when there is none to expand.
 *
 * Parentheses are balanced rather than matched up to the first `)`: a fallback
 * is allowed to be a function, and a regex that stops at the inner `)` leaves
 * half of `oklch(…` behind as part of the value.
 */
function expandFirst(value: string, properties: CustomProperties): string | null {
  const start = value.indexOf('var(');
  if (start === -1) return null;

  let depth = 0;
  let end = -1;
  for (let index = start + 3; index < value.length; index += 1) {
    const character = value[index];
    if (character === '(') depth += 1;
    else if (character === ')') {
      depth -= 1;
      if (depth === 0) {
        end = index;
        break;
      }
    }
  }
  if (end === -1) return null;

  const inner = value.slice(start + 4, end);
  const comma = topLevelComma(inner);
  const name = (comma === -1 ? inner : inner.slice(0, comma)).trim();
  const fallback = comma === -1 ? undefined : inner.slice(comma + 1).trim();
  const replacement = properties.get(name) ?? fallback ?? `undefined(${name})`;
  return value.slice(0, start) + replacement + value.slice(end + 1);
}

/**
 * Substitute `var(--x)` — and `var(--x, fallback)`, which a palette is allowed
 * to write — until nothing can expand. A reference the stylesheet never declares
 * and gives no fallback for stays in the result as `undefined(--x)`, so a typo
 * shows up as a difference rather than as two identically-broken sides. A cycle
 * changes nothing on the round it stalls, so the loop ends there rather than at
 * its cap.
 */
export function resolveValue(value: string, properties: CustomProperties): string {
  let resolved = value;
  for (let round = 0; round < 20; round += 1) {
    const next = expandFirst(resolved, properties);
    if (next === null || next === resolved) break;
    resolved = next;
  }
  return resolved.trim();
}

/** A paint utility inside a line of markup, with or without a variant prefix. */
const UTILITY =
  /(?:[a-z[\]&=_-]+:)*(?:bg|text|border|ring|divide|outline|placeholder|from|via|to|fill|stroke|decoration|caret|accent|shadow|inset-ring|inset-shadow|text-shadow)-[a-z][a-z0-9/!-]*/g;

/**
 * Every rename in a `git diff -U0` of the SFCs, taken from the changed lines
 * only in the order the hunks present them.
 *
 * Two shapes it has to survive. A replaced multi-line object literal arrives as
 * several `-` lines then several `+` lines, so pairing the last `-` with the
 * first `+` invents pairs that never existed — that is how `text-emerald-600`
 * once "became" `text-slate-400`. And a file boundary between two hunks looks
 * exactly like a hunk boundary, so the block has to end there too.
 *
 * Utilities are found by pattern rather than by splitting on whitespace: the
 * first class in an attribute arrives as `class="text-slate-700"`, and a split
 * leaves the quote and the attribute name glued to it.
 */
export function colourPairs(diff: string, isRaw: (utility: string) => boolean): ColourPair[] {
  const pairs: ColourPair[] = [];
  let removed: string[] = [];
  let added: string[] = [];

  const flush = (): void => {
    if (removed.length === added.length) {
      removed.forEach((line, index) => {
        const before = [...line.matchAll(UTILITY)].map((match) => match[0]);
        const after = [...(added[index] ?? '').matchAll(UTILITY)].map((match) => match[0]);
        if (before.length === 0 || before.length !== after.length) {
          return;
        }
        before.forEach((from, position) => {
          const to = after[position];
          if (from !== to && to !== undefined && isRaw(from)) {
            pairs.push({ from, to });
          }
        });
      });
    }
    removed = [];
    added = [];
  };

  for (const line of diff.split('\n')) {
    // A file boundary ends the block: without this the last block of one file
    // pairs with the first block of the next whenever the line counts agree.
    if (line.startsWith('diff ') || line.startsWith('index ') || line.startsWith('---') || line.startsWith('+++')) {
      flush();
      continue;
    }
    if (line.startsWith('@@')) {
      flush();
      continue;
    }
    if (line.startsWith('-')) {
      removed.push(line.slice(1).trim());
      continue;
    }
    if (line.startsWith('+')) {
      added.push(line.slice(1).trim());
      continue;
    }
    flush();
  }
  flush();

  return pairs;
}

/** Resolve each pair on both sides. */
export function comparePairs(
  baseCss: string,
  headCss: string,
  pairs: readonly ColourPair[],
): PairVerdict[] {
  const before = lightProperties(baseCss);
  const after = lightProperties(headCss);

  return pairs.map((pair) => {
    const from = declarationOf(baseCss, pair.from);
    const to = declarationOf(headCss, pair.to);
    return {
      ...pair,
      before: from === null ? null : resolveValue(from, before),
      after: to === null ? null : resolveValue(to, after),
    };
  });
}
