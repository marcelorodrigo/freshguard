import { flushPromises, mount, type VueWrapper } from '@vue/test-utils';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { createI18n } from 'vue-i18n';
import { createMemoryHistory, createRouter, type Router } from 'vue-router';

import {
  ApiError,
  deleteItem,
  listItems,
  listLocations,
  listTags,
  type Item,
  type Location,
  type Page,
  type Tag,
} from '../api';
import { pushToast } from '../toast';
import { en } from '../locales/en';
import ItemsListView from './ItemsListView.vue';

vi.mock('../api', async () => {
  const actual = await vi.importActual<typeof import('../api')>('../api');

  return {
    ...actual,
    deleteItem: vi.fn(),
    listItems: vi.fn(),
    listLocations: vi.fn(),
    listTags: vi.fn(),
  };
});

vi.mock('../toast', () => ({ pushToast: vi.fn() }));

function makeItem(overrides: Partial<Item> = {}): Item {
  return {
    id: 'item-1',
    name: 'Milk',
    barcode: '',
    description: '',
    tags: [],
    quantity: 0,
    earliest_expiration: '',
    batch_count: 0,
    created_at: '2026-01-24T08:27:26Z',
    updated_at: '2026-01-24T08:27:26Z',
    ...overrides,
  };
}

/** One page of the item collection, with the link that resumes past it. */
function page<T>(items: T[], links: { next?: string; prev?: string } = {}): Page<T> {
  return {
    items,
    self: 'http://example.com/api/items?limit=10&sort=name',
    first: 'http://example.com/api/items?limit=10&sort=name',
    prev: links.prev,
    next: links.next,
    last: 'http://example.com/api/items?limit=10&sort=name',
    query: { sort: 'name' },
  };
}

function location(overrides: Partial<Location> = {}): Location {
  return {
    id: 'loc-fridge',
    name: 'Fridge',
    description: '',
    expiration_notify_days: 7,
    parent: null,
    batch_count: 1,
    created_at: '2026-01-24T08:27:26Z',
    updated_at: '2026-01-24T08:27:26Z',
    ...overrides,
  };
}

function tag(overrides: Partial<Tag> = {}): Tag {
  return { id: 'tag-1', name: 'Dairy', item_count: 1, ...overrides };
}

let wrapper: VueWrapper;
let router: Router;

/** Opens one ui-sdk Select and presses the option whose label contains `label`. */
async function choose(triggerTest: string, label: string): Promise<void> {
  await wrapper.find('[data-test="items-filters-toggle"]').trigger('click');
  await flushPromises();

  await wrapper.find(`[data-test="${triggerTest}"]`).trigger('click');
  await flushPromises();

  const option = wrapper
    .findAll('[role="option"]')
    .find((candidate) => candidate.text().includes(label));
  if (option === undefined) {
    throw new Error(`no option named ${label}`);
  }

  await option.trigger('click');
  await flushPromises();
}

async function mountView(path = '/items'): Promise<void> {
  router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/items', name: 'items', component: ItemsListView },
      { path: '/items/new', name: 'item-new', component: { template: '<div />' } },
      { path: '/items/:id', name: 'item-edit', component: { template: '<div />' } },
      { path: '/quick-consume', name: 'quick-consume', component: { template: '<div />' } },
    ],
  });
  await router.push(path);
  await router.isReady();

  const i18n = createI18n({ legacy: false, locale: 'en', messages: { en } });

  wrapper = mount(ItemsListView, { global: { plugins: [router, i18n] } });
  await flushPromises();
}

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(listItems).mockResolvedValue(page([makeItem()]));
  vi.mocked(deleteItem).mockResolvedValue(undefined);
  vi.mocked(listLocations).mockResolvedValue(page([location()]));
  vi.mocked(listTags).mockResolvedValue([tag()]);
});

afterEach(() => {
  wrapper?.unmount();
  vi.useRealTimers();
});

