import { flushPromises, mount, type VueWrapper } from '@vue/test-utils';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { createI18n } from 'vue-i18n';
import { createMemoryHistory, createRouter, type Router } from 'vue-router';

import {
  ApiError,
  createLocation,
  findLocation,
  listLocations,
  updateLocation,
  type Location,
  type Page,
} from '../api';
import { en } from '../locales/en';
import { pushToast } from '../toast';
import LocationFormView from './LocationFormView.vue';

vi.mock('../api', async () => {
  const actual = await vi.importActual<typeof import('../api')>('../api');

  return {
    ...actual,
    createLocation: vi.fn(),
    findLocation: vi.fn(),
    listLocations: vi.fn(),
    updateLocation: vi.fn(),
  };
});

vi.mock('../toast', () => ({ pushToast: vi.fn() }));

const kitchen = makeLocation({ id: 'loc-kitchen', name: 'Kitchen' });
const fridge = makeLocation({
  id: 'loc-fridge',
  name: 'Fridge',
  description: 'Cold things',
  expiration_notify_days: 3,
  parent: { id: kitchen.id, name: kitchen.name },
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

function page(items: Location[]): Page<Location> {
  return {
    items,
    self: 'http://example.com/api/locations?limit=100&sort=name',
    first: 'http://example.com/api/locations?limit=100&sort=name',
    last: 'http://example.com/api/locations?limit=100&sort=name',
    query: { sort: 'name' },
  };
}

let wrapper: VueWrapper;
let router: Router;

async function mountForm(path: string): Promise<void> {
  router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/locations', name: 'locations', component: { template: '<div />' } },
      { path: '/locations/new', name: 'location-new', component: LocationFormView },
      { path: '/locations/:id', name: 'location-edit', component: LocationFormView },
    ],
  });
  await router.push(path);
  await router.isReady();

  const i18n = createI18n({ legacy: false, locale: 'en', messages: { en } });

  wrapper = mount(LocationFormView, {
    attachTo: document.body,
    global: { plugins: [router, i18n] },
  });
  await flushPromises();
}

beforeEach(() => {
  vi.clearAllMocks();

  vi.mocked(listLocations).mockResolvedValue(page([kitchen, fridge]));
  vi.mocked(findLocation).mockImplementation(async (id) =>
    [kitchen, fridge].find((location) => location.id === id),
  );
  vi.mocked(createLocation).mockImplementation(async (input) =>
    makeLocation({ id: 'loc-new', name: input.name }),
  );
  vi.mocked(updateLocation).mockImplementation(async (id, patch) =>
    makeLocation({ id, name: patch.name ?? '' }),
  );
});

afterEach(() => {
  wrapper?.unmount();
  document.body.innerHTML = '';
});

describe('the location page', () => {
  it('is its own route, with a breadcrumb back to the collection', async () => {
    await mountForm('/locations/new');

    expect(wrapper.find('[data-test="location-breadcrumb"]').attributes('href')).toBe('/locations');
    expect(wrapper.find('h1').text()).toBe('New location');
    expect(wrapper.find('[data-test="location-name"]').exists()).toBe(true);
    expect(wrapper.find('[data-test="location-actions"]').exists()).toBe(true);
  });

  it('creates the first location with one Save and lands back on the collection', async () => {
    await mountForm('/locations/new');

    await wrapper.find('[data-test="location-name"]').setValue('Pantry');
    await wrapper.find('[data-test="location-notify-days"]').setValue(4);
    await wrapper.find('[data-test="location-save"]').trigger('click');
    await flushPromises();

    expect(vi.mocked(createLocation)).toHaveBeenCalledWith({
      name: 'Pantry',
      description: '',
      expiration_notify_days: 4,
      parent_id: null,
    });
    expect(vi.mocked(pushToast)).toHaveBeenCalled();
    expect(router.currentRoute.value.name).toBe('locations');
  });

  it('marks the first invalid field and moves focus to it', async () => {
    await mountForm('/locations/new');

    await wrapper.find('[data-test="location-save"]').trigger('click');
    await flushPromises();

    expect(wrapper.find('[data-test="location-name-error"]').text()).toBe(
      'This field is required.',
    );
    expect(document.activeElement?.id).toBe('location-name');
    expect(vi.mocked(createLocation)).not.toHaveBeenCalled();
  });

  it('keeps every value and offers Retry when the save fails', async () => {
    vi.mocked(createLocation).mockRejectedValue(
      new ApiError(422, '/problems/invalid-input', 'invalid', [
        { field: 'name', rule: 'unique' },
      ]),
    );
    await mountForm('/locations/new');

    await wrapper.find('[data-test="location-name"]').setValue('Pantry');
    await wrapper.find('[data-test="location-save"]').trigger('click');
    await flushPromises();

    expect(wrapper.find('[data-test="location-name"]').element).toHaveProperty('value', 'Pantry');
    expect(wrapper.find('[data-test="location-name-error"]').text()).toBe(
      'This value is already in use.',
    );
    expect(wrapper.find('[data-test="location-error"]').exists()).toBe(true);
    expect(wrapper.find('[data-test="location-retry"]').exists()).toBe(true);
  });
});

describe('editing a location', () => {
  it('loads the record into the page', async () => {
    await mountForm('/locations/loc-fridge');

    expect(vi.mocked(findLocation)).toHaveBeenCalledWith('loc-fridge');
    expect(wrapper.find('[data-test="location-name"]').element).toHaveProperty('value', 'Fridge');
    expect(wrapper.find('[data-test="location-description"]').element).toHaveProperty(
      'value',
      'Cold things',
    );
    expect(wrapper.find('[data-test="location-notify-days"]').element).toHaveProperty('value', '3');
  });

  it('saves the whole location through one PATCH', async () => {
    await mountForm('/locations/loc-fridge');

    await wrapper.find('[data-test="location-name"]').setValue('Freezer');
    await wrapper.find('[data-test="location-save"]').trigger('click');
    await flushPromises();

    expect(vi.mocked(updateLocation)).toHaveBeenCalledWith('loc-fridge', {
      name: 'Freezer',
      description: 'Cold things',
      expiration_notify_days: 3,
      parent_id: 'loc-kitchen',
    });
  });

  it('says the record is gone when the id names nothing', async () => {
    vi.mocked(findLocation).mockResolvedValue(undefined);
    await mountForm('/locations/loc-gone');

    expect(wrapper.find('[data-test="location-load-error"]').text()).toContain(
      'This record no longer exists.',
    );
  });

  it('keeps a location answered for a route the form has left', async () => {
    // The lookup for the first location is still pending when the route moves on.
    let resolveFridge: (value: Location | undefined) => void = () => {};
    vi.mocked(findLocation).mockImplementation((id) => {
      if (id === 'loc-fridge') {
        return new Promise<Location | undefined>((resolve) => {
          resolveFridge = resolve;
        });
      }
      return Promise.resolve(kitchen);
    });

    await mountForm('/locations/loc-fridge');

    await router.push('/locations/loc-kitchen');
    await flushPromises();

    resolveFridge(fridge);
    await flushPromises();

    expect(wrapper.find('[data-test="location-name"]').element).toHaveProperty('value', 'Kitchen');
  });
});
