import { flushPromises, mount, type VueWrapper } from '@vue/test-utils';
import { reactive } from 'vue';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { createI18n } from 'vue-i18n';
import { createMemoryHistory, createRouter, type Router } from 'vue-router';

import { en } from '../locales/en';
import { ptBR } from '../locales/pt-BR';
import { session, signOut } from '../session';
import AppShell from './AppShell.vue';

vi.mock('../session', () => ({
  session: reactive({ user: null }),
  signOut: vi.fn(),
}));

vi.mock('../notifications', () => ({
  syncNotifications: vi.fn(async () => 'granted'),
}));

vi.mock('../toast', () => ({ pushToast: vi.fn() }));

const stub = { template: '<div />' };

let wrapper: VueWrapper;
let router: Router;

async function mountShell(): Promise<void> {
  router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/', component: stub },
      { path: '/quick-consume', component: stub },
      { path: '/items', component: stub },
      { path: '/items/:id', component: stub },
      { path: '/locations', component: stub },
      { path: '/locations/:id', component: stub },
      { path: '/users', component: stub },
      { path: '/users/:id', component: stub },
      { path: '/profile', component: stub },
      { path: '/login', component: stub },
    ],
  });
  await router.push('/items');
  await router.isReady();

  const i18n = createI18n({
    legacy: false,
    locale: 'en',
    messages: { en, 'pt-BR': ptBR },
  });
  wrapper = mount(AppShell, { global: { plugins: [router, i18n] } });
  await flushPromises();
}

beforeEach(() => {
  vi.clearAllMocks();
  session.user = {
    id: 'user-1',
    name: 'Marcelo',
    email: 'm@example.com',
    is_admin: true,
    must_reset: false,
    created_at: '2026-01-24T08:27:26Z',
    updated_at: '2026-01-24T08:27:26Z',
  };
});

afterEach(() => {
  wrapper?.unmount();
  localStorage.clear();
  document.documentElement.classList.remove('dark');
});

describe('AppShell', () => {
  it('puts the theme switch in the header, before the user menu', async () => {
    await mountShell();

    const switchEl = wrapper.find('header [data-test="theme-switch"]');
    const menuEl = wrapper.find('header summary');

    expect(switchEl.exists()).toBe(true);
    expect(menuEl.exists()).toBe(true);
    expect(
      switchEl.element.compareDocumentPosition(menuEl.element) &
        Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
  });

  it('changes the scheme from the header', async () => {
    await mountShell();

    await wrapper.find('header [data-test="theme-dark"]').trigger('click');

    expect(
      wrapper.find('header [data-test="theme-dark"]').attributes('aria-pressed'),
    ).toBe('true');
    expect(document.documentElement.classList.contains('dark')).toBe(true);
  });

  it('still signs out from the user menu', async () => {
    await mountShell();

    await wrapper.find('[data-test="shell-sign-out"]').trigger('click');
    await flushPromises();

    expect(signOut).toHaveBeenCalled();
  });
});
