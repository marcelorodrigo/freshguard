import { nextTick } from 'vue';
import { afterEach, describe, expect, it, vi } from 'vitest';

import { ApiError, type CollectionQuery, type Page } from './api';
import {
  createCollection,
  readCollectionState,
  writeCollectionState,
  type Collection,
  type CollectionState,
} from './collection';

interface Row {
  id: string;
  name: string;
}

type Sort = 'name' | 'created_at';

const NEXT_PAGE = 'http://example.com/api/rows?cursor=next-page&limit=10&sort=name';
const BACK = 'http://example.com/api/rows?cursor=back&limit=10&sort=name';

function makeRow(id: string, name = id): Row {
  return { id, name };
}

/** One page of a collection, with links that resume at a cursor. */
function page(rows: Row[], links: { next?: string; prev?: string } = {}): Page<Row> {
  return {
    items: rows,
    self: 'http://example.com/api/rows?limit=10&sort=name',
    first: 'http://example.com/api/rows?limit=10&sort=name',
    prev: links.prev,
    next: links.next,
    last: 'http://example.com/api/rows?limit=10&sort=name',
    query: { sort: 'name' },
  };
}

type Read = (query: CollectionQuery<Sort>) => Promise<Page<Row>>;

function create(read: Read): Collection<Row, Sort> {
  return createCollection<Row, Sort>({
    read,
    initialSort: 'name',
    messageOf: (failure) => `failed: ${String(failure)}`,
  });
}

/** A read that answers only when the test says so, for out-of-order arrivals. */
function deferred(): {
  promise: Promise<Page<Row>>;
  settle: (value: Page<Row>) => void;
  fail: (reason: Error) => void;
} {
  let settle: (value: Page<Row>) => void = () => {};
  let fail: (reason: Error) => void = () => {};
  const promise = new Promise<Page<Row>>((resolve, reject) => {
    settle = resolve;
    fail = reject;
  });

  return { promise, settle, fail };
}

afterEach(() => {
  vi.useRealTimers();
});

