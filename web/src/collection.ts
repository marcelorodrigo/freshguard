import { computed, ref, shallowRef, watch, type ComputedRef, type Ref } from 'vue';

import { ApiError, cursorOf, type CollectionQuery, type Page, type PageQuery } from './api';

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
 * The collection a page is a window on: the search and the exact filters
 * beside it, plus the order. The cursor is not part of it — it names a position
 * within this collection, and it stops being usable the moment this changes.
 */
export interface CollectionState<Sort extends string, Filter extends string = string> {
  readonly q: string;
  readonly sort: Sort;
  readonly desc: boolean;
  readonly filters: Readonly<Partial<Record<Filter, string>>>;
}

/** One of the orders a collection offers: a field and the direction it runs. */
export type SortOrder<Sort extends string> = Sort | `-${Sort}`;

/** The fields and filters a screen's URL can name, in the order it lists them. */
export interface CollectionURLRules<Sort extends string, Filter extends string = string> {
  readonly sorts: readonly Sort[];
  readonly initialSort: Sort;
  /** The exact filter parameters the screen offers. */
  readonly filters: readonly Filter[];
}

/** Whether a failure is the API refusing the cursor this read resumed from. */
function recoverableCursor(error: unknown, resumed: string | undefined): boolean {
  if (resumed === undefined || !(error instanceof ApiError)) {
    return false;
  }

  return error.violations.some((violation) => violation.field === 'cursor');
}

/** A collection state plus the page it is showing, which is what a URL names. */
export interface CollectionURLState<Sort extends string, Filter extends string = string>
  extends CollectionState<Sort, Filter> {
  readonly cursor?: string;
}

/** One URL query value as a string; anything else names nothing. */
function queryText(query: Readonly<Record<string, unknown>>, name: string): string {
  const value = query[name];

  return typeof value === 'string' ? value : '';
}

/**
 * Reads a collection's state from a URL query. The `sort` grammar is the API's
 * — a `-` prefix descends — and the legacy `dir` parameter the Android digest
 * still writes is folded into it, so `?sort=earliest_expiration&dir=asc` and
 * `?sort=earliest_expiration` mean the same thing. An unknown sort key falls
 * back to the screen's initial order rather than being forwarded.
 */
export function readCollectionState<Sort extends string, Filter extends string = string>(
  query: Readonly<Record<string, unknown>>,
  rules: CollectionURLRules<Sort, Filter>,
): CollectionURLState<Sort, Filter> {
  const [requested = ''] = queryText(query, 'sort').split(',');
  const signless = requested.trim().replace(/^[+-]/, '');
  const field = rules.sorts.find((candidate) => candidate === signless) ?? rules.initialSort;
  const known = field === signless;

  let desc = known && requested.trim().startsWith('-');
  const dir = queryText(query, 'dir').trim().toLowerCase();
  if (known && dir === 'asc') {
    desc = false;
  }
  if (known && dir === 'desc') {
    desc = true;
  }

  const filters: Partial<Record<Filter, string>> = {};
  for (const name of rules.filters) {
    const value = queryText(query, name).trim();
    if (value !== '') {
      filters[name] = value;
    }
  }

  const cursor = queryText(query, 'cursor').trim();

  return {
    q: queryText(query, 'q').trim(),
    sort: field,
    desc,
    filters,
    ...(cursor === '' ? {} : { cursor }),
  };
}

/**
 * Writes a collection state back as query parameters, in the API's spelling:
 * a descending order carries the `-` prefix, empty values are absent, and the
 * legacy `dir` is never written. This is what makes a link canonical.
 */
export function writeCollectionState<Sort extends string, Filter extends string = string>(
  state: CollectionState<Sort, Filter> & { cursor?: string },
): Record<string, string> {
  const params: Record<string, string> = {};

  if (state.q !== '') {
    params.q = state.q;
  }
  params.sort = state.desc ? `-${state.sort}` : state.sort;
  for (const name of Object.keys(state.filters) as Filter[]) {
    const value = state.filters[name];
    if (value !== undefined && value !== '') {
      params[name] = value;
    }
  }
  if (state.cursor !== undefined && state.cursor !== '') {
    params.cursor = state.cursor;
  }

  return params;
}

/**
 * One paged collection: the rows, the cursors of the pages either side, the
 * filter and the selection, plus the commands a template calls. Everything the
 * three list screens share lives here, so a paging rule is written once.
 */
