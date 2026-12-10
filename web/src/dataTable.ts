import { computed, type ComputedRef, type Ref } from 'vue';

/**
 * The column shape every list screen hands to `DataTable` (ADR 0009).
 *
 * `key` identifies the column for `v-for` and for one screen's own reasoning
 * about its tracks; `label` is the header text, which labelled card cells reuse
 * as their visible label below `lg` — keeping the two in step is the screens'
 * convention, not something this type enforces. `width` becomes a `<col>` width under `table-layout: fixed`, so
 * a column without one absorbs the remaining space — exactly one per table
 * should omit it. `align` only moves the header, since a cell's content aligns
 * itself.
 */
export interface TableColumn {
  key: string;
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

  return [{ key: 'select', label: selectLabel, width: SELECT_COLUMN_WIDTH }, ...columns];
}

/**
 * The columns of a screen with a selection mode, as a live ref.
 *
 * Both callers would otherwise spell `computed(() => withSelectionColumn(…))`
 * around their own list — the same wrapper twice, differing only in the
 * literals the detector normalises away, which is duplication of shape rather
 * than of meaning. The list and the label stay with the screen; the wrapper
 * has one owner.
 */
export function useSelectionColumns(
  selecting: Readonly<Ref<boolean>>,
  selectLabel: () => string,
  columns: () => readonly TableColumn[],
): ComputedRef<TableColumn[]> {
  return computed(() => withSelectionColumn(columns(), selectLabel(), selecting.value));
}
