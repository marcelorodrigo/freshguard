import { flushPromises, mount, type VueWrapper } from '@vue/test-utils';
import { reactive } from 'vue';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { createI18n } from 'vue-i18n';
import { createMemoryHistory, createRouter, type Router } from 'vue-router';

import {
  ApiError,
  deleteUser,
  listUsers,
  type Page,
  type User,
} from '../api';
import { en } from '../locales/en';
import { session } from '../session';
import { pushToast } from '../toast';
import UsersListView from './UsersListView.vue';

vi.mock('../api', async () => {
  const actual = await vi.importActual<typeof import('../api')>('../api');

  return {
    ...actual,
    deleteUser: vi.fn(),
    listUsers: vi.fn(),
  };
});

vi.mock('../toast', () => ({ pushToast: vi.fn() }));

vi.mock('../session', () => ({
  session: reactive({ user: null }),
  signOut: vi.fn(),
}));

const admin = makeUser({
  id: 'user-admin',
  name: 'Marcelo',
  email: 'm@example.com',
  is_admin: true,
});
const ana = makeUser({
  id: 'user-ana',
  name: 'Ana',
  email: 'ana@example.com',
  is_admin: false,
});

function makeUser(overrides: Partial<User> = {}): User {
  return {
    id: 'user-1',
    name: 'User',
    email: 'user@example.com',
    is_admin: false,
    must_reset: false,
    created_at: '2026-01-24T08:27:26Z',
    updated_at: '2026-01-24T08:27:26Z',
    ...overrides,
  };
}

/** One page of the member collection, with the link that resumes past it. */
function page(items: User[], links: { next?: string; prev?: string } = {}): Page<User> {
  return {
    items,
    self: 'http://example.com/api/users?limit=10&sort=name',
    first: 'http://example.com/api/users?limit=10&sort=name',
    prev: links.prev,
    next: links.next,
    last: 'http://example.com/api/users?limit=10&sort=name',
    query: { sort: 'name' },
  };
}

let listed: User[];
let wrapper: VueWrapper;
let router: Router;

async function mountView(path = '/users'): Promise<void> {
  router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/users', name: 'users', component: UsersListView },
      { path: '/users/new', name: 'user-new', component: UsersListView },
      { path: '/users/:id', name: 'user-edit', component: UsersListView },
    ],
  });
  await router.push(path);
  await router.isReady();

  const i18n = createI18n({ legacy: false, locale: 'en', messages: { en } });

  wrapper = mount(UsersListView, { global: { plugins: [router, i18n] } });
  await flushPromises();
}

function row(userID: string) {
  return wrapper.find(`[data-user-id="${userID}"]`);
}

beforeEach(() => {
  vi.clearAllMocks();
  listed = [admin, ana];
  session.user = admin;

  vi.mocked(listUsers).mockImplementation(async () => page(listed));
  vi.mocked(deleteUser).mockResolvedValue(undefined);
});

afterEach(() => {
  wrapper?.unmount();
});

describe('Members as rows', () => {
  it('calls the screen Members while the route stays /users', async () => {
    await mountView();

    expect(wrapper.find('h1').text()).toBe('Members');
    expect(router.currentRoute.value.path).toBe('/users');
  });

  it('draws name, email and role with two controls and no selection', async () => {
    await mountView();

    const member = row(ana.id);
    expect(member.find('[data-test="user-open"]').text()).toBe('Ana');
    expect(member.find('[data-test="user-email"]').text()).toBe('ana@example.com');
    expect(member.find('[data-test="user-role"]').text()).toBe('Member');

    // One semantic table (ADR 0009): scoped headers, no per-row hidden labels.
    const headers = wrapper.findAll('th');
    expect(headers.map((h) => h.text())).toEqual([
      en.common.name,
      en.common.email,
      en.common.role,
      en.common.actions,
    ]);
    for (const header of headers) {
      expect(header.attributes('scope')).toBe('col');
    }
    expect(member.findAll('td')).toHaveLength(4);
    expect(member.find('.sr-only').exists()).toBe(false);
    expect(member.find('[data-test="user-edit"]').attributes('href')).toBe('/users/user-ana');
    expect(member.find('[data-test="user-delete"]').exists()).toBe(true);

    expect(row(admin.id).find('[data-test="user-role"]').text()).toBe('Administrator');
    expect(row(admin.id).find('[data-test="user-you"]').exists()).toBe(true);

    // Members keeps no selection mode and no checkbox.
    expect(wrapper.find('[data-test="users-select-mode"]').exists()).toBe(false);
    expect(wrapper.find('input[type="checkbox"]').exists()).toBe(false);
  });
});

