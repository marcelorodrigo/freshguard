import { mount } from '@vue/test-utils';
import { describe, expect, it } from 'vitest';
import { createI18n } from 'vue-i18n';

import { en } from '../locales/en';
import AuthLayout from './AuthLayout.vue';

/*
  ADR 0007 §9: the four authentication screens are one frame — brand, `h1`, an
  optional intro, the fields, one primary action and one secondary sentence — in
  a column of at most 384 px, top-aligned below 768 px and centred above it. No
  card, because a page that happens to be signed out is not a dialog.
*/
function mountLayout(slots: Record<string, string> = {}): ReturnType<typeof mount> {
  const i18n = createI18n({ legacy: false, locale: 'en', messages: { en } });

  return mount(AuthLayout, {
    props: { title: 'Sign in', intro: 'Welcome back.' },
    slots: { default: '<p id="fields">fields</p>', ...slots },
    global: { plugins: [i18n] },
  });
}

describe('AuthLayout', () => {
  it('draws the brand, the title and the optional intro', () => {
    const wrapper = mountLayout();

    expect(wrapper.text()).toContain(en.app.title);
    expect(wrapper.find('h1').text()).toBe('Sign in');
    expect(wrapper.text()).toContain('Welcome back.');
  });

  it('is one column of at most 384 px, with no card surface', () => {
    const wrapper = mountLayout();
    const frame = wrapper.find('[data-test="auth-frame"]');

    expect(frame.exists()).toBe(true);
    expect(frame.classes()).toContain('max-w-sm');
    expect(wrapper.find('[data-test="auth-card"]').exists()).toBe(false);
    expect(frame.classes()).not.toContain('bg-surface-raised');
    expect(frame.classes()).not.toContain('shadow-raised');
    expect(frame.classes()).not.toContain('rounded-sheet');
  });

  it('draws the fields and the one secondary sentence it is given', () => {
    const wrapper = mountLayout({
      secondary: '<p data-test="secondary">Ask an administrator.</p>',
    });

    expect(wrapper.find('#fields').exists()).toBe(true);
    expect(wrapper.find('[data-test="secondary"]').text()).toBe('Ask an administrator.');
  });
});
