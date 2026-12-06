import { flushPromises, mount, type VueWrapper } from '@vue/test-utils';
import { reactive } from 'vue';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { createI18n } from 'vue-i18n';
import { createMemoryHistory, createRouter, type Router } from 'vue-router';

import { ApiError, updateMe, type User } from '../api';
import { i18n } from '../i18n';
import { en } from '../locales/en';
import { ptBR } from '../locales/pt-BR';
import { THEME_STORAGE_KEY } from '../theme';
import { session, signOut } from '../session';
import { pushToast } from '../toast';
import ProfileView from './ProfileView.vue';

vi.mock('../api', async () => {
  const actual = await vi.importActual<typeof import('../api')>('../api');

  return { ...actual, updateMe: vi.fn() };
});

vi.mock('../toast', () => ({ pushToast: vi.fn() }));

vi.mock('../session', () => ({
  session: reactive({ user: null }),
  signOut: vi.fn(),
}));

function makeUser(overrides: Partial<User> = {}): User {
  return {
    id: 'user-1',
    name: 'Marcelo',
    email: 'm@example.com',
    is_admin: true,
    must_reset: false,
    created_at: '2026-01-24T08:27:26Z',
    updated_at: '2026-01-24T08:27:26Z',
    ...overrides,
  };
}

let user: User;
let wrapper: VueWrapper;
let router: Router;

async function mountView(locale: 'en' | 'pt-BR' = 'en'): Promise<void> {
  router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/profile', name: 'profile', component: ProfileView },
      { path: '/login', name: 'login', component: { template: '<div />' } },
      { path: '/items', name: 'items', component: { template: '<div />' } },
    ],
  });
  await router.push('/profile');
  await router.isReady();

  const i18n = createI18n({
    legacy: false,
    locale,
    messages: { en, 'pt-BR': ptBR },
  });
  wrapper = mount(ProfileView, {
    attachTo: document.body,
    global: { plugins: [router, i18n] },
  });
  await flushPromises();
}

beforeEach(() => {
  vi.clearAllMocks();
  user = makeUser();
  session.user = user;
  vi.mocked(updateMe).mockImplementation(async (patch) => ({
    ...user,
    ...patch,
  }));
});
afterEach(() => {
  wrapper?.unmount();
  document.body.innerHTML = '';
  localStorage.clear();
  i18n.global.locale.value = 'en';
  document.documentElement.classList.remove('dark');
});

/** The form's one Save, submitted the way a browser submits it. */
async function submit(): Promise<void> {
  await wrapper.find('[data-test="profile-form"]').trigger('submit');
  await flushPromises();
}

/** The password fields are asked for; one disclosure, one Save (ADR 0007 §8). */
async function openPasswordSection(): Promise<void> {
  await wrapper.find('[data-test="profile-password-toggle"]').trigger('click');
  await flushPromises();
}