describe('the delete refusal', () => {
  it('names the self rule without asking the server', async () => {
    await mountView();

    await row(admin.id).find('[data-test="user-delete"]').trigger('click');
    await flushPromises();

    expect(wrapper.find('[data-test="confirm-dialog"]').text()).toContain(
      'You cannot delete your own account.',
    );
    expect(wrapper.find('[data-test="confirm-dialog-confirm"]').exists()).toBe(false);
    expect(wrapper.find('[data-test="confirm-dialog-cancel"]').exists()).toBe(true);
    expect(vi.mocked(deleteUser)).not.toHaveBeenCalled();
  });

  it('names the last-administrator rule when the API refuses', async () => {
    vi.mocked(deleteUser).mockRejectedValue(
      new ApiError(409, '/problems/last-admin', 'conflict'),
    );
    await mountView();

    await row(ana.id).find('[data-test="user-delete"]').trigger('click');
    await wrapper.find('[data-test="confirm-dialog-confirm"]').trigger('click');
    await flushPromises();

    expect(wrapper.find('[data-test="confirm-dialog"]').text()).toContain(
      'The last administrator cannot be deleted.',
    );
    expect(wrapper.find('[data-test="confirm-dialog-confirm"]').exists()).toBe(false);
    expect(vi.mocked(pushToast)).not.toHaveBeenCalled();
  });

  it('keeps a newer confirmation when an earlier delete is refused', async () => {
    let refuseAna: (error: Error) => void = () => {};
    vi.mocked(deleteUser).mockImplementation((id) =>
      id === ana.id
        ? new Promise<void>((_, reject) => {
            refuseAna = reject;
          })
        : Promise.resolve(),
    );
    await mountView();

    await row(ana.id).find('[data-test="user-delete"]').trigger('click');
    await wrapper.find('[data-test="confirm-dialog-confirm"]').trigger('click');
    await flushPromises();

    // The user opens the self refusal while the first request still waits.
    await row(admin.id).find('[data-test="user-delete"]').trigger('click');
    await flushPromises();

    refuseAna(new ApiError(409, '/problems/last-admin', 'conflict'));
    await flushPromises();

    expect(wrapper.find('[data-test="confirm-dialog"]').text()).toContain(
      'You cannot delete your own account.',
    );
    expect(vi.mocked(pushToast)).toHaveBeenCalled();
  });

  it('deletes another member after one confirmation', async () => {
    await mountView();

    await row(ana.id).find('[data-test="user-delete"]').trigger('click');
    await wrapper.find('[data-test="confirm-dialog-confirm"]').trigger('click');
    await flushPromises();

    expect(vi.mocked(deleteUser)).toHaveBeenCalledWith(ana.id);
    expect(vi.mocked(pushToast)).toHaveBeenCalled();
  });
});

describe('the collection in the URL', () => {
  it('reads the search, the order and the cursor from the URL', async () => {
    await mountView('/users?q=ana&sort=-is_admin&cursor=abc');

    expect(vi.mocked(listUsers)).toHaveBeenCalledWith(
      expect.objectContaining({ q: 'ana', sort: '-is_admin', cursor: 'abc' }),
    );
  });

  it('puts the search in the URL', async () => {
    await mountView();

    await wrapper.find('[data-test="users-search"]').setValue('ana');
    await new Promise((resolve) => setTimeout(resolve, 300));
    await flushPromises();

    expect(vi.mocked(listUsers)).toHaveBeenCalledWith(expect.objectContaining({ q: 'ana' }));
    expect(router.currentRoute.value.query.q).toBe('ana');
  });

  it('offers Previous and Next from the links the API hands out', async () => {
    vi.mocked(listUsers).mockImplementation(async () =>
      page([admin], { next: 'http://example.com/api/users?cursor=next-1' }),
    );
    await mountView();

    expect(wrapper.find('[data-test="users-previous"]').attributes('disabled')).toBeDefined();
    await wrapper.find('[data-test="users-next"]').trigger('click');
    await flushPromises();

    expect(router.currentRoute.value.query.cursor).toBe('next-1');
  });
});

describe('the toolbar', () => {
  it('aligns the search box with the sort control under its label', async () => {
    await mountView();

    expect(wrapper.find('[data-test="users-toolbar"]').classes()).toContain('items-end');
  });
});

describe('the states', () => {
  it('offers the first job when there are no members', async () => {
    listed = [];
    await mountView();

    const empty = wrapper.find('[data-test="users-empty"]');
    expect(empty.exists()).toBe(true);
    expect(empty.text()).toContain('No members yet');
    expect(wrapper.find('[data-test="new-user"]').attributes('href')).toBe('/users/new');
  });

  it('names the search when nothing matches it', async () => {
    listed = [];
    await mountView('/users?q=zoe');

    expect(wrapper.find('[data-test="users-no-results"]').text()).toContain(
      'No members match this search.',
    );
  });
});
