import { flushPromises, mount, type VueWrapper } from '@vue/test-utils';
import { nextTick } from 'vue';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { createI18n } from 'vue-i18n';
import { createMemoryHistory, createRouter, type Router } from 'vue-router';

import { expectAuthFrame } from '../test/authFrame';
import { ApiError } from '../api';
import { en } from '../locales/en';
import { signIn } from '../session';
import LoginView from './LoginView.vue';

vi.mock('../session', () => ({ signIn: vi.fn() }));

const stub = { template: '<div />' };

let wrapper: VueWrapper;
let router: Router;

async function mountView(path = '/login'): Promise<void> {
  router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/login', name: 'login', component: LoginView },
      { path: '/items', name: 'items', component: stub },
      { path: '/locations', name: 'locations', component: stub },
    ],
  });
  await router.push(path);
  await router.isReady();

  const i18n = createI18n({ legacy: false, locale: 'en', messages: { en } });
  wrapper = mount(LoginView, { global: { plugins: [router, i18n] } });
  await flushPromises();
}

/** The form owns the submit, so the click a browser makes is spelled as one. */
async function submit(): Promise<void> {
  await wrapper.find('form').trigger('submit');
  await flushPromises();
}

function fill(email: string, password: string): Promise<unknown> {
  return Promise.all([
    wrapper.find('#login-email').setValue(email),
    wrapper.find('#login-password').setValue(password),
  ]);
}

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(signIn).mockResolvedValue({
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
  vi.useRealTimers();
});

describe('LoginView', () => {
  it('draws the one auth frame, with no card and no preference control', async () => {
    await mountView();

    expectAuthFrame(wrapper, en);
  });

  it('spends three stops, with the submit third (ADR 0007 §9)', async () => {
    await mountView();

    const stops = wrapper.findAll('input, button, a[href]');

    expect(stops).toHaveLength(3);
    expect(stops.at(2)?.attributes('type')).toBe('submit');
  });

  it('says recovery is an administrator or the printed command', async () => {
    await mountView();

    expect(wrapper.find('[data-test="login-no-self-service-reset"]').text()).toBe(
      en.auth.noSelfServiceReset,
    );
    expect(wrapper.find('a[href*="password-reset"]').exists()).toBe(false);
  });

  it('signs in with the trimmed email and follows the deep link', async () => {
    await mountView('/login?redirect=/locations');
    await fill('  m@example.com  ', 'a good password');
    await submit();

    expect(signIn).toHaveBeenCalledWith('m@example.com', 'a good password');
    expect(router.currentRoute.value.path).toBe('/locations');
  });

  it('keeps a redirect that leaves the app on the inventory', async () => {
    await mountView('/login?redirect=//evil.example/steal');
    await fill('m@example.com', 'a good password');
    await submit();

    expect(router.currentRoute.value.path).toBe('/');
  });

  it('disables the form while the request is in flight', async () => {
    let settle: (() => void) | undefined;
    vi.mocked(signIn).mockImplementation(
      () =>
        new Promise((resolve) => {
          settle = () =>
            resolve({
              id: 'user-1',
              name: 'Marcelo',
              email: 'm@example.com',
              is_admin: true,
              must_reset: false,
              created_at: '2026-01-24T08:27:26Z',
              updated_at: '2026-01-24T08:27:26Z',
            });
        }),
    );

    await mountView();
    await fill('m@example.com', 'a good password');
    await wrapper.find('form').trigger('submit');

    expect(wrapper.find('button[type="submit"]').text()).toBe(en.auth.signingIn);
    expect(wrapper.find('button[type="submit"]').attributes('disabled')).toBeDefined();

    settle?.();
    await flushPromises();
  });

  it('names credentials that do not match', async () => {
    vi.mocked(signIn).mockRejectedValue(
      new ApiError(401, '/problems/unauthorized', 'Unauthorized'),
    );

    await mountView();
    await fill('m@example.com', 'wrong');
    await submit();

    expect(wrapper.find('[data-test="login-error"]').text()).toBe(
      en.auth.invalidCredentials,
    );
    expect(router.currentRoute.value.path).toBe('/login');
  });

  it('cools down after five failures and reopens when the minute is up', async () => {
    vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] });
    vi.mocked(signIn).mockRejectedValue(
      new ApiError(401, '/problems/unauthorized', 'Unauthorized'),
    );

    await mountView();
    await fill('m@example.com', 'wrong');

    for (let attempt = 1; attempt <= 4; attempt += 1) {
      await submit();
      expect(wrapper.find('[data-test="login-cooldown"]').exists()).toBe(false);
    }

    await submit();

    const cooldown = wrapper.find('[data-test="login-cooldown"]');
    expect(cooldown.text()).toBe(en.auth.cooldown.replace('{seconds}', '60'));
    // <output> carries the status role implicitly; the attribute would duplicate it.
    expect(cooldown.element.tagName).toBe('OUTPUT');
    expect(cooldown.attributes('role')).toBeUndefined();
    expect(wrapper.find('button[type="submit"]').attributes('disabled')).toBeDefined();

    vi.advanceTimersByTime(1_000);
    await nextTick();

    expect(wrapper.find('[data-test="login-cooldown"]').text()).toBe(
      en.auth.cooldown.replace('{seconds}', '59'),
    );

    vi.advanceTimersByTime(59_000);
    await nextTick();

    expect(wrapper.find('[data-test="login-cooldown"]').exists()).toBe(false);
    expect(wrapper.find('button[type="submit"]').attributes('disabled')).toBeUndefined();
  });

  it('stays closed while the cooldown is running', async () => {
    vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] });
    vi.mocked(signIn).mockRejectedValue(
      new ApiError(429, '/problems/rate-limited', 'Too Many Requests'),
    );

    await mountView();
    await fill('m@example.com', 'a good password');
    await submit();

    expect(wrapper.find('[data-test="login-cooldown"]').text()).toBe(
      en.auth.cooldown.replace('{seconds}', '60'),
    );
    // The countdown is the reason the submit is disabled; no second alert.
    expect(wrapper.find('[data-test="login-error"]').exists()).toBe(false);

    await submit();

    expect(signIn).toHaveBeenCalledTimes(1);
  });

  it('answers an unrecognized problem type with the generic sentence', async () => {
    vi.mocked(signIn).mockRejectedValue(
      new ApiError(500, '/problems/internal', 'Internal Server Error'),
    );

    await mountView();
    await fill('m@example.com', 'a good password');
    await submit();

    expect(wrapper.find('[data-test="login-error"]').text()).toBe(en.errors.internal);
  });

  it('answers a failure that never reached the API with the transport sentence', async () => {
    vi.mocked(signIn).mockRejectedValue(new TypeError('Failed to fetch'));

    await mountView();
    await fill('m@example.com', 'a good password');
    await submit();

    expect(wrapper.find('[data-test="login-error"]').text()).toBe(en.errors.transport);
  });
});
