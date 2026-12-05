import { mount, type VueWrapper } from '@vue/test-utils';
import { describe, expect, it } from 'vitest';
import { createI18n } from 'vue-i18n';

import { Dialog } from '@ui-sdk/vue/dialog';

import ModalDialog from './ModalDialog.vue';
import { en } from '../locales/en';

type ModalDialogProps = Partial<{
  open: boolean;
  closable: boolean;
  transition: boolean;
}>;

function mountDialog(props: ModalDialogProps = {}): VueWrapper {
  const i18n = createI18n({ legacy: false, locale: 'en', messages: { en } });

  return mount(ModalDialog, {
    props: { open: false, ...props },
    attrs: { 'data-test': 'shell', 'aria-labelledby': 'dialog-title' },
    slots: {
      default: '<p data-test="body">Body</p>',
      footer: '<button data-test="footer" type="button">Ok</button>',
    },
    global: { plugins: [i18n] },
  });
}

describe('ModalDialog', () => {
  it('renders its content only while open', async () => {
    const wrapper = mountDialog();

    expect(wrapper.find('[data-test="shell"]').exists()).toBe(false);

    await wrapper.setProps({ open: true });
    expect(wrapper.get('[data-test="shell"]').attributes('data-slot')).toBe('dialog-content');

    await wrapper.setProps({ open: false });
    expect(wrapper.find('[data-test="shell"]').exists()).toBe(false);
  });

  it('passes the caller attributes to the panel it paints', () => {
    const wrapper = mountDialog({ open: true });

    expect(wrapper.get('[data-test="shell"]').attributes('aria-labelledby')).toBe('dialog-title');
  });

  it('renders the body and footer slots', () => {
    const wrapper = mountDialog({ open: true });

    expect(wrapper.get('[data-test="body"]').text()).toBe('Body');
    expect(wrapper.get('[data-test="footer"]').text()).toBe('Ok');
  });

  it('renders a close button only when closable', async () => {
    expect(mountDialog({ open: true }).find('[data-test="modal-close"]').exists()).toBe(false);

    const wrapper = mountDialog({ open: true, closable: true });
    const button = wrapper.get('[data-test="modal-close"]');

    expect(button.attributes('aria-label')).toBe(en.common.close);

    await button.trigger('click');
    expect(wrapper.emitted('close')).toHaveLength(1);
  });

  it('asks the owner to close when the dialog is dismissed, and only while open', async () => {
    const open = mountDialog({ open: true });

    open.findComponent(Dialog).vm.$emit('openChange', false, { reason: 'escape-key' });
    await open.vm.$nextTick();

    expect(open.emitted('close')).toHaveLength(1);

    const closed = mountDialog();
    closed.findComponent(Dialog).vm.$emit('openChange', false, { reason: 'escape-key' });
    await closed.vm.$nextTick();

    expect(closed.emitted('close')).toBeUndefined();
  });
});
