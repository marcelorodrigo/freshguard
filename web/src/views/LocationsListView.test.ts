import { flushPromises, mount, type VueWrapper } from '@vue/test-utils';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { createI18n } from 'vue-i18n';
import { createMemoryHistory, createRouter, type Router } from 'vue-router';

import {
  ApiError,
  deleteEach,
  deleteLocation,
  listLocations,
  type Location,
  type Page,
} from '../api';
import { en } from '../locales/en';
import { pushToast } from '../toast';
import LocationsListView from './LocationsListView.vue';

vi.mock('../api', async () => {
  const actual = await vi.importActual<typeof import('../api')>('../api');

  return {
    ...actual,
    deleteEach: vi.fn(),
    deleteLocation: vi.fn(),
    listLocations: vi.fn(),
  };
});

vi.mock('../toast', () => ({ pushToast: vi.fn() }));

const kitchen = makeLocation({ id: 'loc-kitchen', name: 'Kitchen', expiration_notify_days: 3 });
const fridge = makeLocation({
  id: 'loc-fridge',
  name: 'Fridge',
  parent: { id: kitchen.id, name: kitchen.name },
  batch_count: 2,
  expiration_notify_days: 2,
});
const shelf = makeLocation({
  id: 'loc-shelf',
  name: 'Shelf',
  parent: { id: fridge.id, name: fridge.name },
});

function makeLocation(overrides: Partial<Location> = {}): Location {
  return {
    id: 'loc-1',
    name: 'Location',
    description: '',
    expiration_notify_days: 0,
    parent: null,
    batch_count: 0,
    created_at: '2026-01-24T08:27:26Z',
    updated_at: '2026-01-24T08:27:26Z',
    ...overrides,
  };
}

/** One page of the location collection, with the link that resumes past it. */
function page(items: Location[], links: { next?: string; prev?: string } = {}): Page<Location> {
  return {
    items,
    self: 'http://example.com/api/locations?limit=10&sort=name',
    first: 'http://example.com/api/locations?limit=10&sort=name',
    prev: links.prev,
    next: links.next,
    last: 'http://example.com/api/locations?limit=10&sort=name',
    query: { sort: 'name' },
  };
}

let listed: Location[];
let wrapper: VueWrapper;
let router: Router;

async function mountView(path = '/locations'): Promise<void> {
  router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/items', name: 'items', component: { template: '<div />' } },
      { path: '/locations', name: 'locations', component: LocationsListView },
      { path: '/locations/new', name: 'location-new', component: LocationsListView },
      { path: '/locations/:id', name: 'location-edit', component: LocationsListView },
    ],
  });
  await router.push(path);
  await router.isReady();

  const i18n = createI18n({ legacy: false, locale: 'en', messages: { en } });

  wrapper = mount(LocationsListView, { global: { plugins: [router, i18n] } });
  await flushPromises();
}

function row(locationID: string) {
  return wrapper.find(`[data-location-id="${locationID}"]`);
}

beforeEach(() => {
  vi.clearAllMocks();
  listed = [kitchen, fridge, shelf];

  vi.mocked(listLocations).mockImplementation(async () => page(listed));
  vi.mocked(deleteLocation).mockResolvedValue(undefined);
  vi.mocked(deleteEach).mockResolvedValue({ deleted: 0, failed: [] });
});

afterEach(() => {
  wrapper?.unmount();
});

