import { flushPromises, mount, type VueWrapper } from '@vue/test-utils';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { createI18n } from 'vue-i18n';
import { createMemoryHistory, createRouter, type Router } from 'vue-router';

import { ApiError, type Violation } from '../api';
import { en } from '../locales/en';
import { changePassword, signOut } from '../session';
import { pushToast } from '../toast';
import ChangePasswordView from './ChangePasswordView.vue';

vi.mock('../session', () => ({ changePassword: vi.fn(), signOut: vi.fn() }));
vi.mock('../toast', () => ({ pushToast: vi.fn() }));

const stub = { template: '<div />' };

let wrapper: VueWrapper;
let router: Router;

async function mountView(): Promise<void> {
  router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/change-password', name: 'change-password', component: ChangePasswordView },
      { path: '/login', name: 'login', component: stub },
      { path: '/items', name: 'items', component: stub },
    ],
  });
  await router.push('/change-password');
  await router.isReady();

  const i18n = createI18n({ legacy: false, locale: 'en', messages: { en } });
  wrapper = mount(ChangePasswordView, { global: { plugins: [router, i18n] } });
  await flushPromises();
}

async function submit(): Promise<void> {
  await wrapper.find('form').trigger('submit');
  await flushPromises();
}

interface Form {
  current?: string;
  password?: string;
  confirmation?: string;
}

async function fill(form: Form): Promise<void> {
  await wrapper
    .find('#reset-current-password')
    .setValue('current' in form ? (form.current ?? '') : 'the current one');
  await wrapper
    .find('#reset-new-password')
    .setValue(form.password ?? 'a good password');
  await wrapper
    .find('#reset-password-confirmation')
    .setValue(form.confirmation ?? form.password ?? 'a good password');
}

/** The error sentence the field itself owns, not one from elsewhere on the card. */
function fieldError(field: string): string {
  return wrapper.find(`[data-test="reset-${field}-error"]`).text();
}

async function pressSignOut(): Promise<void> {
  await wrapper.find('[data-test="change-password-sign-out"]').trigger('click');
}

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(changePassword).mockResolvedValue({
    id: 'user-1',
    name: 'Marcelo',
    email: 'm@example.com',
    is_admin: true,
    must_reset: false,
    created_at: '2026-01-24T08:27:26Z',
    updated_at: '2026-01-24T08:27:26Z',
  });
  vi.mocked(signOut).mockResolvedValue(undefined);
});

afterEach(() => {
  wrapper?.unmount();
});

describe('ChangePasswordView', () => {
  it('draws the one auth frame, with no card and no preference control', async () => {
    await mountView();

    expect(wrapper.find('[data-test="auth-frame"]').exists()).toBe(true);
    expect(wrapper.find('[data-test="auth-card"]').exists()).toBe(false);
    expect(wrapper.find('[data-test^="theme-"]').exists()).toBe(false);
    expect(wrapper.text()).not.toContain(en.language.en);
    expect(wrapper.text()).not.toContain(en.language.ptBR);
  });

  it('keeps the sign-out escape, outside the form', async () => {
    await mountView();

    const escape = wrapper.find('[data-test="change-password-sign-out"]');

    expect(escape.exists()).toBe(true);
    expect(wrapper.find('form [data-test="change-password-sign-out"]').exists()).toBe(false);
  });

  const invalid: { name: string; form: Form; field: string; sentence: string }[] = [
    {
      name: 'an empty current password',
      form: { current: '' },
      field: 'current-password',
      sentence: en.errors.required,
    },
    {
      name: 'a new password under eight characters',
      form: { password: 'short', confirmation: 'short' },
      field: 'new-password',
      sentence: en.errors.min,
    },
    {
      name: 'a new password over the column width',
      form: { password: 'x'.repeat(256), confirmation: 'x'.repeat(256) },
      field: 'new-password',
      sentence: en.errors.max,
    },
    {
      name: 'a confirmation that does not match',
      form: { password: 'a good password', confirmation: 'another one' },
      field: 'password-confirmation',
      sentence: en.auth.passwordMismatch,
    },
  ];

  it.each(invalid)('refuses $name without calling the API', async (row) => {
    await mountView();
    await fill(row.form);
    await submit();

    expect(changePassword).not.toHaveBeenCalled();
    expect(fieldError(row.field)).toBe(row.sentence);
  });

  it('changes the password, confirms it and returns to the inventory', async () => {
    await mountView();
    await fill({});
    await submit();

    expect(changePassword).toHaveBeenCalledWith('the current one', 'a good password');
    expect(pushToast).toHaveBeenCalledWith({
      level: 'success',
      title: en.auth.passwordChanged,
    });
    expect(router.currentRoute.value.path).toBe('/');
  });

  it('places each violation under its field and names the failure', async () => {
    const violations: Violation[] = [
      { field: 'current_password', rule: 'mismatch' },
      { field: 'password', rule: 'min' },
      { field: 'not_a_field', rule: 'required' },
    ];
    vi.mocked(changePassword).mockRejectedValue(
      new ApiError(422, '/problems/invalid-input', 'Unprocessable Entity', violations),
    );

    await mountView();
    await fill({});
    await submit();

    expect(fieldError('current-password')).toBe(en.errors.mismatch);
    expect(fieldError('new-password')).toBe(en.errors.min);
    expect(wrapper.find('[data-test="change-password-error"]').text()).toBe(
      en.errors.invalid_input,
    );
    expect(router.currentRoute.value.path).toBe('/change-password');
  });

  it('answers a refusal with no violations with the problem sentence', async () => {
    vi.mocked(changePassword).mockRejectedValue(
      new ApiError(403, '/problems/forbidden', 'Forbidden'),
    );

    await mountView();
    await fill({});
    await submit();

    expect(wrapper.find('[data-test="change-password-error"]').text()).toBe(
      en.errors.forbidden,
    );
  });

  it('answers a failure that never reached the API with the transport sentence', async () => {
    vi.mocked(changePassword).mockRejectedValue(new TypeError('Failed to fetch'));

    await mountView();
    await fill({});
    await submit();

    expect(wrapper.find('[data-test="change-password-error"]').text()).toBe(
      en.errors.transport,
    );
  });

  it('leaves the form even when the sign out request fails', async () => {
    vi.mocked(signOut).mockRejectedValue(new TypeError('Failed to fetch'));

    await mountView();
    await pressSignOut();
    await flushPromises();

    expect(signOut).toHaveBeenCalledTimes(1);
    expect(router.currentRoute.value.path).toBe('/login');
  });
});
