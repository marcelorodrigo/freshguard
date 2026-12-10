import { flushPromises, mount, type VueWrapper } from '@vue/test-utils';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { createI18n } from 'vue-i18n';
import { createMemoryHistory, createRouter, type Router } from 'vue-router';

import {
  ApiError,
  createBatch,
  createItem,
  deleteBatch,
  getItem,
  listLocations,
  listTags,
  lookupBarcode,
  updateBatch,
  updateItem,
  type BarcodeLookup,
  type Batch,
  type ItemDetail,
  type Location,
  type Page,
} from '../api';
import AppSelect from '../components/AppSelect.vue';
import { en } from '../locales/en';
import { pushToast } from '../toast';
import ItemFormView from './ItemFormView.vue';

vi.mock('../api', async () => {
  const actual = await vi.importActual<typeof import('../api')>('../api');

  return {
    ...actual,
    createBatch: vi.fn(),
    createItem: vi.fn(),
    deleteBatch: vi.fn(),
    getItem: vi.fn(),
    listLocations: vi.fn(),
    listTags: vi.fn(),
    lookupBarcode: vi.fn(),
    updateBatch: vi.fn(),
    updateItem: vi.fn(),
  };
});

vi.mock('../toast', () => ({ pushToast: vi.fn() }));

vi.mock('../components/BarcodeScanner.vue', () => ({
  default: {
    name: 'BarcodeScanner',
    props: { open: Boolean },
    emits: ['detected', 'close'],
    template: '<div v-if="open" data-test="scanner-stub" />',
  },
}));

const location: Location = {
  id: 'loc-fridge',
  name: 'Fridge',
  description: '',
  expiration_notify_days: 0,
  parent: null,
  batch_count: 0,
  created_at: '2026-01-24T08:27:26Z',
  updated_at: '2026-01-24T08:27:26Z',
};

/** One page of the location collection, with the link that resumes past it. */
function locationPage(items: Location[], next?: string): Page<Location> {
  return {
    items,
    self: 'http://example.com/api/locations?limit=100&sort=name',
    first: 'http://example.com/api/locations?limit=100&sort=name',
    next,
    last: 'http://example.com/api/locations?limit=100&sort=name',
    query: { sort: 'name' },
  };
}

function makeBatch(id: string, expiresAt: string, quantity: number): Batch {
  return {
    id,
    item_id: 'item-1',
    location: { id: location.id, name: location.name },
    expires_at: expiresAt,
    quantity,
    created_at: '2026-01-24T08:27:26Z',
    updated_at: '2026-01-24T08:27:26Z',
  };
}

function detail(batches: Batch[]): ItemDetail {
  return {
    id: 'item-1',
    name: 'Whole milk',
    barcode: '',
    description: '',
    tags: [],
    quantity: batches.reduce((total, batch) => total + batch.quantity, 0),
    earliest_expiration: batches[0]?.expires_at ?? '',
    batch_count: batches.length,
    created_at: '2026-01-24T08:27:26Z',
    updated_at: '2026-01-24T08:27:26Z',
    batches,
  };
}

let current: ItemDetail;
let wrapper: VueWrapper;
let router: Router;

async function mountPath(path: string, attach = false): Promise<void> {
  router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/items', name: 'items', component: { template: '<div />' } },
      { path: '/items/new', name: 'item-new', component: ItemFormView },
      { path: '/items/:id', name: 'item-edit', component: ItemFormView },
      { path: '/locations', name: 'locations', component: { template: '<div />' } },
    ],
  });
  await router.push(path);
  await router.isReady();

  const i18n = createI18n({ legacy: false, locale: 'en', messages: { en } });

  wrapper = mount(ItemFormView, {
    attachTo: attach ? document.body : undefined,
    global: { plugins: [router, i18n] },
  });
  await flushPromises();
}

async function mountView(): Promise<void> {
  await mountPath('/items/item-1');
}

beforeEach(() => {
  vi.clearAllMocks();

  current = detail([makeBatch('batch-2', '2026-02-10', 3), makeBatch('batch-1', '2026-02-01', 2)]);

  vi.mocked(getItem).mockImplementation(async () => current);
  vi.mocked(listTags).mockResolvedValue([]);
  vi.mocked(listLocations).mockResolvedValue(locationPage([location]));
});

