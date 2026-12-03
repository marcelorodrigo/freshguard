import { flushPromises, mount, type VueWrapper } from '@vue/test-utils';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { createI18n } from 'vue-i18n';
import { createMemoryHistory, createRouter, type Router } from 'vue-router';

import {
  ApiError,
  deleteItem,
  listItems,
  type Item,
  type Page,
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
function page(items: Item[], links: { next?: string; prev?: string } = {}): Page<Item> {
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

let wrapper: VueWrapper;
let router: Router;

async function mountView(): Promise<void> {
  router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/items', name: 'items', component: ItemsListView },
      { path: '/items/new', name: 'item-new', component: ItemsListView },
      { path: '/items/:id', name: 'item-edit', component: ItemsListView },
    ],
  });
  await router.push('/items');
  await router.isReady();

  const i18n = createI18n({ legacy: false, locale: 'en', messages: { en } });

  wrapper = mount(ItemsListView, { global: { plugins: [router, i18n] } });
  await flushPromises();
}

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(listItems).mockResolvedValue(page([makeItem()]));
  vi.mocked(deleteItem).mockResolvedValue(undefined);
});

afterEach(() => {
  wrapper?.unmount();
});

describe('ItemsListView', () => {
  it('lists the items the page carries', async () => {
    await mountView();

    expect(wrapper.findAll('[data-test="item-row"]')).toHaveLength(1);
    expect(listItems).toHaveBeenCalledWith(
      expect.objectContaining({ limit: 10, cursor: undefined }),
    );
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

    const previous = wrapper.find('[data-test="items-previous"]');
    expect(previous.attributes('disabled')).toBeDefined();

    await wrapper.find('[data-test="items-next"]').trigger('click');
    await flushPromises();

    expect(listItems).toHaveBeenLastCalledWith(
      expect.objectContaining({ cursor: 'next-page' }),
    );
    expect(wrapper.findAll('[data-test="item-row"]')).toHaveLength(1);
    expect(wrapper.text()).toContain('Bread');

    // The second page names the one before it, so previous is now offered.
    expect(
      wrapper.find('[data-test="items-previous"]').attributes('disabled'),
    ).toBeUndefined();
  });

  it('drops the page links the moment the search box changes', async () => {
    vi.mocked(listItems).mockResolvedValue(
      page([makeItem()], {
        next: 'http://example.com/api/items?cursor=next-page&limit=10&sort=name',
      }),
    );

    await mountView();
    expect(wrapper.find('[data-test="items-next"]').exists()).toBe(true);

    vi.useFakeTimers();
    await wrapper.find('[data-test="items-search"]').setValue('milk');

    // Next would step into a page built for the old filter, so it goes before
    // the debounced read for the new one.
    expect(wrapper.find('[data-test="items-next"]').exists()).toBe(false);
    vi.useRealTimers();
  });

  it('shows the empty state when the collection has no items', async () => {
    vi.mocked(listItems).mockResolvedValue(page([]));

    await mountView();

    expect(wrapper.find('[data-test="items-empty"]').text()).toContain(
      en.items.emptyTitle,
    );
  });

  it('sorts by the column header it names, returning to the first page', async () => {
    await mountView();

    await wrapper.find('[data-test="sort-name"]').trigger('click');
    await flushPromises();

    expect(listItems).toHaveBeenLastCalledWith(
      expect.objectContaining({ sort: '-name', cursor: undefined }),
    );
  });

  it('deletes the selection one row at a time and names the row that stayed', async () => {
    const milk = makeItem({ id: 'item-1', name: 'Milk' });
    const bread = makeItem({ id: 'item-2', name: 'Bread' });
    vi.mocked(listItems).mockResolvedValue(page([milk, bread]));
    vi.mocked(deleteItem).mockImplementation(async (id: string) => {
      if (id === bread.id) {
        throw new ApiError(404, '/problems/not-found', 'Not Found');
      }
    });
    await mountView();

    await wrapper.find('#select-all-items').setValue(true);
    await wrapper.find('[data-test="bulk-delete"]').trigger('click');
    await wrapper.find('[data-test="confirm-dialog-confirm"]').trigger('click');
    await flushPromises();

    expect(vi.mocked(deleteItem).mock.calls).toEqual([[milk.id], [bread.id]]);
    expect(pushToast).toHaveBeenCalledWith({
      level: 'error',
      title: en.items.bulkDeletePartial,
      body: 'Not deleted: Bread',
    });
    expect(pushToast).not.toHaveBeenCalledWith(
      expect.objectContaining({ title: en.items.bulkDeleted }),
    );
  });
});
