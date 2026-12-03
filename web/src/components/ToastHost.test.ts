import { flushPromises, mount, type VueWrapper } from '@vue/test-utils';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { createI18n } from 'vue-i18n';

import { en } from '../locales/en';
import { dismissToast, pushToast, useToasts, type ToastLevel } from '../toast';
import ToastHost from './ToastHost.vue';

const wrappers: VueWrapper[] = [];

function mountHost(): VueWrapper {
  const i18n = createI18n({ legacy: false, locale: 'en', messages: { en } });
  const wrapper = mount(ToastHost, { global: { plugins: [i18n] } });
  wrappers.push(wrapper);
  return wrapper;
}

afterEach(() => {
  while (wrappers.length > 0) {
    wrappers.pop()?.unmount();
  }
  useToasts().items.splice(0);
  vi.useRealTimers();
});

describe('ToastHost', () => {
  const levels: ToastLevel[] = ['success', 'warning', 'error', 'info'];

  it('draws one toast per level, in the order they were pushed', async () => {
    const wrapper = mountHost();
    for (const level of levels) {
      pushToast({ level, title: `a ${level} toast` });
    }
    await flushPromises();

    const toasts = wrapper.findAll('[data-test="toast"]');
    expect(toasts).toHaveLength(levels.length);
    expect(toasts.map((toast) => toast.text())).toEqual(
      levels.map((level) => `a ${level} toast`),
    );
  });

  it('shows the body only when the toast carries one', async () => {
    const wrapper = mountHost();
    pushToast({ level: 'success', title: 'Item created', body: 'Shelf B' });
    pushToast({ level: 'info', title: 'Signed in' });
    await flushPromises();

    const toasts = wrapper.findAll('[data-test="toast"]');
    expect(toasts[0]?.text()).toContain('Shelf B');
    expect(toasts[1]?.text()).toBe('Signed in');
  });

  it('dismisses only the toast whose button was pressed', async () => {
    const wrapper = mountHost();
    pushToast({ level: 'warning', title: 'Careful' });
    const kept = pushToast({ level: 'error', title: 'Failed' });
    await flushPromises();

    expect(wrapper.findAll('[data-test="toast"]')).toHaveLength(2);

    const closeButtons = wrapper.findAll('[data-test="toast"] button');
    expect(closeButtons[0]?.attributes('aria-label')).toBe(en.common.close);
    await closeButtons[0]?.trigger('click');

    expect(wrapper.findAll('[data-test="toast"]')).toHaveLength(1);
    expect(useToasts().items.map((toast) => toast.id)).toEqual([kept]);
  });

  it('stops drawing a toast that was dismissed elsewhere', async () => {
    const wrapper = mountHost();
    const id = pushToast({ level: 'info', title: 'Signed in' });
    await flushPromises();

    dismissToast(id);
    await flushPromises();

    expect(wrapper.findAll('[data-test="toast"]')).toHaveLength(0);
  });
});