describe('ItemFormView batches', () => {
  it('lists batches by expiry ascending with location and quantity', async () => {
    await mountView();

    const rows = wrapper.findAll('[data-test="batch-row"]');
    expect(rows).toHaveLength(2);
    expect(rows[0]?.find('[data-test="batch-location-value"]').text()).toBe('Fridge');
    expect(rows[0]?.find('[data-test="batch-expires-value"]').text()).toBe('01-02-2026');
    expect(rows[0]?.find('[data-test="batch-quantity-value"]').text()).toBe('2');
    expect(rows[1]?.find('[data-test="batch-expires-value"]').text()).toBe('10-02-2026');

    const headers = wrapper.findAll('th');
    expect(headers).toHaveLength(4);
    for (const header of headers) {
      expect(header.attributes('scope')).toBe('col');
    }

    expect(wrapper.find('[data-test="batch-created-toggle"]').exists()).toBe(false);
    expect(wrapper.find('[data-test="batch-created"]').exists()).toBe(false);
  });

  it('rejects a quantity below one before calling the API', async () => {
    await mountView();

    await wrapper.find('[data-test="new-batch"]').trigger('click');
    await wrapper.find('[data-test="batch-quantity"]').setValue(0);
    await wrapper.find('[data-test="batch-save"]').trigger('click');

    expect(createBatch).not.toHaveBeenCalled();
    expect(wrapper.find('[data-test="batch-save"]').exists()).toBe(true);
    expect(wrapper.text()).toContain(en.errors.min);
  });

  it('creates a batch with the default expiry and refreshes the item quantity', async () => {
    await mountView();

    await wrapper.find('[data-test="new-batch"]').trigger('click');

    expect(wrapper.findComponent(AppSelect).props('modelValue')).toBe(location.id);

    const expected = new Date();
    expected.setDate(expected.getDate() + 7);
    const expectedExpiry = [
      expected.getFullYear(),
      String(expected.getMonth() + 1).padStart(2, '0'),
      String(expected.getDate()).padStart(2, '0'),
    ].join('-');
    expect((wrapper.find('[data-test="batch-expires"]').element as HTMLInputElement).value).toBe(
      expectedExpiry,
    );

    await wrapper.find('[data-test="batch-quantity"]').setValue(1);
    vi.mocked(createBatch).mockImplementation(async () => {
      const created = makeBatch('batch-3', '2026-02-20', 1);
      current = detail([...current.batches, created]);
      return created;
    });

    await wrapper.find('[data-test="batch-save"]').trigger('click');
    await flushPromises();

    expect(createBatch).toHaveBeenCalledWith('item-1', {
      location_id: location.id,
      expires_at: expectedExpiry,
      quantity: 1,
    });
    expect(getItem).toHaveBeenCalledTimes(2);
    expect(wrapper.find('[data-test="item-quantity"]').text()).toBe('6');
    expect(wrapper.findAll('[data-test="batch-row"]')).toHaveLength(3);
    expect(pushToast).toHaveBeenCalledWith({ level: 'success', title: en.items.batchCreated });
  });

  it('deletes a batch and recomputes the item quantity', async () => {
    await mountView();

    await wrapper.findAll('[data-test="batch-delete"]')[0]?.trigger('click');
    vi.mocked(deleteBatch).mockImplementation(async () => {
      current = detail([makeBatch('batch-2', '2026-02-10', 3)]);
    });

    await wrapper.find('[data-test="confirm-dialog-confirm"]').trigger('click');
    await flushPromises();

    expect(deleteBatch).toHaveBeenCalledWith('batch-1');
    expect(wrapper.find('[data-test="item-quantity"]').text()).toBe('3');
    expect(wrapper.findAll('[data-test="batch-row"]')).toHaveLength(1);
  });

  it('loads every page of locations for the picker', async () => {
    const freezer: Location = { ...location, id: 'loc-freezer', name: 'Freezer' };
    vi.mocked(listLocations)
      .mockResolvedValueOnce(
        locationPage([location], 'http://example.com/api/locations?cursor=page2&limit=100&sort=name'),
      )
      .mockResolvedValueOnce(locationPage([freezer]));

    await mountView();

    expect(listLocations).toHaveBeenNthCalledWith(
      1,
      expect.objectContaining({ limit: 100 }),
    );
    expect(listLocations).toHaveBeenNthCalledWith(
      2,
      expect.objectContaining({ limit: 100, cursor: 'page2' }),
    );

    await wrapper.find('[data-test="new-batch"]').trigger('click');
    const options = wrapper.findComponent(AppSelect).props('options') as readonly { label: string }[];
    expect(options.map((option) => option.label)).toContain('Freezer');
  });

  it('separates a failed location load from an empty one and retries', async () => {
    vi.mocked(listLocations).mockRejectedValueOnce(new Error('down'));
    await mountView();

    await wrapper.find('[data-test="new-batch"]').trigger('click');
    expect(wrapper.find('[data-test="batches-locations-error"]').exists()).toBe(true);
    expect(wrapper.find('[data-test="batches-no-locations"]').exists()).toBe(false);
    expect(
      (wrapper.find('[data-test="batch-save"]').element as HTMLButtonElement).disabled,
    ).toBe(false);

    vi.mocked(listLocations).mockResolvedValueOnce(locationPage([]));
    await wrapper.find('[data-test="batches-locations-retry"]').trigger('click');
    await flushPromises();

    expect(wrapper.find('[data-test="batches-locations-error"]').exists()).toBe(false);
    expect(wrapper.find('[data-test="batches-no-locations"]').exists()).toBe(true);
  });

  it('does not repeat a successful create when the refresh fails', async () => {
    await mountView();

    const created = makeBatch('batch-3', '2026-02-20', 1);
    vi.mocked(createBatch).mockResolvedValue(created);
    vi.mocked(getItem)
      .mockRejectedValueOnce(new Error('down'))
      .mockResolvedValueOnce(detail([...current.batches, created]));

    await wrapper.find('[data-test="new-batch"]').trigger('click');
    await wrapper.find('[data-test="batch-quantity"]').setValue(1);
    await wrapper.find('[data-test="batch-save"]').trigger('click');
    await flushPromises();

    expect(createBatch).toHaveBeenCalledTimes(1);
    expect(wrapper.find('[data-test="batch-save"]').exists()).toBe(false);
    expect(wrapper.find('[data-test="batches-refresh-error"]').exists()).toBe(true);

    await wrapper.find('[data-test="batches-refresh-retry"]').trigger('click');
    await flushPromises();

    expect(createBatch).toHaveBeenCalledTimes(1);
    expect(getItem).toHaveBeenCalledTimes(3);
    expect(wrapper.find('[data-test="batches-refresh-error"]').exists()).toBe(false);
    expect(wrapper.findAll('[data-test="batch-row"]')).toHaveLength(3);
  });

  it('does not repeat a successful delete when the refresh fails', async () => {
    await mountView();

    const remaining = detail([makeBatch('batch-2', '2026-02-10', 3)]);
    vi.mocked(deleteBatch).mockResolvedValue(undefined);
    vi.mocked(getItem)
      .mockRejectedValueOnce(new Error('down'))
      .mockResolvedValueOnce(remaining);

    await wrapper.findAll('[data-test="batch-delete"]')[0]?.trigger('click');
    await wrapper.find('[data-test="confirm-dialog-confirm"]').trigger('click');
    await flushPromises();

    expect(deleteBatch).toHaveBeenCalledTimes(1);
    expect(wrapper.findAll('[data-test="batch-row"]')).toHaveLength(1);
    expect(wrapper.find('[data-test="item-quantity"]').text()).toBe('3');
    expect(wrapper.find('[data-test="batches-refresh-error"]').exists()).toBe(true);

    await wrapper.find('[data-test="batches-refresh-retry"]').trigger('click');
    await flushPromises();

    expect(deleteBatch).toHaveBeenCalledTimes(1);
    expect(getItem).toHaveBeenCalledTimes(3);
    expect(wrapper.findAll('[data-test="batch-row"]')).toHaveLength(1);
  });

  it('disables form switching while a save is in flight', async () => {
    await mountView();

    let resolveCreate: (batch: Batch) => void = () => {};
    vi.mocked(createBatch).mockImplementation(
      () =>
        new Promise<Batch>((resolve) => {
          resolveCreate = resolve;
        }),
    );

    await wrapper.find('[data-test="new-batch"]').trigger('click');
    await wrapper.find('[data-test="batch-save"]').trigger('click');
    await flushPromises();

    expect(
      (wrapper.find('[data-test="new-batch"]').element as HTMLButtonElement).disabled,
    ).toBe(true);
    expect(
      (wrapper.find('[data-test="batch-cancel"]').element as HTMLButtonElement).disabled,
    ).toBe(true);
    expect(
      (wrapper.find('[data-test="batch-save"]').element as HTMLButtonElement).disabled,
    ).toBe(true);
    expect(
      (wrapper.find('[data-test="batch-edit"]').element as HTMLButtonElement).disabled,
    ).toBe(true);

    resolveCreate(makeBatch('batch-3', '2026-02-20', 1));
    await flushPromises();

    expect(wrapper.find('[data-test="batch-save"]').exists()).toBe(false);
  });

  it('ignores a refresh response for a route that is no longer active', async () => {
    await mountView();

    const other: ItemDetail = {
      ...detail([]),
      id: 'item-2',
      name: 'Bread',
    };
    let resolveOld: (value: ItemDetail) => void = () => {};

    vi.mocked(createBatch).mockResolvedValue(makeBatch('batch-3', '2026-02-20', 1));
    vi.mocked(getItem).mockImplementation((id) => {
      if (id === 'item-2') {
        return Promise.resolve(other);
      }
      return new Promise<ItemDetail>((resolve) => {
        resolveOld = resolve;
      });
    });

    await wrapper.find('[data-test="new-batch"]').trigger('click');
    await wrapper.find('[data-test="batch-save"]').trigger('click');
    await flushPromises();

    await router.push('/items/item-2');
    await flushPromises();

    expect(
      (wrapper.find('[data-test="item-name"]').element as HTMLInputElement).value,
    ).toBe('Bread');

    resolveOld(detail([...current.batches, makeBatch('batch-3', '2026-02-20', 1)]));
    await flushPromises();

    expect(
      (wrapper.find('[data-test="item-name"]').element as HTMLInputElement).value,
    ).toBe('Bread');
  });

  it('edits a batch and pre-fills the form', async () => {
    await mountView();

    await wrapper.findAll('[data-test="batch-edit"]')[0]?.trigger('click');
    expect((wrapper.find('[data-test="batch-quantity"]').element as HTMLInputElement).value).toBe('2');
    expect((wrapper.find('[data-test="batch-expires"]').element as HTMLInputElement).value).toBe(
      '2026-02-01',
    );
    expect(wrapper.findComponent(AppSelect).props('modelValue')).toBe(location.id);

    await wrapper.find('[data-test="batch-quantity"]').setValue(5);
    vi.mocked(updateBatch).mockResolvedValue(makeBatch('batch-1', '2026-02-01', 5));

    await wrapper.find('[data-test="batch-save"]').trigger('click');
    await flushPromises();

    expect(updateBatch).toHaveBeenCalledWith('batch-1', {
      location_id: location.id,
      expires_at: '2026-02-01',
      quantity: 5,
    });
  });
});