describe('ProfileView', () => {
  it('starts from the signed-in account', async () => {
    await mountView();

    expect(
      (wrapper.find('[data-test="profile-name"]').element as HTMLInputElement).value,
    ).toBe('Marcelo');
    expect(
      (wrapper.find('[data-test="profile-email"]').element as HTMLInputElement).value,
    ).toBe('m@example.com');
  });

  it('saves name and email without asking for the current password', async () => {
    await mountView();

    await wrapper.find('[data-test="profile-name"]').setValue('Marcelo Renamed');
    await wrapper.find('[data-test="profile-email"]').setValue('marcelo@example.com');
    await submit();

    expect(updateMe).toHaveBeenCalledWith({
      name: 'Marcelo Renamed',
      email: 'marcelo@example.com',
    });
    expect(session.user?.name).toBe('Marcelo Renamed');
    expect(pushToast).toHaveBeenCalledWith({
      level: 'success',
      title: en.profile.updated,
    });
  });

  it('validates a field on blur and keeps Save enabled while it is invalid', async () => {
    await mountView();

    const email = wrapper.find('[data-test="profile-email"]');
    await email.setValue('not-an-email');
    await email.trigger('blur');

    expect(wrapper.find('[data-test="profile-email-error"]').text()).toBe(en.errors.email);
    expect(email.attributes('aria-invalid')).toBe('true');
    expect(email.attributes('aria-describedby')).toBe('profile-email-error');
    expect(wrapper.find('[data-test="profile-save"]').attributes('disabled')).toBeUndefined();
  });

  it('sends focus to the first invalid field on submit', async () => {
    await mountView();
    await openPasswordSection();

    await wrapper.find('[data-test="profile-new-password"]').setValue('a good password');
    await submit();

    expect(document.activeElement?.id).toBe('profile-current-password');
    expect(wrapper.find('[data-test="profile-current-password"]').attributes('aria-invalid')).toBe(
      'true',
    );
  });

  it('puts the details and the password behind one Save', async () => {
    await mountView();

    expect(wrapper.findAll('[data-test="profile-form"] button[type="submit"]')).toHaveLength(1);

    await openPasswordSection();

    expect(wrapper.findAll('[data-test="profile-form"] button[type="submit"]')).toHaveLength(1);
  });

  it('hides the password fields behind one disclosure until asked for', async () => {
    await mountView();

    expect(wrapper.find('[data-test="profile-current-password"]').isVisible()).toBe(false);

    await openPasswordSection();

    expect(wrapper.find('[data-test="profile-current-password"]').isVisible()).toBe(true);
    expect(wrapper.find('[data-test="profile-new-password"]').isVisible()).toBe(true);
    expect(wrapper.find('[data-test="profile-password-confirmation"]').isVisible()).toBe(true);
  });

  it('requires the current password before changing the password', async () => {
    await mountView();
    await openPasswordSection();

    await wrapper.find('[data-test="profile-new-password"]').setValue('a good password');
    await wrapper
      .find('[data-test="profile-password-confirmation"]')
      .setValue('a good password');
    await submit();

    expect(updateMe).not.toHaveBeenCalled();
    expect(wrapper.text()).toContain(en.errors.required);
  });

  it('refuses a confirmation that does not match', async () => {
    await mountView();
    await openPasswordSection();

    await wrapper.find('[data-test="profile-current-password"]').setValue('old password');
    await wrapper.find('[data-test="profile-new-password"]').setValue('a good password');
    await wrapper
      .find('[data-test="profile-password-confirmation"]')
      .setValue('another password');
    await submit();

    expect(updateMe).not.toHaveBeenCalled();
    expect(wrapper.text()).toContain(en.auth.passwordMismatch);
  });

  it('changes the password with the current one and clears the fields', async () => {
    await mountView();
    await openPasswordSection();

    await wrapper.find('[data-test="profile-current-password"]').setValue('old password');
    await wrapper.find('[data-test="profile-new-password"]').setValue('a good password');
    await wrapper
      .find('[data-test="profile-password-confirmation"]')
      .setValue('a good password');
    await submit();

    expect(updateMe).toHaveBeenCalledWith({
      name: 'Marcelo',
      email: 'm@example.com',
      current_password: 'old password',
      password: 'a good password',
    });
    expect(
      (wrapper.find('[data-test="profile-current-password"]').element as HTMLInputElement)
        .value,
    ).toBe('');
  });

  it('shows the server rule token under the current password field', async () => {
    vi.mocked(updateMe).mockRejectedValue(
      new ApiError(422, '/problems/invalid-input', 'Invalid Input', [
        { field: 'current_password', rule: 'mismatch' },
      ]),
    );
    await mountView();
    await openPasswordSection();

    await wrapper.find('[data-test="profile-current-password"]').setValue('wrong password');
    await wrapper.find('[data-test="profile-new-password"]').setValue('a good password');
    await wrapper
      .find('[data-test="profile-password-confirmation"]')
      .setValue('a good password');
    await submit();

    expect(wrapper.text()).toContain(en.errors.mismatch);
    expect(wrapper.find('[data-test="profile-error"]').exists()).toBe(true);
  });

  it('signs out and returns to login', async () => {
    await mountView();

    await wrapper.find('[data-test="profile-sign-out"]').trigger('click');
    await flushPromises();

    expect(signOut).toHaveBeenCalled();
    expect(router.currentRoute.value.name).toBe('login');
  });

  it('keeps sign out in its own section, outside the form with the one Save', async () => {
    await mountView();

    const section = wrapper.find('[data-test="profile-sign-out-section"]');

    expect(section.exists()).toBe(true);
    expect(section.text()).toContain(en.auth.signOutHelp);
    expect(wrapper.find('form [data-test="profile-sign-out"]').exists()).toBe(false);
  });

  it('says the preferences are stored on this device', async () => {
    await mountView();

    expect(wrapper.find('[data-test="profile-preferences"]').text()).toContain(
      en.profile.storedOnDevice,
    );
  });

  it('applies a language choice on press and remembers it', async () => {
    await mountView();

    expect(wrapper.find('form [data-test="profile-language-pt"]').exists()).toBe(false);

    await wrapper.find('[data-test="profile-language-pt"]').trigger('click');

    expect(localStorage.getItem('freshguard.locale')).toBe('pt-BR');
    expect(i18n.global.locale.value).toBe('pt-BR');
  });
});

describe('ProfileView theme control', () => {
  it('offers all three preferences and marks the active one', async () => {
    await mountView();

    for (const theme of ['system', 'light', 'dark']) {
      const pressed = wrapper
        .find(`[data-test="profile-theme-${theme}"]`)
        .attributes('aria-checked');

      expect(pressed).toBe(theme === 'system' ? 'true' : 'false');
    }
  });

  it('remembers a chosen theme and repaints the document', async () => {
    await mountView();

    await wrapper.find('[data-test="profile-theme-dark"]').trigger('click');

    expect(localStorage.getItem(THEME_STORAGE_KEY)).toBe('dark');
    expect(document.documentElement.classList.contains('dark')).toBe(true);
    expect(
      wrapper.find('[data-test="profile-theme-dark"]').attributes('aria-checked'),
    ).toBe('true');
    for (const theme of ['system', 'light']) {
      expect(
        wrapper.find(`[data-test="profile-theme-${theme}"]`).attributes('aria-checked'),
      ).toBe('false');
    }
  });

  it('goes back to the device preference', async () => {
    await mountView();
    await wrapper.find('[data-test="profile-theme-dark"]').trigger('click');

    await wrapper.find('[data-test="profile-theme-system"]').trigger('click');

    expect(localStorage.getItem(THEME_STORAGE_KEY)).toBe('system');
    expect(document.documentElement.classList.contains('dark')).toBe(false);
  });

  it('speaks both locales', async () => {
    await mountView('pt-BR');

    expect(wrapper.text()).toContain(ptBR.profile.appearance);
    expect(wrapper.find('[data-test="profile-theme-system"]').text()).toBe(
      ptBR.theme.system,
    );
    expect(wrapper.find('[data-test="profile-theme-light"]').text()).toBe(
      ptBR.theme.light,
    );
    expect(wrapper.find('[data-test="profile-theme-dark"]').text()).toBe(
      ptBR.theme.dark,
    );
  });
});
