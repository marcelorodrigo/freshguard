import { flushPromises, mount, type VueWrapper } from '@vue/test-utils';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { createI18n } from 'vue-i18n';
import { createMemoryHistory, createRouter, type Router } from 'vue-router';

import {
  ApiError,
  consumeBatch,
  getRecentlyExpired,
  getReminders,
  type ExpiredBatch,
  type Reminder,
} from '../api';
import { en } from '../locales/en';
import { addDays, localDate } from '../notifications';
import { pushToast } from '../toast';
import TodayView from './TodayView.vue';

vi.mock('../api', async () => {
  const actual = await vi.importActual<typeof import('../api')>('../api');

  return {
    ...actual,
    getRecentlyExpired: vi.fn(),
    getReminders: vi.fn(),
    consumeBatch: vi.fn(),
  };
});

vi.mock('../toast', () => ({ pushToast: vi.fn() }));

const TODAY = localDate();

function expiredBatch(overrides: Partial<ExpiredBatch> = {}): ExpiredBatch {
  return {
    id: 'expired-1',
    item_id: 'item-1',
    item: { id: 'item-1', name: 'Whole milk' },
    location: { id: 'loc-1', name: 'Fridge' },
    expires_at: addDays(TODAY, -1),
    quantity: 2,
    created_at: '2026-01-01T08:00:00Z',
    updated_at: '2026-01-01T08:00:00Z',
    ...overrides,
  };
}

function reminder(overrides: Partial<Reminder> = {}): Reminder {
  return {
    id: 'reminder-1',
    item: { id: 'item-2', name: 'Yogurt' },
    location: { id: 'loc-1', name: 'Fridge' },
    expires_at: TODAY,
    quantity: 3,
    ...overrides,
  };
}

let wrapper: VueWrapper;
let router: Router;

async function mountView(): Promise<void> {
  router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/', name: 'today', component: TodayView },
      { path: '/items/:id', name: 'item-edit', component: { template: '<div />' } },
      { path: '/items/new', name: 'item-new', component: { template: '<div />' } },
      { path: '/quick-consume', name: 'quick-consume', component: { template: '<div />' } },
    ],
  });
  await router.push('/');
  await router.isReady();

  const i18n = createI18n({ legacy: false, locale: 'en', messages: { en } });
  wrapper = mount(TodayView, { global: { plugins: [router, i18n] } });
  await flushPromises();
}

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(getRecentlyExpired).mockResolvedValue([expiredBatch()]);
  vi.mocked(getReminders).mockResolvedValue([
    reminder(),
    reminder({ id: 'reminder-2', expires_at: addDays(TODAY, 1), item: { id: 'item-3', name: 'Bread' } }),
    reminder({ id: 'reminder-3', expires_at: addDays(TODAY, 30), item: { id: 'item-4', name: 'Flour' } }),
  ]);
  vi.mocked(consumeBatch).mockResolvedValue({
    item: { id: 'item-1', name: 'Whole milk' },
    batch: { id: 'expired-1', quantity: 1 },
    deleted: false,
  });
});

afterEach(() => {
  wrapper?.unmount();
});

function rows() {
  return wrapper.findAll('[data-test="today-row"]');
}

