import { ref } from 'vue';
import { describe, expect, it } from 'vitest';

import {
  SELECT_COLUMN_WIDTH,
  useSelectionColumns,
  withSelectionColumn,
  type TableColumn,
} from './dataTable';

const columns: readonly TableColumn[] = [
  { key: 'name', label: 'Name' },
  { key: 'actions', label: 'Actions', width: '6rem', align: 'right' },
];

describe('withSelectionColumn', () => {
  it('leaves the columns untouched when selection is not the mode', () => {
    expect(withSelectionColumn(columns, 'Select', false)).toEqual([...columns]);
  });

  it('puts a fixed-width checkbox column in front while selecting', () => {
    const widened = withSelectionColumn(columns, 'Select', true);

    expect(widened).toHaveLength(3);
    expect(widened[0]).toEqual({ key: 'select', label: 'Select', width: SELECT_COLUMN_WIDTH });
    expect(widened.slice(1)).toEqual([...columns]);
  });

  it('does not mutate the columns it is given', () => {
    const given: TableColumn[] = [...columns];
    withSelectionColumn(given, 'Select', true);

    expect(given).toHaveLength(2);
  });
});

describe('useSelectionColumns', () => {
  it('follows the selection mode it is given', () => {
    const selecting = ref(false);
    const columns = useSelectionColumns(
      selecting,
      () => 'Select',
      () => [{ key: 'name', label: 'Name' }],
    );

    expect(columns.value.map((column) => column.key)).toEqual(['name']);

    selecting.value = true;

    expect(columns.value.map((column) => column.key)).toEqual(['select', 'name']);
  });
});
