import { mount, type VueWrapper } from '@vue/test-utils';
import { describe, expect, it } from 'vitest';
import { createI18n } from 'vue-i18n';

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
    attrs: { 'data-test': 'shell' },
    slots: {
      default: '<p data-test="body">Body</p>',
      footer: '<button data-test="footer" type="button">Ok</button>',
    },
    global: { plugins: [i18n] },
  });
}

function shell(wrapper: VueWrapper) {
  return wrapper.get('[data-test="shell"]');
}

describe('ModalDialog', () => {
  it('mirrors the open prop onto the native dialog', async () => {
    const wrapper = mountDialog();

    expect(shell(wrapper).attributes('open')).toBeUndefined();

    await wrapper.setProps({ open: true });
    expect(shell(wrapper).attributes('open')).toBeDefined();

    await wrapper.setProps({ open: false });
    expect(shell(wrapper).attributes('open')).toBeUndefined();
  });

  it('renders the body and footer slots', () => {
    const wrapper = mountDialog({ open: true });

    expect(wrapper.get('[data-test="body"]').text()).toBe('Body');
    expect(wrapper.get('[data-test="footer"]').text()).toBe('Ok');
  });

  it('asks the owner to close on escape', async () => {
    const wrapper = mountDialog({ open: true });

    await shell(wrapper).trigger('keydown', { key: 'Escape' });

    expect(wrapper.emitted('close')).toHaveLength(1);
  });

  it('asks the owner to close on a cancel event', async () => {
    const wrapper = mountDialog({ open: true });

    await shell(wrapper).trigger('cancel');

    expect(wrapper.emitted('close')).toHaveLength(1);
  });

  it('asks the owner to close on a backdrop click', async () => {
    const wrapper = mountDialog({ open: true });

    await shell(wrapper).trigger('click');

    expect(wrapper.emitted('close')).toHaveLength(1);
  });

  it('asks the owner to close when the dialog closes natively', async () => {
    const wrapper = mountDialog({ open: true });

    await shell(wrapper).trigger('close');

    expect(wrapper.emitted('close')).toHaveLength(1);
  });

  it('keeps a click inside the content from closing', async () => {
    const wrapper = mountDialog({ open: true });

    await wrapper.get('[data-test="body"]').trigger('click');

    expect(wrapper.emitted('close')).toBeUndefined();
  });

  it('stays silent while the owner holds it closed', async () => {
    const wrapper = mountDialog();

    await shell(wrapper).trigger('keydown', { key: 'Escape' });
    await shell(wrapper).trigger('cancel');
    await shell(wrapper).trigger('click');

    expect(wrapper.emitted('close')).toBeUndefined();
  });

  it('renders a close button only when closable', async () => {
    expect(mountDialog({ open: true }).find('[data-test="modal-close"]').exists()).toBe(false);

    const wrapper = mountDialog({ open: true, closable: true });
    const button = wrapper.get('[data-test="modal-close"]');

    expect(button.attributes('aria-label')).toBe(en.common.close);

    await button.trigger('click');
    expect(wrapper.emitted('close')).toHaveLength(1);
  });
});
