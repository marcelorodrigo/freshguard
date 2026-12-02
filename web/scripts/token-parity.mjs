#!/usr/bin/env node
/**
 * Did the sweep change what the light scheme paints?
 *
 * Builds the CSS twice — once from `--base` (default `master`), once from the
 * working tree — then resolves every utility the diff renamed through the token
 * chain on each side and reports where they disagree. The claim this checks is
 * the one that makes a token sweep reviewable: *nothing changed*.
 *
 *     make token-parity            # against master
 *     make token-parity BASE=HEAD~3
 *
 * The comparison logic is in `web/src/tokenParity.ts` and pinned by its test;
 * this file is only the two builds and the report.
 *
 * The base build happens in a throwaway `git worktree` with `web/node_modules`
 * symlinked in, so neither the working tree nor `internal/web/dist` is touched.
 */
import { execFileSync } from 'node:child_process';
import { mkdirSync, mkdtempSync, readdirSync, readFileSync, rmSync, symlinkSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

import { colourPairs, comparePairs } from '../src/tokenParity.ts';

const ROOT = resolve(dirname(fileURLToPath(import.meta.url)), '../..');
const WEB = join(ROOT, 'web');

/** The palette families and shades a raw utility can name; anything else is a token. */
const PALETTE =
  'white|black|slate|gray|zinc|neutral|stone|mauve|olive|mist|taupe|red|orange|amber|yellow|lime|green|emerald|teal|cyan|sky|blue|indigo|violet|purple|fuchsia|pink|rose';
const RAW = new RegExp(
  `^(?:[a-z-]+:)?(?:bg|text|border|ring|divide|outline|placeholder|from|via|to|fill|stroke|decoration|caret|accent|shadow)-(?:${PALETTE})(?:-(?:50|[1-9]00|950))?(?:/\\d{1,3})?!?$`,
);

function git(args, options = {}) {
  return execFileSync('git', args, { cwd: ROOT, encoding: 'utf8', ...options });
}

/** Build the SPA at `directory` into `outDir` and return its stylesheet. */
function buildStylesheet(directory, outDir) {
  execFileSync('pnpm', ['exec', 'vite', 'build', '--outDir', outDir, '--emptyOutDir'], {
    cwd: directory,
    stdio: 'pipe',
  });
  const assets = join(outDir, 'assets');
  const css = readdirSync(assets).find((name) => name.endsWith('.css'));
  if (css === undefined) {
    throw new Error(`no stylesheet in ${assets}`);
  }
  return readFileSync(join(assets, css), 'utf8');
}

const base = process.argv.includes('--base')
  ? process.argv[process.argv.indexOf('--base') + 1]
  : 'master';
if (base === undefined) {
  console.error('usage: token-parity.mjs [--base <ref>]');
  process.exit(2);
}

const scratch = mkdtempSync(join(tmpdir(), 'freshguard-parity-'));
const checkout = join(scratch, 'base');

try {
  git(['worktree', 'add', '--detach', checkout, base]);
  symlinkSync(join(WEB, 'node_modules'), join(checkout, 'web', 'node_modules'), 'dir');
  mkdirSync(join(scratch, 'head'));

  const baseCss = buildStylesheet(join(checkout, 'web'), join(scratch, 'base-dist'));
  const headCss = buildStylesheet(WEB, join(scratch, 'head'));

  const diff = git(['diff', '-U0', base, '--', 'web/src/**/*.vue']);
  const pairs = colourPairs(diff, (utility) => RAW.test(utility));

  if (pairs.length === 0) {
    console.error(`no renamed palette utility between ${base} and the working tree — nothing to prove`);
    process.exit(1);
  }

  const verdicts = comparePairs(baseCss, headCss, pairs);
  const changed = verdicts.filter(
    (verdict) => verdict.before === null || verdict.after === null || verdict.before !== verdict.after,
  );

  for (const verdict of verdicts) {
    const mark = changed.includes(verdict) ? 'DIFF' : 'same';
    console.log(`${mark}  ${verdict.from} -> ${verdict.to}  ${verdict.before} -> ${verdict.after}`);
  }
  console.log(`\n${verdicts.length - changed.length}/${verdicts.length} pairs paint the same colour`);

  if (changed.length > 0) {
    console.error(`${changed.length} pair(s) changed the light scheme`);
    process.exit(1);
  }
} finally {
  try {
    git(['worktree', 'remove', '--force', checkout]);
  } catch {
    // A half-built worktree is still worth deleting; the rm below handles it.
  }
  rmSync(scratch, { recursive: true, force: true });
}
