<script setup lang="ts">
import {
  AlertDialog,
  AlertDialogBackdrop,
  AlertDialogClose,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogTitle,
} from '@ui-sdk/vue/alert-dialog';
/**
 * A question that needs an answer, on the ui-sdk `AlertDialog`: `AlertDialogTitle`
 * names the dialog, focus starts on Cancel, an outside press leaves it open, and
 * Escape closes it and returns focus to whatever opened it.
 *
 * The two answers are `AlertDialogClose` parts, so each reports its own value and
 * the wrapper can tell a confirmation from a dismissal in one place — including
 * the Escape that has no return value.
 */
const props = defineProps<{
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

/** What closed it reported: the `value` of the answer that was pressed, if any. */
type CloseDetails = { returnValue?: string };

function onOpenChange(open: boolean, details: CloseDetails): void {
  if (open) {
    return;
  }

  if (details.returnValue === 'confirm') {
    emit('confirm');
    return;
  }

  emit('cancel');
}
</script>

<template>
  <AlertDialog
    :open="props.open"
    @open-change="onOpenChange"
  >
    <AlertDialogBackdrop class="fixed inset-0 z-50 bg-overlay" />

    <AlertDialogContent
      class="fixed inset-0 z-50 m-auto flex h-fit max-h-[calc(100dvh-2rem)] w-[calc(100vw-2rem)] flex-col overflow-hidden rounded-2xl bg-surface-raised p-0 text-ink shadow-2xl outline-none sm:max-w-md"
      data-test="confirm-dialog"
    >
      <div class="p-6">
        <AlertDialogTitle class="text-lg font-semibold">
          {{ title }}
        </AlertDialogTitle>
        <AlertDialogDescription class="mt-2 text-sm text-ink-muted">
          {{ body }}
        </AlertDialogDescription>
      </div>

      <footer class="shrink-0 px-6 pb-6">
        <div class="flex justify-end gap-3">
          <AlertDialogClose
            class="rounded-lg border border-line-strong px-4 py-2 text-sm font-medium text-ink-strong hover:bg-surface-sunken"
            data-test="confirm-dialog-cancel"
          >
            {{ cancelLabel }}
          </AlertDialogClose>
          <AlertDialogClose
            class="rounded-lg bg-danger px-4 py-2 text-sm font-medium text-on-danger hover:bg-danger-strong"
            value="confirm"
            data-test="confirm-dialog-confirm"
          >
            {{ confirmLabel }}
          </AlertDialogClose>
        </div>
      </footer>
    </AlertDialogContent>
  </AlertDialog>
</template>