describe('ItemFormView barcode lookup', () => {
  it('rejects an invalid barcode before calling the API', async () => {
    await mountView();

    const barcode = wrapper.find('[data-test="item-barcode"]');
    await barcode.setValue('123');
    await barcode.trigger('blur');
    await flushPromises();

    expect(lookupBarcode).not.toHaveBeenCalled();
    expect(pushToast).toHaveBeenCalledWith({
      level: 'warning',
      title: en.barcode.invalidTitle,
      body: en.barcode.invalidBody,
    });
  });

  it('fills only the empty fields and names them in the toast', async () => {
    await mountView();
    vi.mocked(lookupBarcode).mockResolvedValue({
      status: 'success',
      name: 'Nutella',
      description: 'Hazelnut spread',
      tags: ['spreads', 'breakfasts'],
    });

    const barcode = wrapper.find('[data-test="item-barcode"]');
    await barcode.setValue('3017620422003');
    await barcode.trigger('blur');
    await flushPromises();

    expect(lookupBarcode).toHaveBeenCalledWith('3017620422003');
    expect((wrapper.find('[data-test="item-name"]').element as HTMLInputElement).value).toBe(
      'Whole milk',
    );
    expect(
      (wrapper.find('[data-test="item-description"]').element as HTMLTextAreaElement).value,
    ).toBe('Hazelnut spread');
    expect(wrapper.text()).toContain('spreads');
    expect(wrapper.text()).toContain('breakfasts');
    expect(pushToast).toHaveBeenCalledWith({
      level: 'success',
      title: en.barcode.loadedTitle,
      body: 'Populated: description, tags',
    });
  });

  it('says the product was found when no field was empty', async () => {
    current = {
      ...detail([]),
      description: 'Milk',
      tags: ['dairy'],
    };
    await mountView();
    vi.mocked(lookupBarcode).mockResolvedValue({
      status: 'success',
      name: 'Nutella',
      description: 'Hazelnut spread',
      tags: ['spreads'],
    });

    const barcode = wrapper.find('[data-test="item-barcode"]');
    await barcode.setValue('3017620422003');
    await barcode.trigger('blur');
    await flushPromises();

    expect(
      (wrapper.find('[data-test="item-description"]').element as HTMLTextAreaElement).value,
    ).toBe('Milk');
    expect(wrapper.text()).toContain('dairy');
    expect(wrapper.text()).not.toContain('spreads');
    expect(pushToast).toHaveBeenCalledWith({
      level: 'info',
      title: en.barcode.foundTitle,
      body: en.barcode.foundBody,
    });
  });

  it('shows the not-found toast', async () => {
    await mountView();
    vi.mocked(lookupBarcode).mockRejectedValue(
      new ApiError(404, '/problems/not-found', 'Not Found'),
    );

    const barcode = wrapper.find('[data-test="item-barcode"]');
    await barcode.setValue('3017620422003');
    await barcode.trigger('blur');
    await flushPromises();

    expect(pushToast).toHaveBeenCalledWith({
      level: 'warning',
      title: en.barcode.notFoundTitle,
      body: en.barcode.notFoundBody,
    });
  });

  it('shows the upstream-unavailable toast', async () => {
    await mountView();
    vi.mocked(lookupBarcode).mockRejectedValue(
      new ApiError(502, '/problems/upstream-unavailable', 'Upstream Unavailable'),
    );

    const barcode = wrapper.find('[data-test="item-barcode"]');
    await barcode.setValue('3017620422003');
    await barcode.trigger('blur');
    await flushPromises();

    expect(pushToast).toHaveBeenCalledWith({
      level: 'error',
      title: en.barcode.upstreamTitle,
      body: en.barcode.upstreamBody,
    });
  });

  it('skips an empty or unchanged barcode', async () => {
    current = {
      ...detail([]),
      barcode: '3017620422003',
    };
    await mountView();

    const barcode = wrapper.find('[data-test="item-barcode"]');
    await barcode.trigger('blur');
    await flushPromises();
    expect(lookupBarcode).not.toHaveBeenCalled();

    await barcode.setValue('');
    await barcode.trigger('blur');
    await flushPromises();
    expect(lookupBarcode).not.toHaveBeenCalled();

    vi.mocked(lookupBarcode).mockRejectedValue(
      new ApiError(404, '/problems/not-found', 'Not Found'),
    );
    await barcode.setValue('3017620422003');
    await barcode.trigger('blur');
    await flushPromises();
    expect(lookupBarcode).toHaveBeenCalledTimes(1);

    await barcode.trigger('blur');
    await flushPromises();
    expect(lookupBarcode).toHaveBeenCalledTimes(1);
  });

  it('looks up a code from the scanner and keeps manual entry available', async () => {
    await mountPath('/items/new');
    vi.mocked(lookupBarcode).mockResolvedValue({
      status: 'success',
      name: 'Nutella',
    });

    await wrapper.find('[data-test="barcode-scan"]').trigger('click');

    const scanner = wrapper.findComponent({ name: 'BarcodeScanner' });
    expect(scanner.props('open')).toBe(true);
    scanner.vm.$emit('detected', '3017620422003');
    await flushPromises();

    expect((wrapper.find('[data-test="item-barcode"]').element as HTMLInputElement).value).toBe(
      '3017620422003',
    );
    expect(lookupBarcode).toHaveBeenCalledWith('3017620422003');
    expect((wrapper.find('[data-test="item-name"]').element as HTMLInputElement).value).toBe(
      'Nutella',
    );
    expect(wrapper.find('[data-test="item-barcode"]').exists()).toBe(true);
    expect(scanner.props('open')).toBe(false);
  });

  it('treats a saved barcode as unchanged', async () => {
    await mountView();
    vi.mocked(updateItem).mockResolvedValue({
      ...detail([]),
      barcode: '3017620422003',
    });

    const barcode = wrapper.find('[data-test="item-barcode"]');
    await barcode.setValue('3017620422003');
    await wrapper.find('form').trigger('submit');
    await flushPromises();

    expect(updateItem).toHaveBeenCalledWith('item-1', expect.objectContaining({
      barcode: '3017620422003',
    }));

    await barcode.trigger('blur');
    await flushPromises();

    expect(lookupBarcode).not.toHaveBeenCalled();
  });

  it('clears the pending indicator when the code changes mid-flight', async () => {
    await mountView();

    let resolveFirst: (value: BarcodeLookup) => void = () => {};
    vi.mocked(lookupBarcode).mockImplementationOnce(
      () =>
        new Promise<BarcodeLookup>((resolve) => {
          resolveFirst = resolve;
        }),
    );

    const barcode = wrapper.find('[data-test="item-barcode"]');
    await barcode.setValue('11111111');
    await barcode.trigger('blur');
    await flushPromises();
    expect(wrapper.find('[data-test="barcode-looking-up"]').exists()).toBe(true);

    await barcode.setValue('22222222');
    resolveFirst({ status: 'success', description: 'First' });
    await flushPromises();

    expect(wrapper.find('[data-test="barcode-looking-up"]').exists()).toBe(false);
    expect(
      (wrapper.find('[data-test="item-description"]').element as HTMLTextAreaElement).value,
    ).toBe('');
  });

  it('skips a scanned barcode that is already in the field', async () => {
    current = {
      ...detail([]),
      barcode: '3017620422003',
    };
    await mountView();

    await wrapper.find('[data-test="barcode-scan"]').trigger('click');
    wrapper.findComponent({ name: 'BarcodeScanner' }).vm.$emit('detected', '3017620422003');
    await flushPromises();

    expect(lookupBarcode).not.toHaveBeenCalled();
  });

  it('ignores a response for a barcode the user has already replaced', async () => {
    await mountView();

    let resolveFirst: (value: BarcodeLookup) => void = () => {};
    vi.mocked(lookupBarcode)
      .mockImplementationOnce(
        () =>
          new Promise<BarcodeLookup>((resolve) => {
            resolveFirst = resolve;
          }),
      )
      .mockResolvedValueOnce({ status: 'success', description: 'Second' });

    const barcode = wrapper.find('[data-test="item-barcode"]');
    await barcode.setValue('11111111');
    await barcode.trigger('blur');
    await flushPromises();

    await barcode.setValue('22222222');
    await barcode.trigger('blur');
    await flushPromises();

    resolveFirst({ status: 'success', description: 'First' });
    await flushPromises();

    expect(
      (wrapper.find('[data-test="item-description"]').element as HTMLTextAreaElement).value,
    ).toBe('Second');
  });
});

