import { readFileSync, readdirSync } from 'node:fs';
import { dirname, join, relative } from 'node:path';
import { fileURLToPath } from 'node:url';

import { describe, expect, it } from 'vitest';

/*
  The component strategy from ADR 0006 is only a strategy while something keeps
  it: one behaviour layer, its layer stylesheet and never its palette, and no
  second hand-rolled ARIA composite beside the primitives the SDK already ships.
  Each rule below is one sentence of that record, so a new dependency or a
  rebuilt menu fails here rather than in review.

  Tests are excluded, as in `style.test.ts`: a fixture may spell a forbidden
  import or role out to prove the gate rejects it.
*/

/** The source tree this test guards, resolved from the test file itself. */
const SOURCE_ROOT = dirname(fileURLToPath(import.meta.url));

/** The layer the app builds on, and the icon set that goes with it: pinned, and nothing else. */
const LAYER = ['@lucide/vue', '@ui-sdk/core', '@ui-sdk/vue'];

/** The primitive libraries the record rejects; carrying any of them is a second standard. */
const REJECTED = ['reka-ui', '@headlessui/vue', '@ark-ui/vue', 'primevue', 'vuetify'];

/** A role only a component library should author, listed once so the gate reads as the rule. */
const HAND_WRITTEN_ROLE =
  /\brole="(?:alertdialog|combobox|dialog|listbox|menu|menubar|radiogroup|slider|switch|tablist|toolbar|tree)"/;

/** The deprecated Lucide package name, which `@lucide/vue` replaced. */
const DEAD_ICON_PACKAGE = /lucide-vue-next/;

/** The SDK's optional default look, whose palette is keyed to the OS and not to our tokens. */
const SDK_PALETTE = /@ui-sdk\/core\/(?:dist\/)?web\.css/;

type SourceFile = { path: string; text: string };

function sourceFiles(directory: string): SourceFile[] {
  return readdirSync(directory, { withFileTypes: true }).flatMap((entry) => {
    const path = join(directory, entry.name);
    if (entry.isDirectory()) {
      return sourceFiles(path);
    }
    if (entry.name.endsWith('.test.ts') || !/\.(?:ts|vue)$/.test(entry.name)) {
      return [];
    }
    return [{ path, text: readFileSync(path, 'utf8') }];
  });
}

/** `path:line: text` for every source line matching `pattern`. */
function offendingLines(pattern: RegExp): string[] {
  return sourceFiles(SOURCE_ROOT)
    .filter((file) => file.path !== fileURLToPath(import.meta.url))
    .flatMap((file) =>
      file.text
        .split('\n')
        .map((text, index) => ({ text, number: index + 1 }))
        .filter(({ text }) => pattern.test(text))
        .map(({ text, number }) => `${relative(SOURCE_ROOT, file.path)}:${number}: ${text.trim()}`),
    );
}

const style = readFileSync(join(SOURCE_ROOT, 'style.css'), 'utf8');

const dependencies = JSON.parse(
  readFileSync(join(SOURCE_ROOT, '..', 'package.json'), 'utf8'),
) as { dependencies?: Record<string, string>; devDependencies?: Record<string, string> };

describe('component layer', () => {
  it('walks the tree it claims to guard', () => {
    const paths = sourceFiles(SOURCE_ROOT).map((file) => relative(SOURCE_ROOT, file.path));

    expect(paths).toEqual(
      expect.arrayContaining(['App.vue', 'components/ModalDialog.vue', 'views/ItemsListView.vue']),
    );
  });

  it('carries one primitive layer, pinned rather than floating', () => {
    const runtime = dependencies.dependencies ?? {};
    const dev = dependencies.devDependencies ?? {};

    for (const name of LAYER) {
      expect(runtime[name]).toMatch(/^\d+\.\d+\.\d+(?:-[\w.]+)?$/);
    }
    expect([...Object.keys(runtime), ...Object.keys(dev)].filter((name) => REJECTED.includes(name)))
      .toEqual([]);
  });

  it('declares the ui-sdk layer above Tailwind and never its palette', () => {
    const layerAt = style.indexOf('@import "@ui-sdk/core/layer.css"');
    const tailwindAt = style.indexOf('@import "tailwindcss"');

    expect(layerAt).toBeGreaterThanOrEqual(0);
    expect(tailwindAt).toBeGreaterThan(layerAt);
    expect(style).not.toMatch(SDK_PALETTE);
  });

  it.each([
    ['the SDK palette', 'import "@ui-sdk/core/web.css";', true],
    ['the layered SDK palette', '@import "@ui-sdk/core/web.css" layer(components);', true],
    ['the layer itself', 'import "@ui-sdk/core/layer.css";', false],
    ['a dialog part', 'import { Dialog } from "@ui-sdk/vue/dialog";', false],
  ])('reads %s: %s', (_name, line, caught) => {
    expect(SDK_PALETTE.test(line)).toBe(caught);
  });

  it('never imports the OS-keyed palette', () => {
    expect(offendingLines(SDK_PALETTE)).toEqual([]);
  });

  it.each([
    ['<div role="dialog">', true],
    ['<ul role="listbox">', true],
    ['<div role="alert">', false],
    ['<p role="status">', false],
  ])('reads %s as a hand-written composite: %s', (markup, caught) => {
    expect(HAND_WRITTEN_ROLE.test(markup)).toBe(caught);
  });

  it('leaves the ARIA composites to the component layer', () => {
    expect(offendingLines(HAND_WRITTEN_ROLE)).toEqual([]);
  });

  it('never names the retired icon package', () => {
    expect(offendingLines(DEAD_ICON_PACKAGE)).toEqual([]);
  });
});
