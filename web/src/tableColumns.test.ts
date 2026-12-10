import { describe, expect, it } from 'vitest';

import { ITEM_COLUMNS, LOCATION_COLUMNS, USER_COLUMNS } from './tableColumns';

/*
  A wide table's header and its rows are two separate grids, so they align only
  when every track is fixed or fractional. An intrinsic track is sized from the
  cell's own content, and a header cell is never as wide as the buttons under
  it: the `1fr` track absorbs the difference and the columns to its right shift.
  That is the bug this pins, so a template that reintroduces `auto` fails here
  rather than in a screenshot of the locations screen.
*/

/** The track list a `grid-cols` arbitrary value spells, split on its top-level separators. */
function tracks(utility: string): string[] {
  const match = /^lg:grid-cols-\[(.*)\]$/.exec(utility);
  if (match === null || match[1] === undefined) {
    throw new Error(`not a whole grid template: ${utility}`);
  }

  const found: string[] = [];
  let depth = 0;
  let current = '';
  for (const character of match[1]) {
    if (character === '(') {
      depth += 1;
    } else if (character === ')') {
      depth -= 1;
    }

    // Tailwind's arbitrary-value syntax separates tracks with `_` rather than a
    // space, so that is the separator a template here actually carries.
    if ((character === '_' || character === ',') && depth === 0) {
      found.push(current.trim());
      current = '';
      continue;
    }
    current += character;
  }
  found.push(current.trim());

  return found;
}

const TEMPLATES: readonly [string, string][] = [
  ['items', ITEM_COLUMNS],
  ['locations', LOCATION_COLUMNS],
  ['users', USER_COLUMNS],
];

describe('table columns', () => {
  it.each(TEMPLATES)('%s starts with a collapsible name column', (_screen, columns) => {
    expect(tracks(columns)[0]).toBe('minmax(0,1fr)');
  });

  it.each(TEMPLATES)('%s sizes every track from the grid, never from a cell', (_screen, columns) => {
    const intrinsic = tracks(columns).filter((track) =>
      /^(auto|min-content|max-content|fit-content|fit-content\(.*\))$/.test(track),
    );

    expect(intrinsic).toEqual([]);
  });

  it.each(TEMPLATES)('%s ends in a track wide enough for the row buttons', (_screen, columns) => {
    expect(tracks(columns).at(-1)).toMatch(/^\d+(\.\d+)?rem$/);
  });
});
