import { mount, type VueWrapper } from '@vue/test-utils';
import { afterEach, describe, expect, it, vi } from 'vitest';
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

let restoreDialogDoubles: (() => void) | null = null;

afterEach(() => {
  restoreDialogDoubles?.();
  restoreDialogDoubles = null;
});

function installDialogDoubles() {
  const prototype = HTMLDialogElement.prototype as unknown as {
    showModal?: () => void;
    close?: () => void;
  };
  const originalShowModal = prototype.showModal;
  const originalClose = prototype.close;

  const showModal = vi.fn(function (this: HTMLDialogElement) {
    this.open = true;
  });
  const close = vi.fn(function (this: HTMLDialogElement) {
    this.open = false;
    this.dispatchEvent(new Event('close'));
  });

  prototype.showModal = showModal as unknown as () => void;
  prototype.close = close as unknown as () => void;

  restoreDialogDoubles = () => {
    prototype.showModal = originalShowModal;
    prototype.close = originalClose;
  };

  return { showModal, close };
}

describe('ModalDialog', () => {
  it('mirrors the open prop onto the native dialog (attribute fallback)', async () => {
    const wrapper = mountDialog();

    expect(shell(wrapper).attributes('open')).toBeUndefined();

    await wrapper.setProps({ open: true });
    expect(shell(wrapper).attributes('open')).toBeDefined();

    await wrapper.setProps({ open: false });
    expect(shell(wrapper).attributes('open')).toBeUndefined();
  });

  it('calls showModal and close for prop-driven changes', async () => {
    const { showModal, close } = installDialogDoubles();
    const wrapper = mountDialog();

    await wrapper.setProps({ open: true });
    expect(showModal).toHaveBeenCalled();

    await wrapper.setProps({ open: false });
    expect(close).toHaveBeenCalled();
  });

  it('does not emit an extra close request when the prop closes the dialog', async () => {
    installDialogDoubles();
    const wrapper = mountDialog({ open: true });

    await wrapper.setProps({ open: false });

    expect(wrapper.emitted('close')).toBeUndefined();
  });

  it('renders the body and footer slots', () => {
    const wrapper = mountDialog({ open: true });

    expect(wrapper.get('[data-test="body"]').text()).toBe('Body');
    expect(wrapper.get('[data-test="footer"]').text()).toBe('Ok');
  });

  it.each([
    { signal: 'an escape keydown', event: 'keydown', options: { key: 'Escape' } },
    { signal: 'a cancel event', event: 'cancel', options: undefined },
    { signal: 'a backdrop click', event: 'click', options: undefined },
    { signal: 'a native close', event: 'close', options: undefined },
  ])('asks the owner to close on $signal', async ({ event, options }) => {
    const wrapper = mountDialog({ open: true });

    await shell(wrapper).trigger(event, options);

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