describe('Locations as rows', () => {
  it('draws one row per location with its path, stock and notification window', async () => {
    await mountView();

    const child = row(fridge.id);
    expect(child.find('[data-test="location-open"]').text()).toBe('Fridge');
    expect(child.find('[data-test="location-path"]').text()).toBe('Kitchen › Fridge');
    expect(child.find('[data-test="location-stock"]').text()).toBe('2 batches');
    expect(child.find('[data-test="location-notify"]').text()).toBe('2 days');

    expect(row(kitchen.id).find('[data-test="location-path"]').exists()).toBe(false);
    expect(row(kitchen.id).find('[data-test="location-stock"]').text()).toBe('No stock');

    // One semantic table (ADR 0009): scoped headers, no per-row hidden labels.
    const headers = wrapper.findAll('th');
    expect(headers.map((h) => h.text())).toEqual([
      `${en.common.name} / ${en.locations.pathLabel}`,
      en.locations.stockLabel,
      en.locations.notifyLabel,
      en.common.actions,
    ]);
    for (const header of headers) {
      expect(header.attributes('scope')).toBe('col');
    }
    expect(child.findAll('td')).toHaveLength(4);
    expect(child.find('.sr-only').exists()).toBe(false);
  });

  it('draws two controls per row and no checkbox outside selection mode', async () => {
    await mountView();

    const child = row(fridge.id);
    expect(child.find('[data-test="location-edit"]').attributes('href')).toBe('/locations/loc-fridge');
    expect(child.find('[data-test="location-delete"]').exists()).toBe(true);
    expect(wrapper.find('[data-test="location-select"]').exists()).toBe(false);
  });

  it('shows a checkbox only while selection is the mode', async () => {
    await mountView();
    expect(wrapper.find('[data-test="location-select"]').exists()).toBe(false);

    await wrapper.find('[data-test="locations-select-mode"]').trigger('click');

    expect(wrapper.findAll('[data-test="location-select"]')).toHaveLength(3);
    expect(wrapper.find('[data-test="locations-selection"]').text()).toContain('0 selected');
  });

  it('deletes the selected rows one by one behind Delete selected', async () => {
    await mountView();
    await wrapper.find('[data-test="locations-select-mode"]').trigger('click');
    await row(shelf.id).find('[data-test="location-select"]').setValue(true);

    expect(wrapper.find('[data-test="locations-selection"]').text()).toContain('1 selected');
    await wrapper.find('[data-test="locations-bulk-delete"]').trigger('click');
    await wrapper.find('[data-test="confirm-dialog-confirm"]').trigger('click');
    await flushPromises();

    expect(vi.mocked(deleteEach)).toHaveBeenCalledTimes(1);
    const [chosen] = vi.mocked(deleteEach).mock.calls[0] ?? [];
    expect(chosen).toEqual([shelf]);
  });
});

describe('the delete refusal', () => {
  it('explains a location holding stock and offers its batches instead of Delete', async () => {
    await mountView();

    await row(fridge.id).find('[data-test="location-delete"]').trigger('click');
    await flushPromises();

    expect(wrapper.find('[data-test="confirm-dialog"]').text()).toContain(
      'This location still holds 2 batches.',
    );
    expect(wrapper.find('[data-test="confirm-dialog-confirm"]').exists()).toBe(false);

    const batches = wrapper.find('[data-test="location-see-batches"]');
    expect(batches.text()).toBe('See its batches');
    expect(batches.attributes('href')).toBe('/items?location=loc-fridge');
  });

  it('deletes a location with no stock after one confirmation', async () => {
    await mountView();

    await row(kitchen.id).find('[data-test="location-delete"]').trigger('click');
    await wrapper.find('[data-test="confirm-dialog-confirm"]').trigger('click');
    await flushPromises();

    expect(vi.mocked(deleteLocation)).toHaveBeenCalledWith(kitchen.id);
    expect(vi.mocked(pushToast)).toHaveBeenCalled();
  });

  it('keeps a newer confirmation when an earlier delete is refused', async () => {
    listed = [
      { ...kitchen, batch_count: 0 },
      { ...fridge, batch_count: 0 },
    ];
    let refuseKitchen: (error: Error) => void = () => {};
    vi.mocked(deleteLocation).mockImplementation((id) =>
      id === kitchen.id
        ? new Promise<void>((_, reject) => {
            refuseKitchen = reject;
          })
        : Promise.resolve(),
    );
    await mountView();

    await row(kitchen.id).find('[data-test="location-delete"]').trigger('click');
    await wrapper.find('[data-test="confirm-dialog-confirm"]').trigger('click');
    await flushPromises();

    // The user opens another row's confirmation while the first request waits.
    await row(fridge.id).find('[data-test="location-delete"]').trigger('click');
    await flushPromises();
    expect(wrapper.find('[data-test="confirm-dialog"]').text()).toContain('Fridge');

    refuseKitchen(new ApiError(409, '/problems/location-has-batches', 'conflict'));
    await flushPromises();

    // The refusal is said, but the dialog still belongs to the newer request.
    expect(wrapper.find('[data-test="confirm-dialog"]').text()).toContain('Fridge');
    expect(wrapper.find('[data-test="confirm-dialog-confirm"]').exists()).toBe(true);
    expect(vi.mocked(pushToast)).toHaveBeenCalled();
  });

  it('turns a server refusal into the same dialog rather than a toast', async () => {
    // A stale row: the screen thinks the location is empty, the server does not.
    listed = [{ ...kitchen, batch_count: 0 }];
    vi.mocked(deleteLocation).mockRejectedValue(
      new ApiError(409, '/problems/location-has-batches', 'conflict'),
    );
    await mountView();

    await row(kitchen.id).find('[data-test="location-delete"]').trigger('click');
    await wrapper.find('[data-test="confirm-dialog-confirm"]').trigger('click');
    await flushPromises();

    expect(wrapper.find('[data-test="confirm-dialog"]').text()).toContain('still holds stock');
    expect(wrapper.find('[data-test="confirm-dialog-confirm"]').exists()).toBe(false);
    expect(wrapper.find('[data-test="location-see-batches"]').exists()).toBe(true);
    expect(vi.mocked(pushToast)).not.toHaveBeenCalled();
  });
});