describe('ItemsListView', () => {
  it('draws one row with all six fields and two controls', async () => {
    vi.mocked(listItems).mockResolvedValue(
      page([
        makeItem({
          name: 'Milk',
          tags: ['Dairy', 'Fridge'],
          quantity: 3,
          earliest_expiration: '2020-01-01',
          batch_count: 2,
        }),
      ]),
    );

    await mountView();

    const row = wrapper.find('[data-test="item-row"]');
    expect(row.text()).toContain('Milk');
    expect(row.find('[data-test="item-tags"]').text()).toBe('2 tags');
    expect(row.find('[data-test="item-quantity"]').text()).toBe('3');
    expect(row.find('[data-test="item-expiry"]').text()).toBe('01-01-2020');
    expect(row.find('[data-test="item-state"]').text()).toBe(en.items.stateExpired);
    expect(row.find('[data-test="item-batches"]').text()).toBe('2');

    // One semantic table (ADR 0009): scoped headers carry the column names,
    // so the row repeats no visually-hidden label of its own.
    const headers = wrapper.findAll('th');
    expect(headers.map((h) => h.text())).toEqual([
      `${en.common.name} / ${en.common.tags}`,
      en.common.quantity,
      en.items.firstExpiry,
      en.items.batchesLabel,
      en.common.actions,
    ]);
    for (const header of headers) {
      expect(header.attributes('scope')).toBe('col');
    }
    expect(row.findAll('td')).toHaveLength(5);
    expect(row.find('.sr-only').exists()).toBe(false);

    // The name link and Delete are the row's only controls; there is no Edit
    // button and no always-armed checkbox (ADR 0004 §3–4).
    expect(row.findAll('a, button')).toHaveLength(2);
    expect(row.find('input[type="checkbox"]').exists()).toBe(false);
  });

  it('summarizes a long tag list as a count, not one pill per tag', async () => {
    const tags = Array.from({ length: 12 }, (_, index) => `Tag ${index + 1}`);
    vi.mocked(listItems).mockResolvedValue(
      page([makeItem({ name: 'Canned tomatoes', tags })]),
    );

    await mountView();

    const row = wrapper.find('[data-test="item-row"]');
    const summary = row.find('[data-test="item-tags"]');
    expect(summary.text()).toBe('12 tags');
    expect(summary.text()).not.toContain('Tag 1');
    expect(row.findAll('[data-test="item-tags"]')).toHaveLength(1);
  });

  it('uses the singular for an item with one tag', async () => {
    vi.mocked(listItems).mockResolvedValue(page([makeItem({ tags: ['Dairy'] })]));

    await mountView();

    expect(wrapper.find('[data-test="item-tags"]').text()).toBe('1 tag');
  });

  it('draws an item with no batches rather than omitting it', async () => {
    vi.mocked(listItems).mockResolvedValue(page([makeItem({ name: 'Olive oil' })]));

    await mountView();

    const row = wrapper.find('[data-test="item-row"]');
    expect(row.find('[data-test="item-state"]').text()).toBe(en.items.noStock);
    expect(row.find('[data-test="item-expiry"]').exists()).toBe(false);
    expect(row.find('[data-test="item-quantity"]').text()).toBe('0');
    expect(row.find('[data-test="item-batches"]').text()).toBe('0');
  });

  it('sorts with one control, returning to the first page', async () => {
    vi.mocked(listItems).mockResolvedValue(
      page([makeItem()], { next: 'http://example.com/api/items?cursor=next&limit=10&sort=name' }),
    );
    await mountView();

    await choose('items-sort', en.items.sortQuantityDesc);

    expect(listItems).toHaveBeenLastCalledWith(
      expect.objectContaining({ sort: '-quantity', cursor: undefined }),
    );
    // There is no header sorting left on the screen.
    expect(wrapper.find('[data-test="sort-name"]').exists()).toBe(false);
    expect(router.currentRoute.value.query.sort).toBe('-quantity');
  });

  it('puts the search, order, filters and cursor in the URL', async () => {
    await mountView('/items?q=milk&sort=-quantity&location=loc-fridge&tag=Dairy&cursor=abc');

    expect(listItems).toHaveBeenCalledWith({
      q: 'milk',
      sort: '-quantity',
      filters: { location: 'loc-fridge', tag: 'Dairy' },
      limit: 10,
      cursor: 'abc',
    });

    // The filters are drawn as removable chips that name what they ask for.
    const labels = wrapper.findAll('[data-test="items-chip"]').map((chip) => chip.text());
    expect(labels).toHaveLength(2);
    expect(labels.join(' ')).toContain('Fridge');
    expect(labels.join(' ')).toContain('Dairy');
  });

  it('reads the legacy Android digest link and rewrites it canonically', async () => {
    await mountView('/items?sort=earliest_expiration&dir=asc');

    expect(listItems).toHaveBeenCalledWith(
      expect.objectContaining({ sort: 'earliest_expiration', q: '', filters: {} }),
    );
    expect(router.currentRoute.value.query).toEqual({ sort: 'earliest_expiration' });
    expect(router.currentRoute.value.query.dir).toBeUndefined();
    expect(wrapper.find('[data-test="items-error"]').exists()).toBe(false);
  });

  it('answers a stale filter with an empty page and a removable chip', async () => {
    vi.mocked(listItems).mockResolvedValue(page([]));
    await mountView('/items?location=loc-gone');

    expect(wrapper.find('[data-test="items-no-results"]').exists()).toBe(true);
    const chip = wrapper.find('[data-test="items-chip"]');
    expect(chip.exists()).toBe(true);
    expect(chip.text()).toContain('loc-gone');

    // The disclosure's select names the filter too, rather than claiming All.
    await wrapper.find('[data-test="items-filters-toggle"]').trigger('click');
    await flushPromises();
    expect(wrapper.find('[data-test="items-location-filter"]').text()).toContain('loc-gone');

    await chip.trigger('click');
    await flushPromises();

    expect(listItems).toHaveBeenLastCalledWith(
      expect.objectContaining({ filters: {}, cursor: undefined }),
    );
    expect(router.currentRoute.value.query.location).toBeUndefined();
  });

  it('clears one filter by choosing all of it', async () => {
    await mountView('/items?location=loc-fridge');

    await choose('items-location-filter', en.items.allLocations);

    expect(listItems).toHaveBeenLastCalledWith(
      expect.objectContaining({ filters: {}, cursor: undefined }),
    );
    expect(router.currentRoute.value.query.location).toBeUndefined();
  });

  it('says All on a filter trigger that is not narrowed', async () => {
    await mountView();
    await wrapper.find('[data-test="items-filters-toggle"]').trigger('click');
    await flushPromises();

    const text = (test: string): string => wrapper.find(`[data-test="${test}"]`).text();
    expect(text('items-location-filter')).toBe(en.items.allLocations);
    expect(text('items-tag-filter')).toBe(en.items.allTags);
  });

  it('keeps the choices that loaded when the other request fails, and retries it', async () => {
    vi.mocked(listTags).mockRejectedValueOnce(new Error('down'));
    await mountView();
    await wrapper.find('[data-test="items-filters-toggle"]').trigger('click');
    await flushPromises();

    // The locations loaded; only the tags failed, and only the tags say so.
    expect(wrapper.find('[data-test="items-locations-error"]').exists()).toBe(false);
    expect(wrapper.find('[data-test="items-tags-error"]').exists()).toBe(true);

    vi.mocked(listTags).mockResolvedValue([tag()]);
    
    await wrapper.find('[data-test="items-tags-retry"]').trigger('click');
    await flushPromises();

    expect(listTags).toHaveBeenCalledTimes(2);
    expect(wrapper.find('[data-test="items-tags-error"]').exists()).toBe(false);

    await wrapper.find('[data-test="items-tag-filter"]').trigger('click');
    await flushPromises();
    const tagLabels = wrapper.findAll('[role="option"]').map((option) => option.text());
    expect(tagLabels.join(' ')).toContain('Dairy');

    // The locations that loaded before the failure are still offered.
    await wrapper.find('[data-test="items-location-filter"]').trigger('click');
    await flushPromises();
    const labels = wrapper.findAll('[role="option"]').map((option) => option.text());
    expect(labels.join(' ')).toContain('Fridge');
  });

  it('names the location filter when its choices fail and keeps the tags', async () => {
    vi.mocked(listLocations).mockRejectedValueOnce(new Error('down'));
    await mountView();

    // The tags loaded; only the locations failed, and only the locations say so.
    expect(wrapper.find('[data-test="items-locations-error"]').text()).toContain('Location:');
    expect(wrapper.find('[data-test="items-tags-error"]').exists()).toBe(false);

    vi.mocked(listLocations).mockResolvedValue(page([location()]));
    await wrapper.find('[data-test="items-locations-retry"]').trigger('click');
    await flushPromises();

    expect(listLocations).toHaveBeenCalledTimes(2);
    expect(wrapper.find('[data-test="items-locations-error"]').exists()).toBe(false);

    await wrapper.find('[data-test="items-location-filter"]').trigger('click');
    await flushPromises();
    const labels = wrapper.findAll('[role="option"]').map((option) => option.text());
    expect(labels.join(' ')).toContain('Fridge');
  });

  it('moves an item from Today to Expired when midnight passes', async () => {
    vi.useFakeTimers();
    vi.setSystemTime(new Date(2026, 11, 6, 12));
    vi.mocked(listItems).mockResolvedValue(
      page([makeItem({ earliest_expiration: '2026-12-06', batch_count: 1, quantity: 1 })]),
    );

    await mountView();
    expect(wrapper.find('[data-test="item-state"]').text()).toBe(en.items.stateToday);

    vi.setSystemTime(new Date(2026, 11, 7, 0, 0, 5));
    await vi.advanceTimersByTimeAsync(13 * 60 * 60 * 1000);
    await flushPromises();

    expect(wrapper.find('[data-test="item-state"]').text()).toBe(en.items.stateExpired);
  });

  it('reads every page of locations for the filter choices', async () => {
    const freezer = location({ id: 'loc-freezer', name: 'Freezer' });
    vi.mocked(listLocations)
      .mockResolvedValueOnce(
        page([location()], {
          next: 'http://example.com/api/locations?cursor=page2&limit=100&sort=name',
        }),
      )
      .mockResolvedValueOnce(page([freezer]));

    await mountView();
    await wrapper.find('[data-test="items-filters-toggle"]').trigger('click');
    await flushPromises();
    await wrapper.find('[data-test="items-location-filter"]').trigger('click');
    await flushPromises();

    const labels = wrapper.findAll('[role="option"]').map((option) => option.text());
    expect(labels.join(' ')).toContain('Freezer');
    expect(listLocations).toHaveBeenNthCalledWith(2, expect.objectContaining({ cursor: 'page2' }));
  });

  it('names the search and the filters when nothing matches', async () => {
    vi.mocked(listItems).mockResolvedValue(page([]));
    await mountView('/items?q=olive&tag=Dairy');

    const empty = wrapper.find('[data-test="items-no-results"]');
    expect(empty.text()).toContain('olive');
    expect(empty.text()).toContain('Dairy');
    expect(wrapper.find('[data-test="items-clear-filters"]').exists()).toBe(true);

    await wrapper.find('[data-test="items-clear-filters"]').trigger('click');
    await flushPromises();

    expect(router.currentRoute.value.query.tag).toBeUndefined();
    expect(router.currentRoute.value.query.q).toBe('olive');
  });

  it('shows the empty state when the collection has no items', async () => {
    vi.mocked(listItems).mockResolvedValue(page([]));

    await mountView();

    expect(wrapper.find('[data-test="items-empty"]').text()).toContain(en.items.emptyTitle);
    expect(wrapper.find('[data-test="items-no-results"]').exists()).toBe(false);
  });

  it('shows a loading state that holds the row geometry', async () => {
    let settle: (value: Page<Item>) => void = () => {};
    vi.mocked(listItems).mockImplementation(
      () => new Promise((resolve) => {
        settle = resolve;
      }),
    );

    await mountView();

    expect(wrapper.find('[data-test="items-loading"]').exists()).toBe(true);

    settle(page([makeItem()]));
    await flushPromises();

    expect(wrapper.find('[data-test="items-loading"]').exists()).toBe(false);
    expect(wrapper.findAll('[data-test="item-row"]')).toHaveLength(1);
  });

  it('keeps the search and the filters usable when the read fails', async () => {
    vi.mocked(listItems)
      .mockRejectedValueOnce(new ApiError(500, '/problems/internal', 'Internal'))
      .mockResolvedValue(page([makeItem()]));

    await mountView();

    expect(wrapper.find('[data-test="items-error"]').exists()).toBe(true);
    expect(wrapper.find('[data-test="items-search"]').exists()).toBe(true);
    expect(wrapper.find('[data-test="items-filters-toggle"]').exists()).toBe(true);

    await wrapper.find('[data-test="items-retry"]').trigger('click');
    await flushPromises();

    expect(wrapper.find('[data-test="items-error"]').exists()).toBe(false);
    expect(wrapper.findAll('[data-test="item-row"]')).toHaveLength(1);
  });

  it('drops a cursor the API refuses and says the page is gone', async () => {
    vi.mocked(listItems)
      .mockRejectedValueOnce(
        new ApiError(422, '/problems/invalid-input', 'invalid', [
          { field: 'cursor', rule: 'invalid' },
        ]),
      )
      .mockResolvedValue(page([makeItem()]));

    await mountView('/items?cursor=stale');

    expect(wrapper.find('[data-test="items-stale-cursor"]').text()).toBe(
      en.items.staleCursor,
    );
    expect(wrapper.find('[data-test="items-error"]').exists()).toBe(false);
    expect(listItems).toHaveBeenLastCalledWith(expect.objectContaining({ cursor: undefined }));
    expect(router.currentRoute.value.query.cursor).toBeUndefined();
  });

  it('navigates with the page links instead of a page counter', async () => {
    const next = 'http://example.com/api/items?cursor=next-page&limit=10&sort=name';
    vi.mocked(listItems).mockImplementation(async (filters = {}) => {
      if (filters.cursor === 'next-page') {
        return page([makeItem({ id: 'item-2', name: 'Bread' })], {
          prev: 'http://example.com/api/items?cursor=back&limit=10&sort=name',
        });
      }
      return page([makeItem()], { next });
    });

    await mountView();

    // The page answers no total, so the counter and the count label are gone.
    expect(wrapper.find('[data-test="items-page"]').exists()).toBe(false);
    expect(en.common).not.toHaveProperty('page');
    expect(en.common).not.toHaveProperty('of');
    expect(wrapper.find('[data-test="items-previous"]').attributes('disabled')).toBeDefined();

    await wrapper.find('[data-test="items-next"]').trigger('click');
    await flushPromises();

    expect(listItems).toHaveBeenLastCalledWith(
      expect.objectContaining({ cursor: 'next-page' }),
    );
    expect(wrapper.text()).toContain('Bread');
    expect(wrapper.find('[data-test="items-previous"]').attributes('disabled')).toBeUndefined();
    expect(router.currentRoute.value.query.cursor).toBe('next-page');
  });

  it('drops the page links the moment the search box changes', async () => {
    vi.mocked(listItems).mockResolvedValue(
      page([makeItem()], {
        next: 'http://example.com/api/items?cursor=next-page&limit=10&sort=name',
      }),
    );

    await mountView();
    expect(wrapper.find('[data-test="items-next"]').exists()).toBe(true);

    await wrapper.find('[data-test="items-search"]').setValue('milk');

    // Next would step into a page built for the old filter, so it goes before
    // the debounced read for the new one.
    expect(wrapper.find('[data-test="items-next"]').exists()).toBe(false);
  });

  it('adopts a URL the browser moves to, such as Back', async () => {
    await mountView();
    expect(listItems).toHaveBeenLastCalledWith(expect.objectContaining({ q: '' }));

    await router.push('/items?q=bread&sort=-name');
    await flushPromises();

    expect(listItems).toHaveBeenLastCalledWith(
      expect.objectContaining({ q: 'bread', sort: '-name', cursor: undefined }),
    );
  });

  it('enters selection as a mode and deletes the selection one row at a time', async () => {
    const milk = makeItem({ id: 'item-1', name: 'Milk' });
    const bread = makeItem({ id: 'item-2', name: 'Bread' });
    vi.mocked(listItems).mockResolvedValue(page([milk, bread]));
    vi.mocked(deleteItem).mockImplementation(async (id: string) => {
      if (id === bread.id) {
        throw new ApiError(404, '/problems/not-found', 'Not Found');
      }
    });

    await mountView();
    expect(wrapper.find('[data-test="items-selection"]').exists()).toBe(false);

    await wrapper.find('[data-test="items-select-mode"]').trigger('click');
    expect(wrapper.findAll('[data-test="item-row"] input[type="checkbox"]')).toHaveLength(2);
    expect(wrapper.find('[data-test="items-selection"]').text()).toContain('0');

    for (const checkbox of wrapper.findAll('[data-test="item-row"] input[type="checkbox"]')) {
      await checkbox.setValue(true);
    }
    expect(wrapper.find('[data-test="items-selection"]').text()).toContain('2 selected');

    await wrapper.find('[data-test="items-bulk-delete"]').trigger('click');
    expect(wrapper.find('[data-test="confirm-dialog"]').text()).toContain(
      en.items.bulkDeleteConfirmCount.replace('{count}', '2'),
    );

    await wrapper.find('[data-test="confirm-dialog-confirm"]').trigger('click');
    await flushPromises();

    expect(vi.mocked(deleteItem).mock.calls).toEqual([[milk.id], [bread.id]]);
    expect(pushToast).toHaveBeenCalledWith({
      level: 'error',
      title: en.items.bulkDeletePartial,
      body: 'Not deleted: Bread',
    });
  });

  it('cancels selection mode and clears the selection it held', async () => {
    vi.mocked(listItems).mockResolvedValue(
      page([makeItem({ id: 'item-1' }), makeItem({ id: 'item-2', name: 'Bread' })]),
    );

    await mountView();
    await wrapper.find('[data-test="items-select-mode"]').trigger('click');
    await wrapper.findAll('[data-test="item-row"] input[type="checkbox"]')[0]?.setValue(true);

    await wrapper.find('[data-test="items-selection-cancel"]').trigger('click');

    expect(wrapper.find('[data-test="items-selection"]').exists()).toBe(false);
    expect(wrapper.find('[data-test="item-row"] input[type="checkbox"]').exists()).toBe(false);
  });

  it('confirms a single delete against the item and its batches', async () => {
    vi.mocked(listItems).mockResolvedValue(
      page([makeItem({ name: 'Whole milk', batch_count: 3 })]),
    );

    await mountView();
    await wrapper.find('[data-test="item-delete"]').trigger('click');

    const dialog = wrapper.find('[data-test="confirm-dialog"]');
    expect(dialog.text()).toContain('Whole milk');
    expect(dialog.text()).toContain('3');

    await wrapper.find('[data-test="confirm-dialog-confirm"]').trigger('click');
    await flushPromises();

    expect(deleteItem).toHaveBeenCalledWith('item-1');
    expect(pushToast).toHaveBeenCalledWith({ level: 'success', title: en.items.deleted });
  });
});

describe('the toolbar', () => {
  it('aligns the search box and the Select button with the labelled filters', async () => {
    await mountView();

    expect(wrapper.find('[data-test="items-toolbar"]').classes()).toContain('items-end');
  });

  it('names a failed filter outside the row that aligns the controls', async () => {
    vi.mocked(listTags).mockRejectedValueOnce(new Error('down'));
    await mountView();

    const failure = wrapper.find('[data-test="items-tags-error"]');
    expect(failure.text()).toContain('Tag:');
    expect(wrapper.find('[data-test="items-toolbar"] [data-test="items-tags-error"]').exists()).toBe(
      false,
    );
  });
});
