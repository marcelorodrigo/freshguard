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

const stub = { template: '<div><h1>Content</h1></div>' };

let wrapper: VueWrapper;
let router: Router;

async function mountShell(path = '/items'): Promise<void> {
  router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/', name: 'today', component: stub },
      { path: '/items', name: 'items', component: stub },
      { path: '/items/:id', name: 'item-edit', component: stub },
      { path: '/locations', name: 'locations', component: stub },
      { path: '/users', name: 'users', component: stub },
      { path: '/profile', name: 'profile', component: stub },
      { path: '/login', name: 'login', component: stub },
    ],
  });
  await router.push(path);
  await router.isReady();

  const i18n = createI18n({
    legacy: false,
    locale: 'en',
    messages: { en, 'pt-BR': ptBR },
  });
  wrapper = mount(AppShell, { attachTo: document.body, global: { plugins: [router, i18n] } });
  await flushPromises();
}

beforeEach(() => {
  vi.clearAllMocks();
  session.user = {
    id: 'user-1',
    name: 'Marcelo Rodrigo',
    email: 'm@example.com',
    is_admin: true,
    must_reset: false,
    created_at: '2026-01-24T08:27:26Z',
    updated_at: '2026-01-24T08:27:26Z',
  };
});

afterEach(() => {
  wrapper?.unmount();
  document.body.innerHTML = '';
  localStorage.clear();
  document.documentElement.classList.remove('dark');
});

/** Elements Tab can reach before `main`, in document order, with a closed menu excluded. */
function stopsBeforeMain(): HTMLElement[] {
  const element = wrapper.element as HTMLElement;
  const main = element.querySelector('main');
  if (main === null) {
    return [];
  }

  return [...element.querySelectorAll<HTMLElement>('a[href], button:not([disabled]), summary, [tabindex]')]
    .filter((candidate) => candidate.tagName === 'SUMMARY' || candidate.tabIndex >= 0)
    .filter((candidate) => {
      const menu = candidate.closest('details');
      return menu === null || menu.hasAttribute('open') || candidate.tagName === 'SUMMARY';
    })
    .filter((candidate) => Boolean(candidate.compareDocumentPosition(main) & Node.DOCUMENT_POSITION_FOLLOWING));
}

describe('AppShell', () => {
  it('puts the skip link first and the three destinations in one order before main', async () => {
    await mountShell();

    expect(wrapper.find('[data-test="skip-link"]').attributes('href')).toBe('#main');
    expect(wrapper.find('main').attributes('id')).toBe('main');
    expect(wrapper.findAll('[data-test^="destination-"]').map((link) => link.attributes('data-test'))).toEqual([
      'destination-today',
      'destination-items',
      'destination-locations',
    ]);
    expect(wrapper.find('[data-test="destination-items"]').attributes('aria-current')).toBe('page');
  });

  it('keeps exactly seven focusable stops before main', async () => {
    await mountShell();

    expect(stopsBeforeMain()).toHaveLength(7);
  });

  it('makes the scheme switch one Tab stop that reaches all three preferences', async () => {
    await mountShell();

    const radios = wrapper.findAll('[data-test="theme-switch"] [role="radio"]');
    expect(radios).toHaveLength(3);
    expect(radios.filter((radio) => radio.attributes('tabindex') === '0')).toHaveLength(1);
    expect(radios.filter((radio) => radio.attributes('tabindex') === '-1')).toHaveLength(2);

    await wrapper.find('[data-test="theme-switch"] [role="radio"][tabindex="0"]').trigger('keydown', {
      key: 'ArrowRight',
    });

    expect(wrapper.find('[data-test="theme-light"]').attributes('aria-checked')).toBe('true');
    expect(wrapper.find('[data-test="theme-light"]').attributes('tabindex')).toBe('0');
  });

  it('still signs out from the user menu', async () => {
    await mountShell();

    await wrapper.find('[data-test="shell-sign-out"]').trigger('click');
    await flushPromises();

    expect(signOut).toHaveBeenCalled();
  });

  it('hides Members from a non-admin', async () => {
    if (session.user !== null) {
      session.user.is_admin = false;
    }
    await mountShell();

    expect(wrapper.find('[data-test="members-link"]').exists()).toBe(false);
  });
});