describe('createCollection', () => {
  it('reads the first page on load', async () => {
    const read = vi.fn<Read>().mockResolvedValue(page([makeRow('a')]));
    const collection = create(read);

    expect(collection.rows.value).toEqual([]);
    expect(collection.loading.value).toBe(false);

    await collection.load();

    expect(read).toHaveBeenCalledWith({
      q: '',
      sort: 'name',
      filters: {},
      limit: 10,
      cursor: undefined,
    });
    expect(collection.rows.value).toEqual([makeRow('a')]);
    expect(collection.loading.value).toBe(false);
    expect(collection.failure.value).toBe('');

    collection.dispose();
  });

  it('steps to the neighbouring page by the cursor its link names', async () => {
    const read = vi.fn<Read>(async (query) => {
      if (query.cursor === 'next-page') {
        return page([makeRow('b')], { prev: BACK });
      }
      return page([makeRow('a')], { next: NEXT_PAGE });
    });
    const collection = create(read);
    await collection.load();

    expect(collection.cursors.value).toEqual({
      next: 'next-page',
      prev: undefined,
    });

    collection.goTo(collection.cursors.value.next);
    await vi.waitFor(() => expect(collection.rows.value).toEqual([makeRow('b')]));

    expect(read).toHaveBeenLastCalledWith(expect.objectContaining({ cursor: 'next-page' }));
    expect(collection.cursors.value).toEqual({ next: undefined, prev: 'back' });

    collection.goTo(collection.cursors.value.prev);
    await vi.waitFor(() =>
      expect(read).toHaveBeenLastCalledWith(expect.objectContaining({ cursor: 'back' })),
    );

    collection.dispose();
  });

  it('offers no cursor for a neighbour the page does not name', async () => {
    const read = vi.fn<Read>().mockResolvedValue(page([makeRow('a')]));
    const collection = create(read);
    await collection.load();

    expect(collection.cursors.value.prev).toBeUndefined();
    expect(collection.cursors.value.next).toBeUndefined();

    // An absent neighbour is a disabled button: asking for it reads nothing.
    collection.goTo(collection.cursors.value.next);
    await nextTick();
    expect(read).toHaveBeenCalledTimes(1);

    collection.dispose();
  });

  it('reads once after a pause in typing, not once per keystroke', async () => {
    vi.useFakeTimers();
    const read = vi.fn<Read>().mockResolvedValue(page([makeRow('a')]));
    const collection = create(read);
    await collection.load();

    collection.search.value = 'm';
    await nextTick();
    await vi.advanceTimersByTimeAsync(100);

    // The second edit lands while the first timer is still pending, so it must
    // restart the pause rather than leave the first one to fire.
    collection.search.value = 'mil';
    await nextTick();

    await vi.advanceTimersByTimeAsync(149);
    expect(read).toHaveBeenCalledTimes(1);

    // The first timer's deadline passes in silence: that edit was replaced.
    await vi.advanceTimersByTimeAsync(1);
    expect(read).toHaveBeenCalledTimes(1);

    await vi.advanceTimersByTimeAsync(100);
    expect(read).toHaveBeenCalledTimes(2);
    expect(read).toHaveBeenLastCalledWith(expect.objectContaining({ q: 'mil' }));

    collection.dispose();
  });

  it('drops the cursor and its links the moment the filter changes', async () => {
    vi.useFakeTimers();
    const read = vi.fn<Read>().mockResolvedValue(page([makeRow('a')], { next: NEXT_PAGE }));
    const collection = create(read);
    await collection.load();
    expect(collection.cursors.value.next).toBe('next-page');

    collection.search.value = 'milk';
    await nextTick();

    // The cursor names the filter it was built for, so next and previous are
    // gone before the debounced read can send it with the new one.
    expect(collection.cursors.value).toEqual({});

    collection.dispose();
  });

  it('ignores a response a newer load has replaced', async () => {
    const slow = deferred();
    const read = vi.fn<Read>().mockImplementationOnce(async () => slow.promise);
    read.mockResolvedValue(page([makeRow('new')]));
    const collection = create(read);

    const first = collection.load();
    collection.sortBy('created_at');
    await vi.waitFor(() => expect(collection.rows.value).toEqual([makeRow('new')]));

    // The replaced load lands last, carrying another query's rows and cursors.
    slow.settle(page([makeRow('stale')], { next: NEXT_PAGE }));
    await first;

    expect(collection.rows.value).toEqual([makeRow('new')]);
    expect(collection.cursors.value).toEqual({ next: undefined, prev: undefined });

    collection.dispose();
  });

  it('drops a response that belongs to a filter the box has replaced', async () => {
    vi.useFakeTimers();
    const slow = deferred();
    const read = vi.fn<Read>()
      .mockResolvedValueOnce(page([makeRow('kept')]))
      .mockImplementationOnce(async () => slow.promise)
      .mockResolvedValue(page([makeRow('fresh')]));
    const collection = create(read);
    await collection.load();

    // A read is still in flight when the box changes; the debounced read for
    // the new filter has not started yet.
    const stale = collection.load();
    collection.search.value = 'milk';
    await nextTick();

    slow.settle(page([makeRow('stale')], { next: NEXT_PAGE }));
    await stale;

    // Its rows and links belong to the old filter, so they never reach the
    // screen: Next would step into a page the box no longer asks for.
    expect(collection.rows.value).toEqual([makeRow('kept')]);
    expect(collection.cursors.value).toEqual({});
    // It is still reading, just not for the page that was dropped.
    expect(collection.loading.value).toBe(true);

    // The debounced read is the one that publishes the new filter's page.
    await vi.advanceTimersByTimeAsync(250);
    expect(read).toHaveBeenLastCalledWith(expect.objectContaining({ q: 'milk' }));
    expect(collection.rows.value).toEqual([makeRow('fresh')]);
    expect(collection.loading.value).toBe(false);

    collection.dispose();
  });

  it('keeps the newest rows when a replaced load fails', async () => {
    const slow = deferred();
    const read = vi.fn<Read>().mockImplementationOnce(async () => slow.promise);
    read.mockResolvedValue(page([makeRow('new')]));
    const collection = create(read);

    const first = collection.load();
    collection.sortBy('created_at');
    await vi.waitFor(() => expect(collection.rows.value).toEqual([makeRow('new')]));

    // The read this one replaced fails after the newer one landed; it must not
    // clear the rows the screen is showing.
    slow.fail(new Error('offline'));
    await first;

    expect(collection.rows.value).toEqual([makeRow('new')]);
    expect(collection.failure.value).toBe('');
    expect(collection.loading.value).toBe(false);

    collection.dispose();
  });

  it('steps back from a page that emptied under its cursor', async () => {
    const read = vi.fn<Read>(async (query) => {
      if (query.cursor === 'gone') {
        // Another client deleted the rows this page held; an empty page names
        // no links at all, so it offers no way back of its own.
        return page([]);
      }
      return page([makeRow('a')], { next: 'http://example.com/api/rows?cursor=gone' });
    });
    const collection = create(read);
    await collection.load();

    collection.goTo(collection.cursors.value.next);
    await vi.waitFor(() => expect(read).toHaveBeenCalledTimes(3));

    expect(read).toHaveBeenLastCalledWith(expect.objectContaining({ cursor: undefined }));
    expect(collection.rows.value).toEqual([makeRow('a')]);

    collection.dispose();
  });

  it('steps back through the displayed page when a reload empties it', async () => {
    let pageTwoReads = 0;
    const read = vi.fn<Read>(async (query) => {
      if (query.cursor === 'page-two') {
        pageTwoReads += 1;
        // Another client deletes the rows between the read that displayed the
        // page and the reload that follows an action on it.
        return pageTwoReads === 1 ? page([makeRow('b')], { prev: BACK }) : page([]);
      }
      return page([makeRow('a')], {
        next: 'http://example.com/api/rows?cursor=page-two',
      });
    });
    const collection = create(read);
    await collection.load();

    collection.goTo(collection.cursors.value.next);
    await vi.waitFor(() => expect(collection.rows.value).toEqual([makeRow('b')]));

    await collection.load();

    // The reload of the displayed page finds nothing, so it follows that page's
    // own Previous link: the cursor the emptied page carried, not the one the
    // reload was asked for.
    expect(read).toHaveBeenLastCalledWith(expect.objectContaining({ cursor: 'back' }));
    expect(collection.rows.value).toEqual([makeRow('a')]);

    collection.dispose();
  });

  it('toggles one column between ascending, descending and the header mark', async () => {
    const read = vi.fn<Read>().mockResolvedValue(page([makeRow('a')]));
    const collection = create(read);
    await collection.load();

    expect(collection.sortMark('name')).toBe('↑');
    expect(collection.sortMark('created_at')).toBe('');

    collection.sortBy('name');
    await vi.waitFor(() =>
      expect(read).toHaveBeenLastCalledWith(expect.objectContaining({ sort: '-name' })),
    );
    expect(collection.sortMark('name')).toBe('↓');

    collection.sortBy('name');
    await vi.waitFor(() =>
      expect(read).toHaveBeenLastCalledWith(expect.objectContaining({ sort: 'name' })),
    );
    expect(collection.sortMark('name')).toBe('↑');

    collection.dispose();
  });

  it('returns to the first page when the sort changes', async () => {
    const read = vi.fn<Read>(async (query) => {
      if (query.cursor === 'next-page') {
        return page([makeRow('b')], { prev: BACK });
      }
      return page([makeRow('a')], { next: NEXT_PAGE });
    });
    const collection = create(read);
    await collection.load();

    collection.goTo(collection.cursors.value.next);
    await vi.waitFor(() => expect(collection.rows.value).toEqual([makeRow('b')]));

    collection.sortBy('created_at');
    await vi.waitFor(() =>
      expect(read).toHaveBeenLastCalledWith(
        expect.objectContaining({ sort: 'created_at', cursor: undefined }),
      ),
    );

    collection.dispose();
  });

  it('clears the selection on a new page and selects the rows it shows', async () => {
    const read = vi.fn<Read>(async (query) => {
      if (query.cursor === 'next-page') {
        return page([makeRow('b')]);
      }
      return page([makeRow('a'), makeRow('c')], { next: NEXT_PAGE });
    });
    const collection = create(read);
    await collection.load();

    collection.toggleOne('a');
    expect(collection.selected.value).toEqual(['a']);

    collection.toggleAll();
    expect(collection.selected.value).toEqual(['a', 'c']);
    expect(collection.allSelected.value).toBe(true);

    collection.toggleAll();
    expect(collection.selected.value).toEqual([]);
    expect(collection.allSelected.value).toBe(false);

    collection.toggleOne('a');
    collection.toggleOne('a');
    expect(collection.selected.value).toEqual([]);

    collection.toggleAll();
    collection.goTo(collection.cursors.value.next);
    await vi.waitFor(() => expect(collection.rows.value).toEqual([makeRow('b')]));

    // Reading a new page clears the selection: the rows it named are gone.
    expect(collection.selected.value).toEqual([]);

    collection.dispose();
  });

  it('clears the rows and surfaces the message when a read fails', async () => {
    const read = vi.fn<Read>()
      .mockResolvedValueOnce(page([makeRow('a')]))
      .mockRejectedValueOnce(new Error('offline'));
    const collection = create(read);
    await collection.load();

    await collection.load();

    expect(collection.rows.value).toEqual([]);
    expect(collection.failure.value).toBe('failed: Error: offline');
    expect(collection.loading.value).toBe(false);

    collection.dispose();
  });

  it('schedules nothing after disposal and cancels a pending debounce', async () => {
    vi.useFakeTimers();
    const read = vi.fn<Read>().mockResolvedValue(page([makeRow('a')]));
    const collection = create(read);
    await collection.load();

    collection.search.value = 'milk';
    await nextTick();
    collection.dispose();
    await vi.advanceTimersByTimeAsync(300);
    expect(read).toHaveBeenCalledTimes(1);

    // The watcher is gone with the disposer: a later edit schedules nothing.
    collection.search.value = 'milk again';
    await vi.advanceTimersByTimeAsync(300);
    expect(read).toHaveBeenCalledTimes(1);
  });

  it('reads the exact filters and drops the cursor when one changes', async () => {
    const read = vi.fn<Read>().mockImplementation(async (query) => {
      if (query.cursor === 'next-page') {
        return page([makeRow('b')], { prev: BACK });
      }
      return page([makeRow('a')], { next: NEXT_PAGE });
    });
    const collection = create(read);
    await collection.load();
    collection.goTo(collection.cursors.value.next);
    await vi.waitFor(() => expect(collection.rows.value).toEqual([makeRow('b')]));

    collection.setFilter('location', 'loc-fridge');
    await vi.waitFor(() =>
      expect(read).toHaveBeenLastCalledWith({
        q: '',
        sort: 'name',
        filters: { location: 'loc-fridge' },
        limit: 10,
        cursor: undefined,
      }),
    );

    collection.setFilter('tag', 'dairy');
    await vi.waitFor(() =>
      expect(read).toHaveBeenLastCalledWith(expect.objectContaining({
        filters: { location: 'loc-fridge', tag: 'dairy' },
      })),
    );

    // Clearing a filter removes it, so the API answers the wider collection.
    collection.setFilter('tag', '');
    await vi.waitFor(() =>
      expect(read).toHaveBeenLastCalledWith(expect.objectContaining({
        filters: { location: 'loc-fridge' },
      })),
    );

    collection.dispose();
  });

  it('takes any of the six orders one control offers', async () => {
    const read = vi.fn<Read>().mockResolvedValue(page([makeRow('a')]));
    const collection = create(read);
    await collection.load();

    for (const order of ['-name', 'created_at', '-created_at'] as const) {
      collection.setSort(order);
      await vi.waitFor(() =>
        expect(read).toHaveBeenLastCalledWith(expect.objectContaining({ sort: order })),
      );
      expect(collection.descending.value).toBe(order.startsWith('-'));
    }

    collection.dispose();
  });

  it('notifies the URL and clears the page when the collection changes', async () => {
    const onChange = vi.fn<(state: CollectionState<Sort>) => void>();
    const onPage = vi.fn<(cursor: string | undefined) => void>();
    const read = vi.fn<Read>().mockResolvedValue(page([makeRow('a')], { next: NEXT_PAGE }));
    const collection = createCollection<Row, Sort>({
      read,
      initialSort: 'name',
      messageOf: (failure) => `failed: ${String(failure)}`,
      onChange,
      onPage,
    });
    await collection.load();

    collection.setSort('-created_at');
    expect(onChange).toHaveBeenLastCalledWith({
      q: '',
      sort: 'created_at',
      desc: true,
      filters: {},
    });
    expect(onPage).toHaveBeenLastCalledWith(undefined);

    collection.setFilter('tag', 'dairy');
    expect(onChange).toHaveBeenLastCalledWith(expect.objectContaining({
      filters: { tag: 'dairy' },
    }));
    await vi.waitFor(() => expect(collection.cursors.value.next).toBe('next-page'));

    collection.goTo(collection.cursors.value.next);
    expect(onPage).toHaveBeenLastCalledWith('next-page');

    collection.dispose();
  });

  it('adopts a URL state whole, without scheduling a second read', async () => {
    vi.useFakeTimers();
    const read = vi.fn<Read>().mockResolvedValue(page([makeRow('a')]));
    const collection = create(read);

    collection.applyState({
      q: 'milk',
      sort: 'created_at',
      desc: true,
      filters: { location: 'loc-fridge' },
      cursor: 'url-cursor',
    });
    await vi.waitFor(() => expect(read).toHaveBeenCalledTimes(1));
    expect(read).toHaveBeenLastCalledWith({
      q: 'milk',
      sort: '-created_at',
      filters: { location: 'loc-fridge' },
      limit: 10,
      cursor: 'url-cursor',
    });

    // The search watcher did not schedule the debounced read on top.
    await vi.advanceTimersByTimeAsync(300);
    expect(read).toHaveBeenCalledTimes(1);

    collection.dispose();
  });

  it('adopts the filters the page answered, so the rows and the chips agree', async () => {
    const read = vi
      .fn<Read>()
      .mockResolvedValueOnce({
        ...page([makeRow('a')], { next: NEXT_PAGE }),
        query: { q: 'milk', sort: 'name', filters: { location: 'loc-fridge' } },
      })
      .mockResolvedValue(page([makeRow('b')]));

    const collection = create(read);
    // A cursor-only URL names no filter, but the page it resumes was filtered.
    collection.applyState({ q: '', sort: 'name', desc: false, filters: {}, cursor: 'url-cursor' });
    await vi.waitFor(() => expect(collection.rows.value).toEqual([makeRow('a')]));

    expect(collection.filters.value).toEqual({ location: 'loc-fridge' });
    expect(collection.search.value).toBe('milk');

    // The next read keeps the collection the rows were answered with.
    collection.setSort('-name');
    expect(read).toHaveBeenLastCalledWith(
      expect.objectContaining({ q: 'milk', filters: { location: 'loc-fridge' } }),
    );

    collection.dispose();
  });

  it('drops a cursor the API refuses and reads the first page', async () => {
    const read = vi.fn<Read>()
      .mockRejectedValueOnce(new ApiError(422, '/problems/invalid-input', 'invalid', [
        { field: 'cursor', rule: 'invalid' },
      ]))
      .mockResolvedValue(page([makeRow('a')]));
    const onPage = vi.fn<(cursor: string | undefined) => void>();
    const collection = createCollection<Row, Sort>({
      read,
      initialSort: 'name',
      messageOf: (failure) => `failed: ${String(failure)}`,
      onPage,
    });

    collection.applyState({ q: '', sort: 'name', desc: false, filters: {}, cursor: 'stale' });
    await vi.waitFor(() => expect(collection.rows.value).toEqual([makeRow('a')]));

    expect(collection.staleCursor.value).toBe(true);
    expect(collection.failure.value).toBe('');
    expect(onPage).toHaveBeenLastCalledWith(undefined);
    expect(read).toHaveBeenLastCalledWith(expect.objectContaining({ cursor: undefined }));

    // The notice belongs to the cursor it replaced, not to every later page.
    collection.setSort('-name');
    expect(collection.staleCursor.value).toBe(false);

    collection.dispose();
  });

  it('keeps a plain failure an error rather than a stale page', async () => {
    const read = vi.fn<Read>().mockRejectedValue(
      new ApiError(422, '/problems/invalid-input', 'invalid', [{ field: 'sort', rule: 'invalid' }]),
    );
    const collection = create(read);

    collection.applyState({ q: '', sort: 'name', desc: false, filters: {}, cursor: 'c1' });
    await vi.waitFor(() => expect(collection.failure.value).not.toBe(''));

    expect(collection.staleCursor.value).toBe(false);
    expect(collection.rows.value).toEqual([]);

    collection.dispose();
  });
});

