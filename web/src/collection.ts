import { computed, ref, shallowRef, watch, type ComputedRef, type Ref } from 'vue';

import { cursorOf, type CollectionQuery, type Page } from './api';

/** How many rows a page carries; the API defaults to 10 and caps at 100. */
const PAGE_SIZE = 10;

/** How long the search box must be quiet before a read is issued. */
const SEARCH_DEBOUNCE_MS = 250;

/** The neighbouring pages this one names; an absent one is a disabled button. */
export interface Cursors {
  next?: string;
  prev?: string;
}

/**
 * One paged collection: the rows, the cursors of the pages either side, the
 * filter and the selection, plus the commands a template calls. Everything the
 * three list screens share lives here, so a paging rule is written once.
 */
export interface Collection<Row extends { id: string }, Sort extends string> {
  readonly rows: Ref<Row[]>;
  readonly loading: Ref<boolean>;
  readonly failure: Ref<string>;
  readonly cursors: Ref<Cursors>;
  readonly search: Ref<string>;
  readonly selected: Ref<string[]>;
  readonly allSelected: ComputedRef<boolean>;
  /** Reads the page the cursor names, stepping back if it emptied. */
  readonly load: () => Promise<void>;
  /** Sorts by a column, reversing the order when it is already the sorted one. */
  readonly sortBy: (field: Sort) => void;
  /** The arrow a sorted column header shows; empty for an unsorted column. */
  readonly sortMark: (field: Sort) => string;
  /** Reads the page a neighbour link names; an absent one does nothing. */
  readonly goTo: (cursor: string | undefined) => void;
  readonly toggleAll: () => void;
  readonly toggleOne: (id: string) => void;
  /** Stops the search watcher and the debounce it owns. */
  readonly dispose: () => void;
}

/** What a collection is built from: the read, the starting order, the wording. */
export interface CollectionOptions<Row extends { id: string }, Sort extends string> {
  /** The resource's own list function; the module never imports one. */
  readonly read: (query: CollectionQuery<Sort>) => Promise<Page<Row>>;
  readonly initialSort: Sort;
  /** Localizes a failed read, so the module holds no `vue-i18n`. */
  readonly messageOf: (failure: unknown) => string;
}

/**
 * Builds one paged collection as a closure. It registers no lifecycle hook:
 * the screen calls `load` on mount and `dispose` on unmount, so the rules are
 * provable without mounting a component.
 */
export function createCollection<Row extends { id: string }, Sort extends string>(
  options: CollectionOptions<Row, Sort>,
): Collection<Row, Sort> {
  // Shallow on purpose: a page replaces the array wholesale, and `ref` would
  // type the value through `UnwrapRef`, which a generic row type does not
  // survive.
  const rows = shallowRef<Row[]>([]);
  const loading = ref(false);
  const failure = ref('');
  const cursors = ref<Cursors>({});
  const search = ref('');
  const selected = ref<string[]>([]);
  const sort = ref<Sort>(options.initialSort);
  const direction = ref<'asc' | 'desc'>('asc');

  const allSelected = computed(
    () => rows.value.length > 0 && rows.value.every((row) => selected.value.includes(row.id)),
  );

  /** The cursor this page was read at, so a reload re-reads the same page. */
  let cursor: string | undefined;
  let searchTimer: ReturnType<typeof setTimeout> | null = null;
  // Which load a response belongs to, so a slow one cannot land after
  // a newer one and repaint the screen with another query's rows.
  let latestLoad = 0;

  async function load(): Promise<void> {
    loading.value = true;
    failure.value = '';

    const request = ++latestLoad;
    const resumed = cursor;
    const previous = cursors.value.prev;

    try {
      const result = await options.read({
        q: search.value.trim(),
        sort: order(),
        limit: PAGE_SIZE,
        cursor,
      });
      if (request !== latestLoad) {
        return;
      }

      rows.value = result.items;
      cursors.value = { next: cursorOf(result.next), prev: cursorOf(result.prev) };
      selected.value = [];

      await recoverFromEmptyPage(resumed, previous, result.items.length);
    } catch (error) {
      if (request !== latestLoad) {
        return;
      }
      rows.value = [];
      failure.value = options.messageOf(error);
    } finally {
      if (request === latestLoad) {
        loading.value = false;
      }
    }
  }

  /**
   * A page can empty out under its cursor — another client deleted its rows —
   * and an empty page answers no links at all, so it has no way back of its own.
   * Such a load steps to the page before it, or to the first page when there is
   * none, rather than leaving the screen with no way out.
   */
  async function recoverFromEmptyPage(
    resumed: string | undefined,
    previous: string | undefined,
    count: number,
  ): Promise<void> {
    if (count > 0 || resumed === undefined) {
      return;
    }

    cursor = previous;
    await load();
  }

  /** The order as the API spells it: a "-" prefix descends. */
  function order(): CollectionQuery<Sort>['sort'] {
    return direction.value === 'desc' ? `-${sort.value}` : sort.value;
  }

  /** One column toggle: the same field reverses, a new one starts ascending. */
  function sortBy(field: Sort): void {
    if (sort.value === field) {
      direction.value = direction.value === 'asc' ? 'desc' : 'asc';
    } else {
      sort.value = field;
      direction.value = 'asc';
    }
    cursor = undefined;
    void load();
  }

  function sortMark(field: Sort): string {
    if (sort.value !== field) {
      return '';
    }
    return direction.value === 'asc' ? '↑' : '↓';
  }

  /** Reads the page a link points at; an absent neighbour is a disabled button. */
  function goTo(link: string | undefined): void {
    if (link === undefined) {
      return;
    }
    cursor = link;
    void load();
  }

  function toggleAll(): void {
    selected.value = allSelected.value ? [] : rows.value.map((row) => row.id);
  }

  function toggleOne(id: string): void {
    selected.value = selected.value.includes(id)
      ? selected.value.filter((selectedID) => selectedID !== id)
      : [...selected.value, id];
  }

  const stopSearch = watch(search, () => {
    // A response already in flight belongs to the filter the box just replaced:
    // dropping its generation keeps its rows and cursor links off the screen
    // while the debounced read for the new filter is still to come.
    latestLoad += 1;

    // The cursor names the filter it was built for, so it stops being usable the
    // moment the box changes: clearing it here also disables Next and Previous
    // until the debounced read answers.
    cursor = undefined;
    cursors.value = {};

    if (searchTimer !== null) {
      clearTimeout(searchTimer);
    }
    searchTimer = setTimeout(() => {
      searchTimer = null;
      void load();
    }, SEARCH_DEBOUNCE_MS);
  });

  function dispose(): void {
    stopSearch();
    if (searchTimer !== null) {
      clearTimeout(searchTimer);
      searchTimer = null;
    }
  }

  return {
    rows,
    loading,
    failure,
    cursors,
    search,
    selected,
    allSelected,
    load,
    sortBy,
    sortMark,
    goTo,
    toggleAll,
    toggleOne,
    dispose,
  };
}
