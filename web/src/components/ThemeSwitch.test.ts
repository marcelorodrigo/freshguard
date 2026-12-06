import { mount, type VueWrapper } from '@vue/test-utils';
import { nextTick } from 'vue';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { createI18n } from 'vue-i18n';

import { en } from '../locales/en';
import { ptBR } from '../locales/pt-BR';
import { setTheme, THEME_EVENT, THEME_STORAGE_KEY } from '../theme';
import ThemeSwitch from './ThemeSwitch.vue';

const wrappers: VueWrapper[] = [];

function mountSwitch(props: { labels?: boolean; testPrefix?: string } = {}): VueWrapper {
  const i18n = createI18n({
    legacy: false,
    locale: 'en',
    messages: { en, 'pt-BR': ptBR },
  });
  const wrapper = mount(ThemeSwitch, { props, global: { plugins: [i18n] } });
  wrappers.push(wrapper);
  return wrapper;
}

function pressed(wrapper: VueWrapper, option: string): string | undefined {
  return wrapper.find(`[data-test="theme-${option}"]`).attributes('aria-checked');
}

afterEach(() => {
  while (wrappers.length > 0) {
    wrappers.pop()?.unmount();
  }
  vi.restoreAllMocks();
  setTheme('system');
  localStorage.clear();
  document.documentElement.classList.remove('dark');
});

describe('ThemeSwitch', () => {
  it('offers the three preferences in the order the module declares', () => {
    const wrapper = mountSwitch();
    const buttons = wrapper.findAll('[role="radiogroup"] button');

    expect(buttons).toHaveLength(3);
    expect(buttons.map((button) => button.attributes('data-test'))).toEqual([
      'theme-system',
      'theme-light',
      'theme-dark',
    ]);
    expect(wrapper.find('[role="radiogroup"]').attributes('aria-label')).toBe(en.theme.group);
  });

  it('starts from the stored preference and marks it pressed', () => {
    localStorage.setItem(THEME_STORAGE_KEY, 'dark');

    const wrapper = mountSwitch();

    expect(pressed(wrapper, 'dark')).toBe('true');
    expect(pressed(wrapper, 'system')).toBe('false');
    expect(pressed(wrapper, 'light')).toBe('false');
  });

  it('names each segment without showing the name by default', () => {
    const wrapper = mountSwitch();

    expect(wrapper.find('[data-test="theme-dark"]').attributes('aria-label')).toBe(
      en.theme.dark,
    );
    expect(wrapper.find('[data-test="theme-dark"]').text()).toBe('');
  });

  it('names each segment on the control, not through a wrapping label', () => {
    const wrapper = mountSwitch({ labels: true });

    expect(wrapper.findAll('label')).toHaveLength(0);
    expect(wrapper.find('[data-test="theme-dark"]').attributes('aria-label')).toBe(
      en.theme.dark,
    );
  });

  it('draws the names when asked, and honours the test prefix', () => {
    const wrapper = mountSwitch({ labels: true, testPrefix: 'profile-theme' });

    expect(wrapper.find('[data-test="profile-theme-light"]').text()).toBe(en.theme.light);
    expect(wrapper.find('[data-test="profile-theme-switch"]').exists()).toBe(true);
  });

  it('persists and repaints on one click', async () => {
    const wrapper = mountSwitch();

    await wrapper.find('[data-test="theme-dark"]').trigger('click');

    expect(localStorage.getItem(THEME_STORAGE_KEY)).toBe('dark');
    expect(document.documentElement.classList.contains('dark')).toBe(true);
    expect(pressed(wrapper, 'dark')).toBe('true');
    expect(pressed(wrapper, 'system')).toBe('false');
  });

  it('keeps a second mounted switch on the same page in step', async () => {
    const header = mountSwitch();
    const profile = mountSwitch({ testPrefix: 'profile-theme' });

    await header.find('[data-test="theme-dark"]').trigger('click');

    expect(
      profile.find('[data-test="profile-theme-dark"]').attributes('aria-checked'),
    ).toBe('true');
    expect(
      profile.find('[data-test="profile-theme-system"]').attributes('aria-checked'),
    ).toBe('false');
  });

  it('follows a choice made elsewhere on the page', async () => {
    const wrapper = mountSwitch();

    setTheme('light');
    await nextTick();

    expect(pressed(wrapper, 'light')).toBe('true');
  });

  it('stops listening once unmounted', () => {
    const remove = vi.spyOn(document, 'removeEventListener');
    const wrapper = mountSwitch();

    wrapper.unmount();
    wrappers.pop();

    expect(remove).toHaveBeenCalledWith(THEME_EVENT, expect.any(Function));
  });
});
