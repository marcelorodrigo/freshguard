import { flushPromises, mount, type VueWrapper } from '@vue/test-utils';
import { describe, expect, it } from 'vitest';

import { AlertDialog } from '@ui-sdk/vue/alert-dialog';

import ConfirmDialog from './ConfirmDialog.vue';

const labels = {
  title: 'Delete the fridge?',
  body: 'It holds three batches.',
  confirmLabel: 'Delete',
  cancelLabel: 'Cancel',
};

function mountConfirm(open = true): VueWrapper {
  return mount(ConfirmDialog, { props: { open, ...labels } });
}

describe('ConfirmDialog', () => {
  it('names the dialog with its question and explains it', () => {
    const wrapper = mountConfirm();
    const panel = wrapper.get('[data-test="confirm-dialog"]');
    const title = panel.get('[data-slot="alert-dialog-title"]');

    expect(title.text()).toBe(labels.title);
    expect(panel.get('[data-slot="alert-dialog-description"]').text()).toBe(labels.body);
    expect(panel.attributes('aria-labelledby')).toBe(title.attributes('id'));
  });

  it('confirms from the destructive answer and cancels from the other', async () => {
    const wrapper = mountConfirm();

    await wrapper.get('[data-test="confirm-dialog-confirm"]').trigger('click');
    expect(wrapper.emitted('confirm')).toHaveLength(1);
    expect(wrapper.emitted('cancel')).toBeUndefined();

    await wrapper.get('[data-test="confirm-dialog-cancel"]').trigger('click');
    expect(wrapper.emitted('cancel')).toHaveLength(1);
    expect(wrapper.emitted('confirm')).toHaveLength(1);
  });

  it('starts focus on Cancel, the least destructive answer', async () => {
    const wrapper = mount(ConfirmDialog, {
      props: { open: true, ...labels },
      attachTo: document.body,
    });
    await flushPromises();

    expect(document.activeElement?.getAttribute('data-test')).toBe('confirm-dialog-cancel');

    wrapper.unmount();
  });

  it('renders nothing until it is asked a question', () => {
    expect(mountConfirm(false).find('[data-test="confirm-dialog"]').exists()).toBe(false);
  });

  it.each([
    ['a dismissal with no answer', undefined, 'cancel'],
    ['the agreeing answer', 'confirm', 'confirm'],
  ])('reads %s as the %s event', async (_name, returnValue, event) => {
    const wrapper = mountConfirm();

    wrapper.findComponent(AlertDialog).vm.$emit('openChange', false, {
      reason: 'escape-key',
      returnValue,
    });
    await wrapper.vm.$nextTick();

    expect(wrapper.emitted(event)).toHaveLength(1);
    expect(wrapper.emitted(event === 'cancel' ? 'confirm' : 'cancel')).toBeUndefined();
  });
});
