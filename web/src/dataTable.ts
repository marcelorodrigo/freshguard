/**
 * The column shape every list screen hands to `DataTable` (ADR 0009).
 *
 * A column is a header label and, optionally, a fixed track width and a right
 * alignment. Widths are `CSS` lengths because they become `<col>` widths under
 * `table-layout: fixed`; a column without one absorbs the remaining space, so
 * exactly one column per table should omit it.
 */
export interface TableColumn {
  label: string;
  width?: string;
  align?: 'left' | 'right';
}

/** The track the checkbox column takes while selection is the mode. */
export const SELECT_COLUMN_WIDTH = '4.75rem';

/**
 * The table's columns, with the checkbox column in front while selecting.
 *
 * Selection is a mode (ADR 0004 §12), so normal mode carries no checkbox
 * column and no dead width; the column appears when the mode does. One owner
 * for that rule, since every screen with a selection mode spells it the same.
 */
export function withSelectionColumn(
  columns: readonly TableColumn[],
  selectLabel: string,
  selecting: boolean,
): TableColumn[] {
  if (!selecting) {
    return [...columns];
  }

  return [{ label: selectLabel, width: SELECT_COLUMN_WIDTH }, ...columns];
}
