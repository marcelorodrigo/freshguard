<script setup lang="ts">
import { onMounted, ref, watch } from 'vue';
import { useI18n } from 'vue-i18n';
import {
  QrcodeStream,
  type BarcodeFormat,
  type DetectedBarcode,
  type EmittedError,
} from 'vue-qrcode-reader';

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

const dialog = ref<HTMLDialogElement | null>(null);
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

function sync(open: boolean): void {
  const element = dialog.value;
  if (element === null) {
    return;
  }

  if (open) {
    if (!element.open && typeof element.showModal === 'function') {
      element.showModal();
    } else if (!element.open) {
      element.setAttribute('open', '');
    }
    return;
  }

  if (element.open && typeof element.close === 'function') {
    element.close();
  } else {
    element.removeAttribute('open');
  }
}

function close(): void {
  emit('close');
}

function handleNativeClose(): void {
  if (props.open) {
    close();
  }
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

onMounted(() => {
  sync(props.open);
});

watch(() => props.open, (open) => {
  if (open) {
    reset();
  }
  sync(open);
});
</script>

<template>
  <dialog
    ref="dialog"
    class="w-[min(30rem,calc(100vw-2rem))] rounded-2xl p-0 text-slate-900 shadow-2xl backdrop:bg-slate-900/40"
    data-test="barcode-scanner"
    aria-labelledby="barcode-scanner-title"
    @close="handleNativeClose"
    @cancel.prevent="close"
    @click.self="close"
    @keydown.esc.prevent="close"
  >
    <div class="p-5">
      <div class="flex items-start justify-between gap-3">
        <div>
          <h2
            id="barcode-scanner-title"
            class="text-lg font-semibold"
          >
            {{ t('barcode.scannerTitle') }}
          </h2>
          <p class="mt-1 text-sm text-slate-600">
            {{ t('barcode.scannerHelp') }}
          </p>
        </div>
        <button
          type="button"
          class="rounded p-1 text-slate-500 hover:bg-slate-100 hover:text-slate-700"
          :aria-label="t('common.close')"
          data-test="barcode-scanner-close"
          @click="close"
        >
          <svg
            class="size-5"
            viewBox="0 0 20 20"
            fill="currentColor"
            aria-hidden="true"
          >
            <path
              d="M6.28 5.22a.75.75 0 0 0-1.06 1.06L8.94 10l-3.72 3.72a.75.75 0 1 0 1.06 1.06L10 11.06l3.72 3.72a.75.75 0 1 0 1.06-1.06L11.06 10l3.72-3.72a.75.75 0 0 0-1.06-1.06L10 8.94 6.28 5.22Z"
            />
          </svg>
        </button>
      </div>

      <p
        v-if="errorKey"
        class="mt-4 rounded-lg bg-amber-50 px-4 py-3 text-sm text-amber-900"
        role="alert"
        data-test="barcode-scanner-error"
      >
        {{ t(errorKey) }}
      </p>

      <div
        v-else
        class="relative mt-4 aspect-square overflow-hidden rounded-xl bg-slate-900"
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
          class="pointer-events-none absolute inset-x-6 top-1/2 border-y-2 border-emerald-400/80"
          aria-hidden="true"
        />
      </div>

      <div class="mt-4 flex flex-wrap items-center justify-between gap-3">
        <button
          v-if="torchAvailable"
          type="button"
          class="rounded-lg border border-slate-300 px-3 py-2 text-sm font-medium text-slate-700 hover:bg-slate-50"
          data-test="barcode-torch"
          @click="torchOn = !torchOn"
        >
          {{ torchOn ? t('barcode.torchOff') : t('barcode.torchOn') }}
        </button>
        <button
          v-if="errorKey"
          type="button"
          class="rounded-lg border border-slate-300 px-3 py-2 text-sm font-medium text-slate-700 hover:bg-slate-50"
          data-test="barcode-camera-retry"
          @click="retryCamera"
        >
          {{ t('common.retry') }}
        </button>
        <button
          type="button"
          class="ml-auto rounded-lg bg-slate-900 px-4 py-2 text-sm font-semibold text-white hover:bg-slate-800"
          data-test="barcode-scanner-done"
          @click="close"
        >
          {{ t('common.close') }}
        </button>
      </div>
    </div>
  </dialog>
</template>