describe('the collection in the URL', () => {
  it('reads the search, the order and the cursor from the URL', async () => {
    await mountView('/locations?q=fr&sort=-name&cursor=abc');

    expect(vi.mocked(listLocations)).toHaveBeenCalledWith(
      expect.objectContaining({ q: 'fr', sort: '-name', cursor: 'abc' }),
    );
  });

  it('writes the order to the URL through the one sort control', async () => {
    await mountView();

    const select = wrapper.find('[data-test="locations-sort"]');
    expect(select.exists()).toBe(true);

    // The control offers name, created and updated in both directions.
    expect(router.currentRoute.value.query.sort).toBe('name');
  });

  it('narrows the collection when the search changes, and puts it in the URL', async () => {
    await mountView();

    await wrapper.find('[data-test="locations-search"]').setValue('fridge');
    await new Promise((resolve) => setTimeout(resolve, 300));
    await flushPromises();

    expect(vi.mocked(listLocations)).toHaveBeenCalledWith(
      expect.objectContaining({ q: 'fridge' }),
    );
    expect(router.currentRoute.value.query.q).toBe('fridge');
  });

  it('offers Previous and Next from the links the API hands out', async () => {
    listed = [kitchen];
    vi.mocked(listLocations).mockImplementation(async () =>
      page([kitchen], { next: 'http://example.com/api/locations?cursor=next-1' }),
    );
    await mountView();

    expect(wrapper.find('[data-test="locations-previous"]').attributes('disabled')).toBeDefined();
    await wrapper.find('[data-test="locations-next"]').trigger('click');
    await flushPromises();

    expect(router.currentRoute.value.query.cursor).toBe('next-1');
  });
});

describe('the states', () => {
  it('offers the first job when there are no locations', async () => {
    listed = [];
    await mountView();

    const empty = wrapper.find('[data-test="locations-empty"]');
    expect(empty.exists()).toBe(true);
    expect(empty.text()).toContain('No locations yet');
    expect(wrapper.find('[data-test="new-location"]').attributes('href')).toBe('/locations/new');
  });

  it('names the search when nothing matches it', async () => {
    listed = [];
    await mountView('/locations?q=attic');

    expect(wrapper.find('[data-test="locations-no-results"]').text()).toContain(
      'No locations match this search.',
    );
  });
});

describe('the toolbar', () => {
  it('aligns the search box and the Select button with the labelled sort control', async () => {
    await mountView();

    expect(wrapper.find('[data-test="locations-toolbar"]').classes()).toContain('items-end');
  });
});