describe('URL state', () => {
  const rules = {
    sorts: ['name', 'quantity', 'earliest_expiration'] as const,
    initialSort: 'name' as const,
    filters: ['location', 'tag'],
  };

  it('reads the legacy Android digest link into the current sort grammar', () => {
    const legacy = readCollectionState(
      { sort: 'earliest_expiration', dir: 'asc' },
      rules,
    );

    expect(legacy).toEqual({
      q: '',
      sort: 'earliest_expiration',
      desc: false,
      filters: {},
    });
    // It is rewritten to the canonical spelling and never forwarded.
    expect(writeCollectionState(legacy)).toEqual({ sort: 'earliest_expiration' });
  });

  it.each([
    [{ sort: 'earliest_expiration', dir: 'desc' }, 'earliest_expiration', true],
    [{ sort: '-quantity' }, 'quantity', true],
    [{ sort: '+quantity' }, 'quantity', false],
    [{ sort: 'quantity', dir: 'asc' }, 'quantity', false],
    [{ sort: 'quantity', dir: 'desc' }, 'quantity', true],
    [{ sort: 'unknown' }, 'name', false],
    [{}, 'name', false],
  ] as const)('reads %o as %s (desc: %s)', (query, sort, desc) => {
    expect(readCollectionState(query, rules)).toMatchObject({ sort, desc });
  });

  it('reads and writes every collection field', () => {
    const state = readCollectionState(
      {
        q: ' milk ',
        sort: '-quantity',
        location: 'loc-fridge',
        tag: ' dairy ',
        cursor: 'abc',
      },
      rules,
    );

    expect(state).toEqual({
      q: 'milk',
      sort: 'quantity',
      desc: true,
      filters: { location: 'loc-fridge', tag: 'dairy' },
      cursor: 'abc',
    });
    expect(writeCollectionState(state)).toEqual({
      q: 'milk',
      sort: '-quantity',
      location: 'loc-fridge',
      tag: 'dairy',
      cursor: 'abc',
    });
  });

  it('round-trips every order and filter through the URL', () => {
    const filterSets: Record<string, string>[] = [
      {},
      { location: 'loc-fridge' },
      { tag: 'dairy' },
      { location: 'loc-fridge', tag: 'dairy' },
    ];

    for (const sort of rules.sorts) {
      for (const desc of [false, true]) {
        for (const filters of filterSets) {
          const state = { q: 'milk', sort, desc, filters };

          expect(readCollectionState(writeCollectionState(state), rules)).toEqual(state);
        }
      }
    }

    // The legacy dir shapes normalize once and then hold still: what the screen
    // rewrites is canonical, and reading it again names the same collection.
    for (const sort of rules.sorts) {
      for (const dir of ['asc', 'desc', '']) {
        const legacy = readCollectionState({ sort, dir }, rules);

        expect(readCollectionState(writeCollectionState(legacy), rules)).toEqual(legacy);
      }
    }
  });

  it('omits a filter that is empty, so a stale value can be cleared', () => {
    expect(
      writeCollectionState({
        q: '',
        sort: 'name',
        desc: false,
        filters: { location: '', tag: 'dairy' },
      }),
    ).toEqual({ sort: 'name', tag: 'dairy' });
  });
});
