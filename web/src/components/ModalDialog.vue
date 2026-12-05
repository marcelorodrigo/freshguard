<script setup lang="ts">
import { Dialog, DialogBackdrop, DialogContent } from '@ui-sdk/vue/dialog';
import { useI18n } from 'vue-i18n';

/**
 * Shell around the ui-sdk `Dialog`: the top layer, the inert background, the
 * focus trap, Escape, the outside press and the return of focus all come from
 * `@ui-sdk/vue/dialog`.
 *
 * The body is the only scrolling region, so a tall form keeps its footer — the
 * save and cancel row — reachable on a phone. `web.css` is never imported, so
 * the placement the popover loses when preflight resets its UA margin is
 * declared here, once, for every dialog in the app.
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
function requestClose(open: boolean): void {
  if (!open && props.open) {
    emit('close');
  }
}
</script>

<template>
  <Dialog
    :open="open"
    @open-change="requestClose"
  >
    <DialogBackdrop
      :class="[
        'fixed inset-0 z-50 bg-overlay',
        transition
          ? 'motion-safe:transition-opacity motion-safe:duration-200 motion-safe:data-starting-style:opacity-0 motion-safe:data-ending-style:opacity-0'
          : '',
      ]"
    />

    <DialogContent
      v-bind="$attrs"
      :class="[
        'fixed inset-0 z-50 m-auto flex h-fit max-h-[calc(100dvh-2rem)] w-[calc(100vw-2rem)] flex-col overflow-hidden rounded-2xl bg-surface-raised p-0 text-ink shadow-2xl outline-none',
        transition
          ? 'motion-safe:transition-[opacity,scale] motion-safe:duration-200 motion-safe:ease-out motion-safe:data-starting-style:scale-95 motion-safe:data-starting-style:opacity-0 motion-safe:data-ending-style:scale-95 motion-safe:data-ending-style:opacity-0'
          : '',
      ]"
    >
      <button
        v-if="closable"
        type="button"
        class="absolute end-4 top-4 rounded p-1 text-ink-subtle hover:bg-surface-muted hover:text-ink-strong"
        :aria-label="t('common.close')"
        data-test="modal-close"
        @click="emit('close')"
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