describe('TodayView', () => {
  it('renders expired batches first, then the soon groups', async () => {
    await mountView();

    expect(wrapper.find('[data-test="today-expired"]').exists()).toBe(true);
    expect(wrapper.find('[data-test="today-soon"]').exists()).toBe(true);
    expect(rows()).toHaveLength(3);

    const first = rows()[0];
    expect(first?.find('[data-test="today-item"]').text()).toBe('Whole milk');
    expect(first?.find('[data-test="today-status"]').text()).toBe(en.today.statusExpired);
    expect(first?.find('time').attributes('datetime')).toBe(addDays(TODAY, -1));
    expect(first?.find('time').text()).toBeTruthy();
  });

  it('groups expiring soon as Today and Tomorrow, and drops outside the horizon', async () => {
    await mountView();

    const text = wrapper.find('[data-test="today-soon"]').text();

    expect(text).toContain(en.today.today);
    expect(text).toContain(en.today.tomorrow);
    expect(text).not.toContain('Flour');
    expect(wrapper.findAll('[data-test="today-status"]').map((status) => status.text())).toEqual([
      en.today.statusExpired,
      en.today.statusToday,
      en.today.statusSoon,
    ]);
  });

  it('keeps both actions available while loading and after a failure', async () => {
    vi.mocked(getRecentlyExpired).mockRejectedValueOnce(
      new ApiError(500, '/problems/internal', 'Internal Server Error'),
    );
    await mountView();

    expect(wrapper.find('[data-test="today-error"]').exists()).toBe(true);
    expect(wrapper.find('[data-test="today-find-consume"]').exists()).toBe(true);
    expect(wrapper.find('[data-test="today-add-item"]').exists()).toBe(true);

    await wrapper.find('[data-test="today-retry"]').trigger('click');
    await flushPromises();

    expect(wrapper.find('[data-test="today-error"]').exists()).toBe(false);
    expect(rows()).toHaveLength(3);
  });

  it('keeps a newer reload when an older one answers late', async () => {
    vi.mocked(getRecentlyExpired).mockRejectedValueOnce(
      new ApiError(500, '/problems/internal', 'Internal Server Error'),
    );
    await mountView();
    expect(wrapper.find('[data-test="today-error"]').exists()).toBe(true);

    let resolveOlderExpired!: (rows: ExpiredBatch[]) => void;
    let resolveOlderReminders!: (rows: Reminder[]) => void;
    vi.mocked(getRecentlyExpired).mockReturnValueOnce(
      new Promise<ExpiredBatch[]>((resolve) => {
        resolveOlderExpired = resolve;
      }),
    );
    vi.mocked(getReminders).mockReturnValueOnce(
      new Promise<Reminder[]>((resolve) => {
        resolveOlderReminders = resolve;
      }),
    );
    vi.mocked(getRecentlyExpired).mockResolvedValueOnce([
      expiredBatch({ id: 'newer', item: { id: 'item-9', name: 'Newer milk' } }),
    ]);
    vi.mocked(getReminders).mockResolvedValueOnce([]);

    // Two retries in one tick: the first answers after the second.
    const retry = wrapper.find('[data-test="today-retry"]');
    void retry.trigger('click');
    void retry.trigger('click');
    await flushPromises();

    expect(wrapper.find('[data-test="today-error"]').exists()).toBe(false);
    expect(rows()).toHaveLength(1);
    expect(rows()[0]?.find('[data-test="today-item"]').text()).toBe('Newer milk');

    resolveOlderReminders([reminder({ item: { id: 'item-8', name: 'Stale yogurt' } })]);
    resolveOlderExpired([expiredBatch({ id: 'stale', item: { id: 'item-7', name: 'Stale milk' } })]);
    await flushPromises();

    expect(rows()).toHaveLength(1);
    expect(rows()[0]?.find('[data-test="today-item"]').text()).toBe('Newer milk');
    expect(wrapper.find('[data-test="today-loading"]').exists()).toBe(false);
  });

  it('announces loading through <output>, whose implicit role needs no ARIA', async () => {
    vi.mocked(getRecentlyExpired).mockReturnValue(new Promise(() => undefined));
    vi.mocked(getReminders).mockReturnValue(new Promise(() => undefined));

    await mountView();

    const loading = wrapper.find('[data-test="today-loading"]');
    expect(loading.element.tagName).toBe('OUTPUT');
    expect(loading.attributes('role')).toBeUndefined();
  });

  it('shows the empty state when neither read needs attention', async () => {
    vi.mocked(getRecentlyExpired).mockResolvedValue([]);
    vi.mocked(getReminders).mockResolvedValue([]);
    await mountView();

    expect(wrapper.find('[data-test="today-empty"]').text()).toContain(en.today.nothing);
    expect(rows()).toHaveLength(0);
  });

  it('consumes the batch the row names and reloads both reads', async () => {
    await mountView();

    await rows()[0]?.find('[data-test="today-consume"]').trigger('click');
    await flushPromises();

    expect(consumeBatch).not.toHaveBeenCalled();
    await rows()[0]?.find('[data-test="consume-confirm"]').trigger('click');
    await flushPromises();

    expect(consumeBatch).toHaveBeenCalledWith('expired-1');
    expect(pushToast).toHaveBeenCalled();
    expect(getRecentlyExpired).toHaveBeenCalledTimes(2);
    expect(getReminders).toHaveBeenCalledTimes(2);
  });

  it('keeps every pending row disabled while another row consumes', async () => {
    vi.mocked(consumeBatch).mockReturnValue(new Promise(() => undefined));
    await mountView();

    await rows()[0]?.find('[data-test="today-consume"]').trigger('click');
    await rows()[0]?.find('[data-test="consume-confirm"]').trigger('click');
    await flushPromises();

    expect(rows()[0]?.find('[data-test="today-consume"]').attributes('disabled')).toBeDefined();

    // A second row's request must not re-enable the row still in flight.
    await rows()[1]?.find('[data-test="today-consume"]').trigger('click');
    await rows()[1]?.find('[data-test="consume-confirm"]').trigger('click');
    await flushPromises();

    expect(rows()[0]?.find('[data-test="today-consume"]').attributes('disabled')).toBeDefined();
    expect(rows()[1]?.find('[data-test="today-consume"]').attributes('disabled')).toBeDefined();
    expect(consumeBatch).toHaveBeenCalledTimes(2);
  });

  it('does not send a second request for a row already in flight', async () => {
    vi.mocked(consumeBatch).mockReturnValue(new Promise(() => undefined));
    await mountView();

    await rows()[0]?.find('[data-test="today-consume"]').trigger('click');
    await flushPromises();

    const confirm = rows()[0]?.find('[data-test="consume-confirm"]');
    await confirm?.trigger('click');
    await confirm?.trigger('click');
    await flushPromises();

    expect(consumeBatch).toHaveBeenCalledTimes(1);
  });
});
