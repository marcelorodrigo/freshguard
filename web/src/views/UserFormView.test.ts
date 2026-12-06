import { flushPromises, mount, type VueWrapper } from '@vue/test-utils';
import { reactive } from 'vue';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { createI18n } from 'vue-i18n';
import { createMemoryHistory, createRouter, type Router } from 'vue-router';

import {
  ApiError,
  createUser,
  findUser,
  updateUser,
  type User,
} from '../api';
import { en } from '../locales/en';
import { session } from '../session';
import { pushToast } from '../toast';
import UserFormView from './UserFormView.vue';

vi.mock('../api', async () => {
  const actual = await vi.importActual<typeof import('../api')>('../api');

  return {
    ...actual,
    createUser: vi.fn(),
    findUser: vi.fn(),
    updateUser: vi.fn(),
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

let wrapper: VueWrapper;
let router: Router;

async function mountForm(path: string): Promise<void> {
  router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/users', name: 'users', component: { template: '<div />' } },
      { path: '/users/new', name: 'user-new', component: UserFormView },
      { path: '/users/:id', name: 'user-edit', component: UserFormView },
    ],
  });
  await router.push(path);
  await router.isReady();

  const i18n = createI18n({ legacy: false, locale: 'en', messages: { en } });

  wrapper = mount(UserFormView, {
    attachTo: document.body,
    global: { plugins: [router, i18n] },
  });
  await flushPromises();
}

beforeEach(() => {
  vi.clearAllMocks();
  session.user = admin;

  vi.mocked(findUser).mockImplementation(async (id) =>
    [admin, ana].find((user) => user.id === id),
  );
  vi.mocked(createUser).mockImplementation(async (input) =>
    makeUser({ id: 'user-new', name: input.name, email: input.email, is_admin: input.is_admin }),
  );
  vi.mocked(updateUser).mockImplementation(async (id, patch) =>
    makeUser({ id, name: patch.name ?? '', email: patch.email ?? '' }),
  );
});

afterEach(() => {
  wrapper?.unmount();
  document.body.innerHTML = '';
});

describe('the member page', () => {
  it('is its own route, with a breadcrumb back to Members', async () => {
    await mountForm('/users/new');

    expect(wrapper.find('[data-test="user-breadcrumb"]').attributes('href')).toBe('/users');
    expect(wrapper.find('h1').text()).toBe('New member');
    expect(wrapper.find('[data-test="user-save"]').exists()).toBe(true);
  });

  it('creates a member with the first password and one Save', async () => {
    await mountForm('/users/new');

    await wrapper.find('[data-test="user-name"]').setValue('Ana');
    await wrapper.find('[data-test="user-email"]').setValue('ana@example.com');
    await wrapper.find('[data-test="user-password"]').setValue('correct horse');
    await wrapper.find('[data-test="user-save"]').trigger('click');
    await flushPromises();

    expect(vi.mocked(createUser)).toHaveBeenCalledWith({
      name: 'Ana',
      email: 'ana@example.com',
      password: 'correct horse',
      is_admin: false,
    });
    expect(vi.mocked(pushToast)).toHaveBeenCalled();
    expect(router.currentRoute.value.name).toBe('users');
  });

  it('requires a password on create and moves focus to it', async () => {
    await mountForm('/users/new');

    await wrapper.find('[data-test="user-name"]').setValue('Ana');
    await wrapper.find('[data-test="user-email"]').setValue('ana@example.com');
    await wrapper.find('[data-test="user-save"]').trigger('click');
    await flushPromises();

    expect(wrapper.find('[data-test="user-password-error"]').text()).toBe(
      'This field is required.',
    );
    expect(document.activeElement?.id).toBe('user-password');
    expect(vi.mocked(createUser)).not.toHaveBeenCalled();
  });

  it('rejects an email that is not one, on blur', async () => {
    await mountForm('/users/new');

    const email = wrapper.find('[data-test="user-email"]');
    await email.setValue('nope');
    await email.trigger('blur');

    expect(wrapper.find('[data-test="user-email-error"]').text()).toBe(
      'Enter a valid email address.',
    );
  });

  it.each(['ana@example..com', 'ana.@example.com', '.ana@example.com'])(
    'rejects the ambiguous address %s without splitting a dot',
    async (address) => {
      await mountForm('/users/new');

      const email = wrapper.find('[data-test="user-email"]');
      await email.setValue(address);
      await email.trigger('blur');

      expect(wrapper.find('[data-test="user-email-error"]').text()).toBe(
        'Enter a valid email address.',
      );
    },
  );

  it('accepts a dotted local part and domain', async () => {
    await mountForm('/users/new');

    const email = wrapper.find('[data-test="user-email"]');
    await email.setValue('ana.maria@sub.example.com');
    await email.trigger('blur');

    expect(wrapper.find('[data-test="user-email-error"]').exists()).toBe(false);
  });

  it('offers exactly Administrator and Member as the role', async () => {
    await mountForm('/users/new');

    await wrapper.find('[data-test="user-role"]').trigger('click');
    await flushPromises();

    const options = wrapper
      .findAll('[role="option"]')
      .map((option) => option.text().trim());

    expect(options).toEqual(['Administrator', 'Member']);
  });
});

describe('editing a member', () => {
  it('loads the record and keeps the password when it is left empty', async () => {
    await mountForm('/users/user-ana');

    expect(vi.mocked(findUser)).toHaveBeenCalledWith('user-ana');
    expect(wrapper.find('[data-test="user-name"]').element).toHaveProperty('value', 'Ana');

    await wrapper.find('[data-test="user-name"]').setValue('Ana Maria');
    await wrapper.find('[data-test="user-save"]').trigger('click');
    await flushPromises();

    expect(vi.mocked(updateUser)).toHaveBeenCalledWith('user-ana', {
      name: 'Ana Maria',
      email: 'ana@example.com',
      is_admin: false,
    });
  });

  it('disables the role on your own record and says why', async () => {
    await mountForm('/users/user-admin');

    expect(wrapper.find('[data-test="user-role"]').attributes('disabled')).toBeDefined();
    expect(wrapper.find('[data-test="user-role-help"]').text()).toBe(
      'You cannot change your own role.',
    );
  });

  it('surfaces the demote rule as the role field token', async () => {
    vi.mocked(updateUser).mockRejectedValue(
      new ApiError(409, '/problems/cannot-demote-self', 'conflict'),
    );
    await mountForm('/users/user-admin');

    await wrapper.find('[data-test="user-save"]').trigger('click');
    await flushPromises();

    expect(wrapper.find('[data-test="user-role-error"]').text()).toBe(
      'You cannot remove your own administrator rights.',
    );
    expect(wrapper.find('[data-test="user-retry"]').exists()).toBe(true);
  });
});