export interface Collection<Row extends { id: string }, Sort extends string, Filter extends string = string> {
  readonly rows: Ref<Row[]>;
  readonly loading: Ref<boolean>;
  readonly failure: Ref<string>;
  readonly cursors: Ref<Cursors>;
  readonly search: Ref<string>;
  readonly sort: Ref<Sort>;
  readonly descending: ComputedRef<boolean>;
  readonly filters: Ref<Partial<Record<Filter, string>>>;
  /**
   * True when the API refused a cursor and the collection fell back to the
   * first page. A stale bookmark is not an error screen; the screen says the
   * page is gone and shows the first one.
   */
  readonly staleCursor: Ref<boolean>;
  readonly selected: Ref<string[]>;
  readonly allSelected: ComputedRef<boolean>;
  /** Reads the page the cursor names, stepping back if it emptied. */
  readonly load: () => Promise<void>;
  /** Sorts by a column, reversing the order when it is already the sorted one. */
  readonly sortBy: (field: Sort) => void;
  /** Takes one of the collection's orders, in either direction. */
  readonly setSort: (order: SortOrder<Sort>) => void;
  /** Narrows the collection by one exact filter; an empty value clears it. */
  readonly setFilter: (name: Filter, value: string) => void;
  /**
   * Adopts a whole collection state, such as the one a URL names: the search,
   * the order, the filters and the cursor, read once. It notifies no callback,
   * because the caller is the URL it came from.
   */
  readonly applyState: (
    state: CollectionState<Sort, Filter> & { cursor?: string },
  ) => void;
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
export interface CollectionOptions<Row extends { id: string }, Sort extends string, Filter extends string = string> {
  /** The resource's own list function; the module never imports one. */
  readonly read: (query: CollectionQuery<Sort>) => Promise<Page<Row>>;
  readonly initialSort: Sort;
  /** Localizes a failed read, so the module holds no `vue-i18n`. */
  readonly messageOf: (failure: unknown) => string;
  /** Told when the search, the order or a filter changes, so a screen can put it in its URL. */
  readonly onChange?: (state: CollectionState<Sort, Filter>) => void;
  /** Told when a page is read, so a screen can put its cursor in its URL. */
  readonly onPage?: (cursor: string | undefined) => void;
}

/**
 * Builds one paged collection as a closure. It registers no lifecycle hook:
 * the screen calls `load` on mount and `dispose` on unmount, so the rules are
 * provable without mounting a component.
 */
export function createCollection<Row extends { id: string }, Sort extends string, Filter extends string = string>(
  options: CollectionOptions<Row, Sort, Filter>,
): Collection<Row, Sort, Filter> {
  // Shallow on purpose: a page replaces the array wholesale, and `ref` would
  // type the value through `UnwrapRef`, which a generic row type does not
  // survive.
  const rows = shallowRef<Row[]>([]);
  const loading = ref(false);
  const failure = ref('');
  const cursors = ref<Cursors>({});
  const search = ref('');
  const selected = ref<string[]>([]);
  const sort = ref(options.initialSort) as Ref<Sort>;
  const direction = ref<'asc' | 'desc'>('asc');
  const filters = ref({}) as Ref<Partial<Record<Filter, string>>>;
  const staleCursor = ref(false);

  const allSelected = computed(
    () => rows.value.length > 0 && rows.value.every((row) => selected.value.includes(row.id)),
  );

  /** The cursor this page was read at, so a reload re-reads the same page. */
  let cursor: string | undefined;
  let searchTimer: ReturnType<typeof setTimeout> | null = null;
  // Set while `applyState` writes the fields, so the search watcher does not
  // schedule the read that `applyState` is about to issue itself.
  let applying = false;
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
        filters: { ...filters.value },
        limit: PAGE_SIZE,
        cursor,
      });
      if (request !== latestLoad) {
        return;
      }

      rows.value = result.items;
      if (resumed !== undefined) {
        // A cursor alone names the collection it resumes; its page is the only
        // place the filters behind it are spelled out.
        adoptAnswered(result.query);
      }
      cursors.value = { next: cursorOf(result.next), prev: cursorOf(result.prev) };
      selected.value = [];

      await recoverFromEmptyPage(resumed, previous, result.items.length);
    } catch (error) {
      if (request !== latestLoad) {
        return;
      }
      if (recoverableCursor(error, resumed)) {
        // A cursor built for another collection, or one that no longer decodes:
        // drop it, say so and read the first page rather than fail the screen.
        cursor = undefined;
        cursors.value = {};
        staleCursor.value = true;
        options.onPage?.(undefined);
        await load();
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
   * Takes the collection the page answered. A cursor alone names the filters it
   * was built for, so the screen adopts them: the rows and the chips that say
   * how they were narrowed must never disagree, and the next read keeps them.
   */
  function adoptAnswered(query: PageQuery): void {
    const answered: Partial<Record<Filter, string>> = {};
    for (const [name, value] of Object.entries(query.filters ?? {})) {
      answered[name as Filter] = value;
    }

    applying = true;
    // Add-only: a request naming a filter the cursor did not carry is refused by
    // the API, so the answer can only extend what the URL already named.
    filters.value = { ...answered, ...filters.value };
    if (search.value.trim() === '') {
      search.value = query.q ?? '';
    }
    applying = false;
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
    options.onPage?.(cursor);
    await load();
  }

  /** The order as the API spells it: a "-" prefix descends. */
  function order(): CollectionQuery<Sort>['sort'] {
    return direction.value === 'desc' ? `-${sort.value}` : sort.value;
  }

  /** One column toggle: the same field reverses, a new one starts ascending. */
  function sortBy(field: Sort): void {
    setSort(
      sort.value === field && direction.value === 'asc' ? `-${field}` : field,
    );
  }

  /** Takes one of the six orders the sort control offers. */
  function setSort(next: SortOrder<Sort>): void {
    const desc = next.startsWith('-');
    const field = (desc ? next.slice(1) : next) as Sort;

    sort.value = field;
    direction.value = desc ? 'desc' : 'asc';
    changed();
    void load();
  }

  /** Narrows by one exact filter; an empty value removes it. */
  function setFilter(name: Filter, value: string): void {
    const current: Partial<Record<Filter, string>> = { ...filters.value };
    const trimmed = value.trim();

    if (trimmed === '') {
      delete current[name];
    } else {
      current[name] = trimmed;
    }

    filters.value = current;
    changed();
    void load();
  }

  /**
   * A change to the collection itself — the search, the order, a filter —
   * invalidates the cursor and the page it named. The read is issued at once,
   * except for the search, which is debounced by its watcher.
   */
  function changed(): void {
    latestLoad += 1;
    cursor = undefined;
    cursors.value = {};
    selected.value = [];
    staleCursor.value = false;
    options.onChange?.(state());
    options.onPage?.(undefined);

    if (searchTimer !== null) {
      clearTimeout(searchTimer);
      searchTimer = null;
    }
  }

  /** The collection this screen is showing. */
  function state(): CollectionState<Sort, Filter> {
    return {
      q: search.value.trim(),
      sort: sort.value,
      desc: direction.value === 'desc',
      filters: { ...filters.value },
    };
  }

  /** Adopts a whole collection state, reading its page exactly once. */
  function applyState(next: CollectionState<Sort, Filter> & { cursor?: string }): void {
    applying = true;
    search.value = next.q;
    sort.value = next.sort;
    direction.value = next.desc ? 'desc' : 'asc';
    filters.value = { ...next.filters };
    applying = false;

    latestLoad += 1;
    cursor = next.cursor;
    cursors.value = {};
    staleCursor.value = false;
    selected.value = [];

    if (searchTimer !== null) {
      clearTimeout(searchTimer);
      searchTimer = null;
    }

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
    selected.value = [];
    staleCursor.value = false;
    options.onPage?.(cursor);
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

  // Synchronous so a state applied whole suppresses the debounced read it would
  // otherwise schedule on top of its own.
  const stopSearch = watch(
    search,
    () => {
      if (applying) {
        return;
      }

      // A response already in flight belongs to the filter the box just
      // replaced: dropping its generation keeps its rows and cursor links off
      // the screen while the debounced read for the new filter is still to come.
      changed();
      searchTimer = setTimeout(() => {
        searchTimer = null;
        void load();
      }, SEARCH_DEBOUNCE_MS);
    },
    { flush: 'sync' },
  );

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
    sort,
    descending: computed(() => direction.value === 'desc'),
    filters,
    staleCursor,
    selected,
    allSelected,
    load,
    sortBy,
    setSort,
    setFilter,
    applyState,
    sortMark,
    goTo,
    toggleAll,
    toggleOne,
    dispose,
  };
}
