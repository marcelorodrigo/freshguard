<script setup lang="ts">
import { ref, watch } from 'vue';
import { useI18n } from 'vue-i18n';
import {
  QrcodeStream,
  type BarcodeFormat,
  type DetectedBarcode,
  type EmittedError,
} from 'vue-qrcode-reader';

import ModalDialog from './ModalDialog.vue';

const props = defineProps<{
  open: boolean;
}>();

const emit = defineEmits<{
  detected: [code: string];
  close: [];
}>();

const { t } = useI18n();

type ErrorKey =
  | 'barcode.permissionDenied'
  | 'barcode.cameraUnavailable'
  | 'barcode.unsupported'
  | 'barcode.insecureContext';

/** MediaTrackCapabilities has no standard torch field yet. */
type CameraCapabilities = Partial<MediaTrackCapabilities> & { torch?: boolean };

// The library defaults to QR codes only; packaged goods use these formats.
const barcodeFormats: BarcodeFormat[] = ['ean_13', 'ean_8', 'upc_a', 'upc_e', 'code_128'];

const errorKey = ref<ErrorKey | ''>('');
const handled = ref(false);
const torchOn = ref(false);
const torchAvailable = ref(false);

function reset(): void {
  errorKey.value = '';
  handled.value = false;
  torchOn.value = false;
  torchAvailable.value = false;
}

function close(): void {
  emit('close');
}

function onDetect(detectedCodes: DetectedBarcode[]): void {
  if (handled.value) {
    return;
  }

  const code = detectedCodes.find((detected) => detected.rawValue.trim() !== '')?.rawValue.trim();
  if (code === undefined) {
    return;
  }

  handled.value = true;
  emit('detected', code);
  close();
}

function onError(error: EmittedError): void {
  switch (error.name) {
    case 'NotAllowedError':
    case 'SecurityError':
      errorKey.value = 'barcode.permissionDenied';
      break;
    case 'InsecureContextError':
      errorKey.value = 'barcode.insecureContext';
      break;
    case 'NotSupportedError':
    case 'StreamApiNotSupportedError':
      errorKey.value = 'barcode.unsupported';
      break;
    default:
      errorKey.value = 'barcode.cameraUnavailable';
  }
}

function onCameraOn(capabilities: CameraCapabilities): void {
  torchAvailable.value = capabilities.torch === true;
}

function retryCamera(): void {
  errorKey.value = '';
}

watch(() => props.open, (open) => {
  if (open) {
    reset();
  }
});
</script>

<template>
  <ModalDialog
    :open="open"
    :transition="true"
    closable
    class="max-w-[30rem]"
    data-test="barcode-scanner"
    aria-labelledby="barcode-scanner-title"
    @close="close"
  >
    <div class="p-5">
      <div class="pe-10">
        <h2
          id="barcode-scanner-title"
          class="text-lg font-semibold"
        >
          {{ t('barcode.scannerTitle') }}
        </h2>
        <p class="mt-1 text-sm text-ink-muted">
          {{ t('barcode.scannerHelp') }}
        </p>
      </div>

      <p
        v-if="errorKey"
        class="mt-4 rounded-lg bg-warn-surface px-4 py-3 text-sm text-warn-ink"
        role="alert"
        data-test="barcode-scanner-error"
      >
        {{ t(errorKey) }}
      </p>

      <div
        v-else
        class="relative mt-4 aspect-square overflow-hidden rounded-xl bg-surface-inverse"
      >
        <QrcodeStream
          v-if="open"
          :formats="barcodeFormats"
          :torch="torchOn"
          class="h-full w-full object-cover"
          data-test="barcode-camera"
          @detect="onDetect"
          @error="onError"
          @camera-on="onCameraOn"
        />
        <div
          class="pointer-events-none absolute inset-x-6 top-1/2 border-y-2 border-accent-highlight/80"
          aria-hidden="true"
        />
      </div>

      <div class="mt-4 flex flex-wrap items-center justify-between gap-3">
        <button
          v-if="torchAvailable"
          type="button"
          class="rounded-lg border border-line-strong px-3 py-2 text-sm font-medium text-ink-strong hover:bg-surface-sunken"
          data-test="barcode-torch"
          @click="torchOn = !torchOn"
        >
          {{ torchOn ? t('barcode.torchOff') : t('barcode.torchOn') }}
        </button>
        <button
          v-if="errorKey"
          type="button"
          class="rounded-lg border border-line-strong px-3 py-2 text-sm font-medium text-ink-strong hover:bg-surface-sunken"
          data-test="barcode-camera-retry"
          @click="retryCamera"
        >
          {{ t('common.retry') }}
        </button>
        <button
          type="button"
          class="ml-auto rounded-lg bg-surface-inverse px-4 py-2 text-sm font-semibold text-on-accent hover:bg-surface-inverse-hover"
          data-test="barcode-scanner-done"
          @click="close"
        >
          {{ t('common.close') }}
        </button>
      </div>
    </div>
  </ModalDialog>
</template>
