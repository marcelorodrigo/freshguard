import { flushPromises, mount, type VueWrapper } from '@vue/test-utils';
import { describe, expect, it, vi } from 'vitest';
import { createI18n } from 'vue-i18n';

import { Dialog } from '@ui-sdk/vue/dialog';

import BarcodeScanner from './BarcodeScanner.vue';
import { en } from '../locales/en';

vi.mock('vue-qrcode-reader', () => ({
  QrcodeStream: {
    name: 'QrcodeStream',
    props: {
      formats: { type: Array, default: () => [] },
      torch: { type: Boolean, default: false },
    },
    emits: ['detect', 'error', 'camera-on'],
    template: '<div data-test="barcode-camera" />',
  },
}));

function mountScanner(open = true): VueWrapper {
  const i18n = createI18n({ legacy: false, locale: 'en', messages: { en } });

  return mount(BarcodeScanner, {
    props: { open },
    global: { plugins: [i18n] },
  });
}

function camera(wrapper: VueWrapper) {
  return wrapper.findComponent({ name: 'QrcodeStream' });
}

describe('BarcodeScanner', () => {
  it('starts the camera only while open', async () => {
    const wrapper = mountScanner(false);
    expect(wrapper.find('[data-test="barcode-camera"]').exists()).toBe(false);

    await wrapper.setProps({ open: true });
    await flushPromises();

    expect(wrapper.find('[data-test="barcode-camera"]').exists()).toBe(true);
    expect(camera(wrapper).props('formats')).toEqual([
      'ean_13',
      'ean_8',
      'upc_a',
      'upc_e',
      'code_128',
    ]);
  });

  it('emits the first detected code and closes', async () => {
    const wrapper = mountScanner();
    await flushPromises();

    camera(wrapper).vm.$emit('detect', [
      { rawValue: ' ' },
      { rawValue: ' 3017620422003 ' },
    ]);
    camera(wrapper).vm.$emit('detect', [{ rawValue: '9999999999999' }]);

    expect(wrapper.emitted('detected')).toEqual([['3017620422003']]);
    expect(wrapper.emitted('close')).toHaveLength(1);
  });

  it('explains a denied camera and offers a retry', async () => {
    const wrapper = mountScanner();
    await flushPromises();

    const denied = new Error('denied');
    denied.name = 'NotAllowedError';
    camera(wrapper).vm.$emit('error', denied);
    await flushPromises();

    const alert = wrapper.find('[data-test="barcode-scanner-error"]');
    expect(alert.text()).toContain(en.barcode.permissionDenied);
    expect(wrapper.find('[data-test="barcode-camera"]').exists()).toBe(false);

    await wrapper.find('[data-test="barcode-camera-retry"]').trigger('click');
    await flushPromises();

    expect(wrapper.find('[data-test="barcode-camera"]').exists()).toBe(true);
  });

  it('maps an unsupported browser to its own message', async () => {
    const wrapper = mountScanner();
    await flushPromises();

    const unsupported = new Error('no stream api');
    unsupported.name = 'StreamApiNotSupportedError';
    camera(wrapper).vm.$emit('error', unsupported);
    await flushPromises();

    expect(wrapper.find('[data-test="barcode-scanner-error"]').text()).toContain(
      en.barcode.unsupported,
    );
  });

  it('shows a torch toggle when the camera reports one', async () => {
    const wrapper = mountScanner();
    await flushPromises();

    camera(wrapper).vm.$emit('camera-on', { torch: true });
    await flushPromises();

    const torch = wrapper.find('[data-test="barcode-torch"]');
    expect(torch.text()).toBe(en.barcode.torchOn);
    expect(camera(wrapper).props('torch')).toBe(false);

    await torch.trigger('click');

    expect(camera(wrapper).props('torch')).toBe(true);
    expect(wrapper.find('[data-test="barcode-torch"]').text()).toBe(en.barcode.torchOff);
  });

  it('closes from the dialog button', async () => {
    const wrapper = mountScanner();
    await flushPromises();

    await wrapper.find('[data-test="barcode-scanner-done"]').trigger('click');

    expect(wrapper.emitted('close')).toHaveLength(1);
  });

  it('closes when the dialog is dismissed', async () => {
    const wrapper = mountScanner();
    await flushPromises();

    wrapper.findComponent(Dialog).vm.$emit('openChange', false, { reason: 'escape-key' });
    await flushPromises();

    expect(wrapper.emitted('close')).toHaveLength(1);
  });
});
