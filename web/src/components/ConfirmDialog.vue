<script setup lang="ts">
import ModalDialog from './ModalDialog.vue';

defineProps<{
  open: boolean;
  title: string;
  body: string;
  confirmLabel: string;
  cancelLabel: string;
}>();

const emit = defineEmits<{
  confirm: [];
  cancel: [];
}>();
</script>

<template>
  <ModalDialog
    :open="open"
    :transition="true"
    class="max-w-md"
    data-test="confirm-dialog"
    @close="emit('cancel')"
  >
    <div class="p-6">
      <h2 class="text-lg font-semibold">
        {{ title }}
      </h2>
      <p class="mt-2 text-sm text-ink-muted">
        {{ body }}
      </p>
    </div>

    <template #footer>
      <div class="flex justify-end gap-3">
        <button
          type="button"
          class="rounded-lg border border-line-strong px-4 py-2 text-sm font-medium text-ink-strong hover:bg-surface-sunken"
          data-test="confirm-dialog-cancel"
          @click="emit('cancel')"
        >
          {{ cancelLabel }}
        </button>
        <button
          type="button"
          class="rounded-lg bg-danger px-4 py-2 text-sm font-medium text-on-danger hover:bg-danger-strong"
          data-test="confirm-dialog-confirm"
          @click="emit('confirm')"
        >
          {{ confirmLabel }}
        </button>
      </div>
    </template>
  </ModalDialog>
</template>
