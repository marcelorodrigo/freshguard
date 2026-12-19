import { flushPromises, mount, type VueWrapper } from '@vue/test-utils';
import axe from 'axe-core';
import { createI18n } from 'vue-i18n';
import { createMemoryHistory, createRouter, type RouteRecordRaw } from 'vue-router';
import { afterEach, describe, expect, it, vi } from 'vitest';

import AppShell from './components/AppShell.vue';
import { en } from './locales/en';
import { routes } from './router';
import ChangePasswordView from './views/ChangePasswordView.vue';
import ItemsListView from './views/ItemsListView.vue';
import ItemFormView from './views/ItemFormView.vue';
import LocationFormView from './views/LocationFormView.vue';
import LocationsListView from './views/LocationsListView.vue';
import LoginView from './views/LoginView.vue';
import PasswordResetView from './views/PasswordResetView.vue';
import ProfileView from './views/ProfileView.vue';
import UserFormView from './views/UserFormView.vue';
import UsersListView from './views/UsersListView.vue';
import QuickConsumeView from './views/QuickConsumeView.vue';
import SetupView from './views/SetupView.vue';
import TodayView from './views/TodayView.vue';

vi.mock('./api', async () => {
  const actual = await vi.importActual<typeof import('./api')>('./api');

  const dayOffset = (days: number): string => {
    const date = new Date();
    date.setDate(date.getDate() + days);
    return `${date.getFullYear()}-${String(date.getMonth() + 1).padStart(2, '0')}-${String(date.getDate()).padStart(2, '0')}`;
  };

  return {
    ...actual,
    getRecentlyExpired: vi.fn(async () => [
      {
        id: 'batch-1',
        item_id: 'item-1',
        item: {
          id: 'item-1',
          name: 'Organic cold-pressed apple and ginger breakfast juice, 1 L glass bottle',
        },
        location: { id: 'loc-1', name: 'Fridge' },
        expires_at: dayOffset(-1),
        quantity: 2,
        created_at: '2026-01-01T00:00:00Z',
        updated_at: '2026-01-01T00:00:00Z',
      },
    ]),
    getReminders: vi.fn(async () => [
      {
        id: 'batch-2',
        item: { id: 'item-2', name: 'Bananas' },
        location: { id: 'loc-1', name: 'Fridge' },
        expires_at: dayOffset(0),
        quantity: 1,
      },
    ]),
    listItems: vi.fn(async () => ({
      items: [
        {
          id: 'item-1',
          name: 'Whole milk',
          barcode: '',
          description: '',
          tags: ['dairy'],
          quantity: 2,
          earliest_expiration: '2026-02-01',
          batch_count: 1,
          created_at: '2026-01-01T00:00:00Z',
          updated_at: '2026-01-01T00:00:00Z',
        },
      ],
      self: 'http://example.com/api/items?limit=10&sort=name',
      first: 'http://example.com/api/items?limit=10&sort=name',
      last: 'http://example.com/api/items?limit=10&sort=name',
      query: { sort: 'name' },
    })),
    listLocations: vi.fn(async () => ({
      items: [],
      self: 'http://example.com/api/locations?limit=100&sort=name',
      first: 'http://example.com/api/locations?limit=100&sort=name',
      last: 'http://example.com/api/locations?limit=100&sort=name',
      query: { sort: 'name' },
    })),
    listTags: vi.fn(async () => []),
    getItem: vi.fn(async () => ({
      id: 'item-1',
      name: 'Whole milk',
      barcode: '',
      description: '',
      tags: ['dairy'],
      quantity: 2,
      earliest_expiration: '2026-02-01',
      batch_count: 1,
      created_at: '2026-01-01T00:00:00Z',
      updated_at: '2026-01-01T00:00:00Z',
      batches: [
        {
          id: 'batch-1',
          item_id: 'item-1',
          location: { id: 'loc-1', name: 'Fridge' },
          expires_at: '2026-02-01',
          quantity: 2,
          created_at: '2026-01-01T00:00:00Z',
          updated_at: '2026-01-01T00:00:00Z',
        },
      ],
    })),
    searchItems: vi.fn(async () => []),
    listUsers: vi.fn(async () => ({
      items: [
        {
          id: 'user-1',
          name: 'Marcelo',
          email: 'm@example.com',
          is_admin: true,
          must_reset: false,
          created_at: '2026-01-01T00:00:00Z',
          updated_at: '2026-01-01T00:00:00Z',
        },
      ],
      self: 'http://example.com/api/users?limit=10&sort=name',
      first: 'http://example.com/api/users?limit=10&sort=name',
      last: 'http://example.com/api/users?limit=10&sort=name',
      query: { sort: 'name' },
    })),
    findLocation: vi.fn(async () => ({
      id: 'loc-1',
      name: 'Fridge',
      description: '',
      expiration_notify_days: 3,
      parent: null,
      batch_count: 0,
      created_at: '2026-01-01T00:00:00Z',
      updated_at: '2026-01-01T00:00:00Z',
    })),
    getPasswordReset: vi.fn(async () => ({ email: 'm@example.com' })),
    completePasswordReset: vi.fn(async () => undefined),
    findUser: vi.fn(async () => ({
      id: 'user-1',
      name: 'Marcelo',
      email: 'm@example.com',
      is_admin: true,
      must_reset: false,
      created_at: '2026-01-01T00:00:00Z',
      updated_at: '2026-01-01T00:00:00Z',
    })),
  };
});

