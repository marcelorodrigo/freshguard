import { describe, expect, it } from 'vitest';

import html from '../index.html?raw';
import { THEMES, THEME_STORAGE_KEY } from './theme';

/**
 * The shipped document is the one file the theme module cannot reach: the script
 * in `<head>` runs before any module is parsed, so it repeats the storage key and
 * the scheme literals by hand. This test is the agreement between the two.
 */

/** The document up to `</head>`; a renamed tag fails here, not in a green test. */
function headOf(document: string): string {
  const end = document.indexOf('</head>');

  if (end === -1) {
    throw new Error('web/index.html has no </head>');
  }

  return document.slice(0, end);
}

const head = headOf(html);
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
