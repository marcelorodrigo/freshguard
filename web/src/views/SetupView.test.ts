import { flushPromises, mount, type VueWrapper } from '@vue/test-utils';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { createI18n } from 'vue-i18n';
import { createMemoryHistory, createRouter, type Router } from 'vue-router';

import { ApiError, type Violation } from '../api';
import { en } from '../locales/en';
import { createFirstAdmin } from '../session';
import SetupView from './SetupView.vue';

vi.mock('../session', () => ({ createFirstAdmin: vi.fn() }));

const stub = { template: '<div />' };

let wrapper: VueWrapper;
let router: Router;

async function mountView(): Promise<void> {
  router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/setup', name: 'setup', component: SetupView },
      { path: '/login', name: 'login', component: stub },
      { path: '/items', name: 'items', component: stub },
    ],
  });
  await router.push('/setup');
  await router.isReady();

  const i18n = createI18n({ legacy: false, locale: 'en', messages: { en } });
  wrapper = mount(SetupView, { global: { plugins: [router, i18n] } });
  await flushPromises();
}

async function submit(): Promise<void> {
  await wrapper.find('form').trigger('submit');
  await flushPromises();
}

interface Form {
  name?: string;
  email?: string;
  password?: string;
  passwordConfirmation?: string;
}

async function fill(form: Form): Promise<void> {
  await wrapper.find('#setup-name').setValue(form.name ?? 'Marcelo');
  await wrapper.find('#setup-email').setValue(form.email ?? 'm@example.com');
  await wrapper.find('#setup-password').setValue(form.password ?? 'a good password');
  await wrapper
    .find('#setup-password-confirmation')
    .setValue(form.passwordConfirmation ?? form.password ?? 'a good password');
}

function fieldError(field: string): string {
  return wrapper.find(`[data-test="setup-${field}-error"]`).text();
}

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(createFirstAdmin).mockResolvedValue({
    id: 'user-1',
    name: 'Marcelo',
    email: 'm@example.com',
    is_admin: true,
    must_reset: false,
    created_at: '2026-01-24T08:27:26Z',
    updated_at: '2026-01-24T08:27:26Z',
  });
});

afterEach(() => {
  wrapper?.unmount();
});

describe('SetupView', () => {
  it('draws the one auth frame, with no card and no preference control', async () => {
    await mountView();

    expect(wrapper.find('[data-test="auth-frame"]').exists()).toBe(true);
    expect(wrapper.find('[data-test="auth-card"]').exists()).toBe(false);
    expect(wrapper.find('[data-test^="theme-"]').exists()).toBe(false);
    expect(wrapper.text()).not.toContain(en.language.en);
    expect(wrapper.text()).not.toContain(en.language.ptBR);
  });

  it('spends five stops, with the submit fifth (ADR 0007 §9)', async () => {
    await mountView();

    const stops = wrapper.findAll('input, button, a[href]');

    expect(stops).toHaveLength(5);
    expect(stops.at(4)?.attributes('type')).toBe('submit');
  });

  const invalid: { name: string; form: Form; field: string; sentence: string }[] = [
    {
      name: 'an empty name',
      form: { name: '   ' },
      field: 'name',
      sentence: en.errors.required,
    },
    {
      name: 'an empty email',
      form: { email: '' },
      field: 'email',
      sentence: en.errors.required,
    },
    {
      name: 'a password under eight characters',
      form: { password: 'short' },
      field: 'password',
      sentence: en.errors.min,
    },
    {
      name: 'a password over the column width',
      form: { password: 'x'.repeat(256) },
      field: 'password',
      sentence: en.errors.max,
    },
    {
      name: 'a confirmation that does not match',
      form: { password: 'a good password', passwordConfirmation: 'another one' },
      field: 'password-confirmation',
      sentence: en.auth.passwordMismatch,
    },
  ];

  it.each(invalid)('refuses $name without calling the API', async (row) => {
    await mountView();
    await fill(row.form);
    await submit();

    expect(createFirstAdmin).not.toHaveBeenCalled();
    expect(fieldError(row.field)).toBe(row.sentence);
  });

  it('creates the first administrator and opens the inventory', async () => {
    await mountView();
    await fill({ name: '  Marcelo  ', email: '  m@example.com  ' });
    await submit();

    expect(createFirstAdmin).toHaveBeenCalledWith({
      name: 'Marcelo',
      email: 'm@example.com',
      password: 'a good password',
    });
    expect(router.currentRoute.value.path).toBe('/');
  });

  it('sends a household that already has an account to the login screen', async () => {
    vi.mocked(createFirstAdmin).mockRejectedValue(
      new ApiError(409, '/problems/conflict', 'Conflict'),
    );

    await mountView();
    await fill({});
    await submit();

    expect(router.currentRoute.value.path).toBe('/login');
  });

  it('places each violation under its field and names the failure', async () => {
    const violations: Violation[] = [
      { field: 'email', rule: 'unique' },
      { field: 'password', rule: 'min' },
      { field: 'not_a_field', rule: 'required' },
    ];
    vi.mocked(createFirstAdmin).mockRejectedValue(
      new ApiError(422, '/problems/invalid-input', 'Unprocessable Entity', violations),
    );

    await mountView();
    await fill({});
    await submit();

    expect(fieldError('email')).toBe(en.errors.unique);
    expect(fieldError('password')).toBe(en.errors.min);
    expect(wrapper.find('[data-test="setup-error"]').text()).toBe(
      en.errors.invalid_input,
    );
  });

  it('answers a failure that never reached the API with the transport sentence', async () => {
    vi.mocked(createFirstAdmin).mockRejectedValue(new TypeError('Failed to fetch'));

    await mountView();
    await fill({});
    await submit();

    expect(wrapper.find('[data-test="setup-error"]').text()).toBe(en.errors.transport);
  });
});