/*
  `docs/ux-criteria.md` §11's automated half: one table of routes through one
  helper, over the ruleset §1 pins, with `color-contrast` disabled because jsdom
  does not paint (the token-pair test is what proves contrast).

  Coverage is enforced rather than promised. The table below is read against the
  router's own named routes, and a route the table does not mount fails the gate.
  ADR 0008 §2's `pending` scaffold retired with its last slice, so the tree the
  bar judges now has no exception.
*/

/** The ruleset `docs/ux-criteria.md` §1 pins; an axe upgrade cannot move it. */
const RULESET = ['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa', 'wcag22aa'] as const;

/** Runs axe over one mounted screen and fails on any violation. */
export async function expectAccessible(element: Element): Promise<void> {
  const results = await axe.run(element, {
    runOnly: { type: 'tag', values: [...RULESET] },
    // jsdom paints nothing: the token-pair test owns contrast instead.
    rules: { 'color-contrast': { enabled: false } },
  });

  expect(results.violations).toEqual([]);
}

/** Every named route in a route table, children included, in declaration order. */
function namedRoutes(records: readonly RouteRecordRaw[]): string[] {
  return records.flatMap((record) => [
    ...(typeof record.name === 'string' ? [record.name] : []),
    ...(record.children === undefined ? [] : namedRoutes(record.children)),
  ]);
}

/**
 * Named routes the gate does not mount. A throwaway route added to the router
 * without a table row lands here.
 */
function uncoveredRoutes(
  records: readonly RouteRecordRaw[],
  covered: ReadonlySet<string>,
): string[] {
  return namedRoutes(records).filter((name) => !covered.has(name));
}

async function mountToday(): Promise<VueWrapper> {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/', name: 'today', component: TodayView },
      { path: '/items/:id', name: 'item-edit', component: { template: '<div />' } },
    ],
  });
  await router.push('/');
  await router.isReady();

  const i18n = createI18n({ legacy: false, locale: 'en', messages: { en } });
  const wrapper = mount(AppShell, { attachTo: document.body, global: { plugins: [router, i18n] } });
  await flushPromises();

  return wrapper;
}

async function mountItems(): Promise<VueWrapper> {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/items', name: 'items', component: ItemsListView },
      { path: '/items/new', name: 'item-new', component: ItemsListView },
      { path: '/items/:id', name: 'item-edit', component: ItemsListView },
      { path: '/quick-consume', name: 'quick-consume', component: ItemsListView },
    ],
  });
  await router.push('/items');
  await router.isReady();

  const i18n = createI18n({ legacy: false, locale: 'en', messages: { en } });
  const wrapper = mount(ItemsListView, {
    attachTo: document.body,
    global: { plugins: [router, i18n] },
  });
  await flushPromises();

  return wrapper;
}

async function mountItemForm(path: string): Promise<VueWrapper> {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/items', name: 'items', component: ItemsListView },
      { path: '/items/new', name: 'item-new', component: ItemFormView },
      { path: '/items/:id', name: 'item-edit', component: ItemFormView },
      { path: '/locations', name: 'locations', component: { template: '<div />' } },
    ],
  });
  await router.push(path);
  await router.isReady();

  const i18n = createI18n({ legacy: false, locale: 'en', messages: { en } });
  const wrapper = mount(ItemFormView, { attachTo: document.body, global: { plugins: [router, i18n] } });
  await flushPromises();

  return wrapper;
}

async function mountQuickConsume(): Promise<VueWrapper> {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/quick-consume', name: 'quick-consume', component: QuickConsumeView },
      { path: '/items/:id', name: 'item-edit', component: ItemFormView },
    ],
  });
  await router.push('/quick-consume');
  await router.isReady();

  const i18n = createI18n({ legacy: false, locale: 'en', messages: { en } });
  const wrapper = mount(QuickConsumeView, { attachTo: document.body, global: { plugins: [router, i18n] } });
  await flushPromises();

  return wrapper;
}