describe('ItemFormView one page per intent', () => {
  async function mountCreate(attach = false): Promise<void> {
    await mountPath('/items/new', attach);
  }

  function isoDate(offset: number): string {
    const date = new Date();
    date.setDate(date.getDate() + offset);
    return [
      date.getFullYear(),
      String(date.getMonth() + 1).padStart(2, '0'),
      String(date.getDate()).padStart(2, '0'),
    ].join('-');
  }

  it('creates the Item and its first batch in one request with a client id', async () => {
    await mountCreate();
    vi.mocked(createItem).mockResolvedValue({ ...detail([]), id: 'client-1' });

    await wrapper.find('[data-test="item-name"]').setValue('Milk');
    await wrapper.find('[data-test="item-save"]').trigger('submit');
    await flushPromises();

    expect(createItem).toHaveBeenCalledTimes(1);
    const input = vi.mocked(createItem).mock.calls[0]?.[0];
    expect(input?.id).toMatch(
      /^[0-9a-f]{8}-[0-9a-f]{4}-7[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/,
    );
    expect(input?.name).toBe('Milk');
    expect(input?.batch).toEqual({
      location_id: location.id,
      expires_at: expect.stringMatching(/^\d{4}-\d{2}-\d{2}$/) as string,
      quantity: 1,
    });
  });

  it('keeps every typed value and retries with the same client id', async () => {
    await mountCreate();
    vi.mocked(createItem)
      .mockRejectedValueOnce(new ApiError(500, '/problems/internal', 'Internal'))
      .mockResolvedValueOnce({ ...detail([]), id: 'client-1' });

    await wrapper.find('[data-test="item-name"]').setValue('Milk');
    await wrapper.find('[data-test="item-save"]').trigger('submit');
    await flushPromises();

    expect(wrapper.find('[data-test="item-error"]').exists()).toBe(true);
    expect((wrapper.find('[data-test="item-name"]').element as HTMLInputElement).value).toBe('Milk');

    await wrapper.find('[data-test="item-retry"]').trigger('click');
    await flushPromises();

    expect(createItem).toHaveBeenCalledTimes(2);
    const first = vi.mocked(createItem).mock.calls[0]?.[0];
    const second = vi.mocked(createItem).mock.calls[1]?.[0];
    expect(second?.id).toBe(first?.id);
    expect(second?.name).toBe('Milk');
  });

  it('resends the original payload after an ambiguous create and keeps the edits for Save', async () => {
    await mountCreate();
    vi.mocked(createItem)
      .mockRejectedValueOnce(new ApiError(500, '/problems/internal', 'Internal'))
      .mockResolvedValueOnce({ ...detail([]), id: 'client-1', name: 'Milk' });
    vi.mocked(updateItem).mockResolvedValue({ ...detail([]), id: 'client-1', name: 'Milk two' });

    await wrapper.find('[data-test="item-name"]').setValue('Milk');
    await wrapper.find('[data-test="item-save"]').trigger('submit');
    await flushPromises();

    // The response was lost, so the server may already hold `Milk`.
    await wrapper.find('[data-test="item-name"]').setValue('Milk two');
    await wrapper.find('[data-test="item-retry"]').trigger('click');
    await flushPromises();

    const first = vi.mocked(createItem).mock.calls[0]?.[0];
    const second = vi.mocked(createItem).mock.calls[1]?.[0];
    expect(second?.id).toBe(first?.id);
    expect(second?.name).toBe('Milk');
    expect(pushToast).toHaveBeenCalledWith({ level: 'info', title: en.items.createdWithChanges });
    expect(router.currentRoute.value.name).toBe('item-edit');
    expect((wrapper.find('[data-test="item-name"]').element as HTMLInputElement).value).toBe(
      'Milk two',
    );

    // The edits are still unsaved, and Save now updates the confirmed Item.
    await wrapper.find('[data-test="item-save"]').trigger('submit');
    await flushPromises();

    expect(updateItem).toHaveBeenCalledWith(
      'client-1',
      expect.objectContaining({ name: 'Milk two' }),
    );
  });

  it('allows a corrected create after a validation refusal, keeping the same id', async () => {
    await mountCreate();
    vi.mocked(createItem)
      .mockRejectedValueOnce(
        new ApiError(422, '/problems/validation-failed', 'Invalid', [
          { field: 'name', rule: 'max' },
        ]),
      )
      .mockResolvedValueOnce({ ...detail([]), id: 'client-1', name: 'Milk two' });

    await wrapper.find('[data-test="item-name"]').setValue('Milk');
    await wrapper.find('[data-test="item-save"]').trigger('submit');
    await flushPromises();

    await wrapper.find('[data-test="item-name"]').setValue('Milk two');
    await wrapper.find('[data-test="item-retry"]').trigger('click');
    await flushPromises();

    const first = vi.mocked(createItem).mock.calls[0]?.[0];
    const second = vi.mocked(createItem).mock.calls[1]?.[0];
    expect(second?.id).toBe(first?.id);
    expect(second?.name).toBe('Milk two');
    expect(router.currentRoute.value.name).toBe('items');
  });

  it('does not navigate away from a draft opened while a create is in flight', async () => {
    await mountCreate();

    let resolveCreate: (item: ItemDetail) => void = () => {};
    vi.mocked(createItem).mockImplementation(
      () =>
        new Promise<ItemDetail>((resolve) => {
          resolveCreate = resolve;
        }),
    );

    await wrapper.find('[data-test="item-name"]').setValue('Milk');
    await wrapper.find('[data-test="item-save"]').trigger('submit');
    await flushPromises();

    // Cancel, then open Add again while the first request is unanswered.
    await router.push('/items');
    await router.push('/items/new');
    await flushPromises();

    resolveCreate({ ...detail([]), id: 'client-1' });
    await flushPromises();

    expect(router.currentRoute.value.name).toBe('item-new');
    expect((wrapper.find('[data-test="item-name"]').element as HTMLInputElement).value).toBe('');
  });

  it('moves focus to the first invalid field on submit', async () => {
    await mountCreate(true);

    await wrapper.find('[data-test="item-save"]').trigger('submit');
    await flushPromises();

    expect(wrapper.find('[data-test="item-name-error"]').text()).toBe(en.errors.required);
    expect(document.activeElement?.id).toBe('item-name');
    document.body.innerHTML = '';
  });

  it('runs the three expiry shortcuts on the first batch', async () => {
    await mountCreate();

    await wrapper.find('[data-test="first-batch-expires-today"]').trigger('click');
    expect((wrapper.find('[data-test="first-batch-expires"]').element as HTMLInputElement).value)
      .toBe(isoDate(0));

    await wrapper.find('[data-test="first-batch-expires-tomorrow"]').trigger('click');
    expect((wrapper.find('[data-test="first-batch-expires"]').element as HTMLInputElement).value)
      .toBe(isoDate(1));

    await wrapper.find('[data-test="first-batch-expires-week"]').trigger('click');
    expect((wrapper.find('[data-test="first-batch-expires"]').element as HTMLInputElement).value)
      .toBe(isoDate(7));
  });

  it('floors the quantity stepper at one', async () => {
    await mountCreate();

    const quantity = () =>
      (wrapper.find('[data-test="first-batch-quantity"]').element as HTMLInputElement).value;

    expect(quantity()).toBe('1');
    await wrapper.find('[data-test="first-batch-quantity-decrement"]').trigger('click');
    expect(quantity()).toBe('1');
    await wrapper.find('[data-test="first-batch-quantity-increment"]').trigger('click');
    expect(quantity()).toBe('2');
  });

  it('announces an API rule token on its field', async () => {
    await mountCreate();
    vi.mocked(createItem).mockRejectedValue(
      new ApiError(422, '/problems/invalid-input', 'Invalid', [
        { field: 'quantity', rule: 'min' },
        { field: 'location_id', rule: 'exists' },
      ]),
    );

    await wrapper.find('[data-test="item-name"]').setValue('Milk');
    await wrapper.find('[data-test="item-save"]').trigger('submit');
    await flushPromises();

    expect(wrapper.find('[data-test="first-batch-quantity-error"]').text()).toBe(en.errors.min);
    expect(wrapper.find('[data-test="first-batch-location-error"]').text()).toBe(en.errors.exists);
    expect(
      wrapper.find('[data-test="first-batch-location"]').attributes('aria-invalid'),
    ).toBe('true');
  });

  it('validates a first-batch field on blur', async () => {
    await mountCreate();

    const expiry = wrapper.find('[data-test="first-batch-expires"]');
    await expiry.setValue('');
    await expiry.trigger('blur');
    await flushPromises();

    expect(wrapper.find('[data-test="first-batch-expires-error"]').text()).toBe(
      en.errors.required,
    );
    expect(expiry.attributes('aria-invalid')).toBe('true');
  });

  it('draws a tags rule token beside the tags field', async () => {
    await mountCreate();
    vi.mocked(createItem).mockRejectedValue(
      new ApiError(422, '/problems/invalid-input', 'Invalid', [
        { field: 'tags', rule: 'max' },
      ]),
    );

    await wrapper.find('[data-test="item-name"]').setValue('Milk');
    await wrapper.find('[data-test="item-save"]').trigger('submit');
    await flushPromises();

    expect(wrapper.find('[data-test="item-tags-error"]').text()).toBe(en.errors.max);
  });

  it('keeps its actions sticky at the bottom edge', async () => {
    await mountCreate();

    expect(wrapper.find('[data-test="item-actions"]').classes()).toContain('sticky');
    expect(wrapper.find('[data-test="item-actions"]').classes()).toContain('bottom-0');
    expect(wrapper.find('[data-test="items-back"]').exists()).toBe(false);
  });
});
