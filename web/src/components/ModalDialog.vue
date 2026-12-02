<script setup lang="ts">
import { onMounted, ref, watch } from 'vue';
import { useI18n } from 'vue-i18n';

/**
 * Shell around a native modal <dialog>: the top layer, the backdrop, the inert
 * background, Escape and the focus trap all come from `showModal()`.
 *
 * The body is the only scrolling region, so a tall form keeps its footer — the
 * save and cancel row — reachable on a phone.
 */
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

const dialog = ref<HTMLDialogElement | null>(null);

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

/**
 * The element only mirrors the `open` prop: a native close asks the owner to
 * close, so a form can refuse while it is saving. Closing from the prop also
 * fires a native `close`, which this guard drops.
 */
function requestClose(): void {
  if (props.open) {
    emit('close');
  }
}

onMounted(() => {
  sync(props.open);
});

watch(() => props.open, sync);
</script>

<template>
  <dialog
    ref="dialog"
    :class="[
      'open:flex max-h-[calc(100dvh-2rem)] w-[calc(100vw-2rem)] flex-col overflow-hidden rounded-2xl bg-surface-raised p-0 text-ink shadow-2xl backdrop:bg-overlay',
      transition
        ? 'scale-95 opacity-0 transition-[opacity,scale,display,overlay] transition-discrete duration-200 ease-out open:scale-100 open:opacity-100 starting:open:scale-95 starting:open:opacity-0 backdrop:opacity-0 backdrop:transition-opacity open:backdrop:opacity-100 starting:open:backdrop:opacity-0'
        : '',
    ]"
    @close="requestClose"
    @cancel.prevent="requestClose"
    @keydown.esc.prevent="requestClose"
    @click.self="requestClose"
  >
    <button
      v-if="closable"
      type="button"
      class="absolute end-4 top-4 rounded p-1 text-ink-subtle hover:bg-surface-muted hover:text-ink-strong"
      :aria-label="t('common.close')"
      data-test="modal-close"
      @click="requestClose"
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

    <div class="min-h-0 flex-1 overflow-y-auto">
      <slot />
    </div>

    <footer
      v-if="$slots.footer"
      class="shrink-0 px-6 pb-6"
    >
      <slot name="footer" />
    </footer>
  </dialog>
</template>
