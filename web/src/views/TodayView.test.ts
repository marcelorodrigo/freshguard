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
  wrapper = mount(TodayView, { attachTo: document.body, global: { plugins: [router, i18n] } });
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
  document.body.innerHTML = '';
});

function rows() {
  return wrapper.findAll('[data-test="today-row"]');
}

describe('TodayView', () => {
  it('renders expired batches first, then the soon rows, grouped into location panels', async () => {
    await mountView();

    const panels = wrapper.findAll('[data-test="today-location"]');
    expect(panels).toHaveLength(1);
    expect(panels[0]?.text()).toContain('Fridge');
    expect(panels[0]?.text()).toContain('3 batches');
    expect(rows()).toHaveLength(3);

    const first = rows()[0];
    expect(first?.find('[data-test="today-item"]').text()).toBe('Whole milk');
    expect(first?.find('[data-test="today-status"]').text()).toBe(en.today.statusExpired);
    expect(first?.find('time').attributes('datetime')).toBe(addDays(TODAY, -1));
    expect(first?.find('time').text()).toBeTruthy();
  });

  it('keeps every status word and drops reminders outside the seven-day horizon', async () => {
    await mountView();

    const text = wrapper.text();

    expect(text).not.toContain('Flour');
    expect(wrapper.findAll('[data-test="today-status"]').map((status) => status.text())).toEqual([
      en.today.statusExpired,
      en.today.statusToday,
      en.today.statusSoon,
    ]);
  });

  it('groups rows into one panel per location', async () => {
    vi.mocked(getReminders).mockResolvedValue([
      reminder({
        id: 'pantry-1',
        item: { id: 'item-5', name: 'Rice' },
        location: { id: 'loc-2', name: 'Pantry' },
        expires_at: addDays(TODAY, 2),
      }),
    ]);
    await mountView();

    const panels = wrapper.findAll('[data-test="today-location"]');
    expect(panels.map((panel) => panel.find('h2').text())).toEqual(['Fridge', 'Pantry']);
    expect(rows()).toHaveLength(2);
  });

  it('filters from the urgency tiles and clears the filter on a second press', async () => {
    await mountView();

    expect(wrapper.findAll('[data-test="today-filter-tile"]')).toHaveLength(3);
    expect(wrapper.findAll('[data-test="today-filter-tile"]')[0]?.attributes('aria-pressed')).toBe(
      'false',
    );

    await wrapper.findAll('[data-test="today-filter-tile"]')[0]?.trigger('click');
    expect(wrapper.findAll('[data-test="today-filter-tile"]')[0]?.attributes('aria-pressed')).toBe(
      'true',
    );
    expect(rows()).toHaveLength(1);
    expect(rows()[0]?.find('[data-test="today-item"]').text()).toBe('Whole milk');

    await wrapper.findAll('[data-test="today-filter-tile"]')[0]?.trigger('click');
    expect(rows()).toHaveLength(3);
  });

  it('shows the neutral empty-filter message when the active filter has no rows', async () => {
    vi.mocked(getReminders).mockResolvedValue([]);
    await mountView();

    await wrapper.findAll('[data-test="today-filter-tile"]')[1]?.trigger('click');

    expect(rows()).toHaveLength(0);
    expect(wrapper.find('[data-test="today-filter-empty"]').text()).toBe(en.today.filterEmpty);
    expect(wrapper.text()).not.toContain(en.today.nothing);
  });

  it('shows the exact expired count and every expired row past five', async () => {
    vi.mocked(getRecentlyExpired).mockResolvedValue(
      Array.from({ length: 6 }, (_, index) =>
        expiredBatch({
          id: `expired-${index}`,
          item: { id: `item-${index}`, name: `Milk ${index}` },
        }),
      ),
    );
    await mountView();

    expect(wrapper.findAll('[data-test="today-filter-count"]')[0]?.text()).toBe('6');
    expect(
      rows().filter((row) => row.find('[data-test="today-status"]').text() === en.today.statusExpired),
    ).toHaveLength(6);
  });

  it('shows the capped mark when the reminders read hits its API limit', async () => {
    vi.mocked(getReminders).mockResolvedValue(
      Array.from({ length: 50 }, (_, index) =>
        reminder({ id: `reminder-${index}`, expires_at: TODAY }),
      ),
    );
    await mountView();

    const counts = wrapper.findAll('[data-test="today-filter-count"]');
    expect(counts[1]?.text()).toBe('50+');
  });

  it('paints a zero count neutrally, not in danger red', async () => {
    vi.mocked(getReminders).mockResolvedValue([]);
    await mountView();

    const count = wrapper.findAll('[data-test="today-filter-count"]')[1];
    expect(count?.text()).toBe('0');
    expect(count?.classes()).not.toContain('text-danger');
    expect(count?.classes()).toContain('text-ink-muted');
  });

  it('cancels the in-row confirm with Cancel or Escape and returns focus to Consume 1', async () => {
    await mountView();

    await rows()[0]?.find('[data-test="today-consume"]').trigger('click');
    await flushPromises();
    expect(rows()[0]?.find('[data-test="consume-confirm"]').exists()).toBe(true);
    expect(rows()[0]?.find('[data-test="consume-confirm-text"]').text()).toContain('Whole milk');
    expect(document.activeElement).toBe(
      rows()[0]?.find('[data-test="consume-confirm"]').element,
    );

    await rows()[0]?.find('[data-test="consume-cancel"]').trigger('click');
    await flushPromises();
    expect(rows()[0]?.find('[data-test="consume-confirm"]').exists()).toBe(false);
    expect(document.activeElement).toBe(rows()[0]?.find('[data-test="today-consume"]').element);

    await rows()[0]?.find('[data-test="today-consume"]').trigger('click');
    await flushPromises();
    await rows()[0]?.trigger('keydown', { key: 'Escape' });
    await flushPromises();
    expect(rows()[0]?.find('[data-test="consume-confirm"]').exists()).toBe(false);
    expect(document.activeElement).toBe(rows()[0]?.find('[data-test="today-consume"]').element);
    expect(consumeBatch).not.toHaveBeenCalled();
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
    expect(wrapper.find('[data-test="today-filter"]').exists()).toBe(false);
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