async function mountSetup(): Promise<VueWrapper> {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [{ path: '/setup', name: 'setup', component: SetupView }],
  });
  await router.push('/setup');
  await router.isReady();

  const i18n = createI18n({ legacy: false, locale: 'en', messages: { en } });
  const wrapper = mount(SetupView, { attachTo: document.body, global: { plugins: [router, i18n] } });
  await flushPromises();

  return wrapper;
}

async function mountManagement(
  path: string,
  component: typeof LocationsListView | typeof UsersListView,
  form: typeof LocationFormView | typeof UserFormView,
): Promise<VueWrapper> {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/items', name: 'items', component: { template: '<div />' } },
      { path: '/locations', name: 'locations', component: { template: '<div />' } },
      { path: '/locations/new', name: 'location-new', component: { template: '<div />' } },
      { path: '/locations/:id', name: 'location-edit', component: form },
      { path: '/users', name: 'users', component: { template: '<div />' } },
      { path: '/users/new', name: 'user-new', component: { template: '<div />' } },
      { path: '/users/:id', name: 'user-edit', component: form },
    ],
  });
  await router.push(path);
  await router.isReady();

  const i18n = createI18n({ legacy: false, locale: 'en', messages: { en } });
  const wrapper = mount(component, {
    attachTo: document.body,
    global: { plugins: [router, i18n] },
  });
  await flushPromises();

  return wrapper;
}

/** The collection routes and the four form routes ADR 0007 adds. */
async function mountLocations(): Promise<VueWrapper> {
  return mountManagement('/locations', LocationsListView, LocationFormView);
}

async function mountLocationForm(path: string): Promise<VueWrapper> {
  return mountManagement(path, LocationFormView, LocationFormView);
}

async function mountUsers(): Promise<VueWrapper> {
  return mountManagement('/users', UsersListView, UserFormView);
}

async function mountUserForm(path: string): Promise<VueWrapper> {
  return mountManagement(path, UserFormView, UserFormView);
}

/** One frame, four screens: the bar judges the frame each route draws. */
async function mountAuth(
  path: string,
  component: typeof LoginView | typeof PasswordResetView | typeof ChangePasswordView | typeof ProfileView,
): Promise<VueWrapper> {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/login', name: 'login', component: { template: '<div />' } },
      { path: '/password-reset/:token', name: 'password-reset', component: { template: '<div />' } },
      { path: '/change-password', name: 'change-password', component: { template: '<div />' } },
      { path: '/profile', name: 'profile', component: { template: '<div />' } },
      { path: '/', name: 'today', component: { template: '<div />' } },
    ],
  });
  await router.push(path);
  await router.isReady();

  const i18n = createI18n({ legacy: false, locale: 'en', messages: { en } });
  const wrapper = mount(component, { attachTo: document.body, global: { plugins: [router, i18n] } });
  await flushPromises();

  return wrapper;
}

const MOUNTED: Record<string, () => Promise<VueWrapper>> = {
  today: mountToday,
  items: mountItems,
  'item-new': () => mountItemForm('/items/new'),
  'item-edit': () => mountItemForm('/items/item-1'),
  'quick-consume': mountQuickConsume,
  setup: mountSetup,
  locations: mountLocations,
  'location-new': () => mountLocationForm('/locations/new'),
  'location-edit': () => mountLocationForm('/locations/loc-1'),
  users: mountUsers,
  'user-new': () => mountUserForm('/users/new'),
  'user-edit': () => mountUserForm('/users/user-1'),
  login: () => mountAuth('/login', LoginView),
  'password-reset': () => mountAuth('/password-reset/a-valid-token', PasswordResetView),
  'change-password': () => mountAuth('/change-password', ChangePasswordView),
  profile: () => mountAuth('/profile', ProfileView),
};

let wrapper: VueWrapper | undefined;

afterEach(() => {
  wrapper?.unmount();
  wrapper = undefined;
  document.body.innerHTML = '';
});

describe('accessibility', () => {
  it('fails when the router grows a route nobody covers', () => {
    const throwaway: RouteRecordRaw = { path: '/throwaway', name: 'throwaway', component: SetupView };

    expect(uncoveredRoutes([...routes, throwaway], new Set(Object.keys(MOUNTED)))).toEqual([
      'throwaway',
    ]);
    // Every route shipping today is accounted for: sixteen named routes, the
    // unnamed catch-all excluded.
    expect(uncoveredRoutes(routes, new Set(Object.keys(MOUNTED)))).toEqual([]);
    expect(namedRoutes(routes)).toHaveLength(16);
  });

  it('mounts at least one route', () => {
    expect(Object.keys(MOUNTED).length).toBeGreaterThan(0);
  });

  it.each(Object.entries(MOUNTED))('passes axe on %s', async (_name, mountRoute) => {
    wrapper = await mountRoute();
    await expectAccessible(wrapper.element);
  });
});
