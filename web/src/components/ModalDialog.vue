<script setup lang="ts">
import { Dialog, DialogBackdrop, DialogContent } from '@ui-sdk/vue/dialog';
import { X } from '@lucide/vue';
import { useI18n } from 'vue-i18n';

import {
  dialogBackdrop,
  dialogBackdropMotion,
  dialogPanel,
  dialogPanelMotion,
} from './dialogChrome';

/**
 * Shell around the ui-sdk `Dialog`: the top layer, the inert background, the
 * focus trap, Escape, the outside press and the return of focus all come from
 * `@ui-sdk/vue/dialog`.
 *
 * The body is the only scrolling region, so a tall form keeps its footer — the
 * save and cancel row — reachable on a phone. The shell it paints, including
 * the placement a popover loses once preflight resets its UA margin, is in
 * `dialogChrome.ts`, which `ConfirmDialog` shares.
 */
defineOptions({ inheritAttrs: false });

const props = withDefaults(
  defineProps<{
    open: boolean;
    closable?: boolean;
    transition?: boolean;
  }>(),
  { closable: false, transition: false },
);

const emit = defineEmits<{
  close: [];
}>();

const { t } = useI18n();

/**
 * The element mirrors the `open` prop: a dismissal asks the owner to close, so
 * a form can refuse while it is saving. The prop is what actually closes it.
 */
function onOpenChange(next: boolean): void {
  if (!next && props.open) {
    emit('close');
  }
}
</script>

<template>
  <Dialog
    :open="open"
    @open-change="onOpenChange"
  >
    <DialogBackdrop :class="[dialogBackdrop, transition ? dialogBackdropMotion : '']" />

    <DialogContent
      v-bind="$attrs"
      :class="[dialogPanel, transition ? dialogPanelMotion : '']"
    >
      <button
        v-if="closable"
        type="button"
        class="absolute end-4 top-4 rounded p-1 text-ink-subtle hover:bg-surface-muted hover:text-ink-strong"
        :aria-label="t('common.close')"
        data-test="modal-close"
        @click="emit('close')"
      >
        <X
          class="size-5"
          aria-hidden="true"
        />
      </button>

      <div class="min-h-0 flex-1 overflow-y-auto overscroll-contain">
        <slot />
      </div>

      <footer
        v-if="$slots.footer"
        class="shrink-0 px-6 pb-6"
      >
        <slot name="footer" />
      </footer>
    </DialogContent>
  </Dialog>
</template>
