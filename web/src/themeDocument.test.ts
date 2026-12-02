import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';

import { describe, expect, it } from 'vitest';

import { THEMES, THEME_STORAGE_KEY } from './theme';

/**
 * The shipped document is the one file the theme module cannot reach: the script
 * in `<head>` runs before any module is parsed, so it repeats the storage key and
 * the scheme literals by hand. This test is the agreement between the two.
 */
// Vitest runs with `web/` as its root, so this is the document Vite ships.
const html = readFileSync(resolve(process.cwd(), 'index.html'), 'utf8');

const head = html.slice(0, html.indexOf('</head>'));
const inline = /<script>([\s\S]*?)<\/script>/.exec(head)?.[1] ?? '';

describe('web/index.html theme script', () => {
  it('runs in the head, before the module that mounts the app', () => {
    expect(inline).not.toBe('');
    expect(head.indexOf('<script>')).toBeLessThan(html.indexOf('type="module"'));
  });

  it('reads the same storage key the module writes', () => {
    expect(inline).toContain(THEME_STORAGE_KEY);
  });

  it('compares against the same preference literals the module knows', () => {
    for (const theme of THEMES) {
      expect(inline).toMatch(new RegExp(`['"]${theme}['"]`));
    }
  });
});
