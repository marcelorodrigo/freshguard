<script setup lang="ts">
import { computed, nextTick, ref } from 'vue';
import { useI18n } from 'vue-i18n';
import { RouterLink } from 'vue-router';

import { expiryMarkClass, expiryMarkTone, type ExpiryMark } from '../expiryMark';
import { formatDate } from '../format';
import type { TodayRow } from '../today';

/**
 * One Batch as Today and Quick Consume both draw it: item, location, expiry
 * with its ADR 0002 mark, quantity, and **Consume 1**. Confirming happens in
 * the row (ADR 0005, decision 14): no overlay, two stops, Escape cancels.
 */
const props = defineProps<{
  row: TodayRow;
  consuming: boolean;
}>();

const emit = defineEmits<{ consume: [row: TodayRow] }>();

const { t } = useI18n();

const confirming = ref(false);
const confirmButton = ref<{ focus: () => void } | null>(null);

const mark = computed<ExpiryMark>(() => {
  switch (props.row.kind) {
    case 'expired':
      return 'expired';
    case 'today':
      return 'today';
    default:
      return 'soon';
  }
});

const markClass = computed(() => expiryMarkClass(mark.value));
const statusTone = computed(() => expiryMarkTone(mark.value));

const statusWord = computed(() => {
  if (props.row.kind === 'expired') {
    return t('today.statusExpired');
  }
  return props.row.kind === 'today' ? t('today.statusToday') : t('today.statusSoon');
});

/** The target identity is complete before activation: item, location, quantity, date. */
const consumeLabel = computed(() =>
  t('today.consumeLabel', {
    item: props.row.item.name,
    location: props.row.location.name,
    quantity: props.row.quantity,
    date: formatDate(props.row.expiresAt),
  }),
);

const confirmation = computed(() =>
  t('today.confirmConsume', {
    item: props.row.item.name,
    location: props.row.location.name,
    date: formatDate(props.row.expiresAt),
    quantity: props.row.quantity,
  }),
);

async function start(): Promise<void> {
  confirming.value = true;
  await nextTick();
  confirmButton.value?.focus();
}

function cancel(): void {
  confirming.value = false;
}

function confirm(): void {
  confirming.value = false;
  emit('consume', props.row);
}

function onKeydown(event: KeyboardEvent): void {
  if (event.key === 'Escape' && confirming.value) {
    event.preventDefault();
    cancel();
  }
}
</script>

<template>
  <li
    class="flex min-h-14 flex-wrap items-center gap-x-3 gap-y-1 px-4 py-3"
    data-test="today-row"
    @keydown="onKeydown"
  >
    <template v-if="confirming">
      <p
        class="basis-full text-sm text-ink-strong"
        data-test="consume-confirm-text"
      >
        {{ confirmation }}
      </p>
      <button
        ref="confirmButton"
        type="button"
        class="min-h-11 rounded-control bg-danger px-3 py-1 text-sm font-semibold text-on-danger hover:bg-danger-strong disabled:opacity-60"
        :disabled="consuming"
        data-test="consume-confirm"
        @click="confirm"
      >
        {{ t('quickConsume.consume') }}
      </button>
      <button
        type="button"
        class="min-h-11 rounded-control border border-line-strong px-3 py-1 text-sm font-medium text-ink-strong hover:bg-surface-muted"
        data-test="consume-cancel"
        @click="cancel"
      >
        {{ t('common.cancel') }}
      </button>
    </template>

    <template v-else>
      <RouterLink
        :to="{ name: 'item-edit', params: { id: row.item.id } }"
        class="min-h-11 content-center font-medium text-accent hover:underline"
        data-test="today-item"
      >
        {{ row.item.name }}
      </RouterLink>
      <span class="text-sm text-ink-muted">{{ row.location.name }}</span>
      <span class="text-sm text-ink-muted">{{ t('common.quantity') }} {{ row.quantity }}</span>
      <!-- The mark and its word are one control, never colour on its own (ADR 0002). -->
      <span class="inline-flex items-center gap-1.5">
        <span
          class="size-2.5 shrink-0 rounded-full"
          :class="markClass"
          aria-hidden="true"
        />
        <span
          class="text-xs font-semibold tracking-[var(--tracking-label)] uppercase"
          :class="statusTone"
          data-test="today-status"
        >{{ statusWord }}</span>
      </span>
      <time
        :datetime="row.expiresAt"
        class="text-sm text-ink-muted"
      >{{ formatDate(row.expiresAt) }}</time>
      <button
        type="button"
        class="ml-auto min-h-11 rounded-control border border-line-strong px-3 py-1 text-sm font-medium text-ink-strong hover:bg-surface-muted disabled:opacity-60"
        :disabled="consuming"
        :aria-label="consumeLabel"
        data-test="today-consume"
        @click="start"
      >
        {{ t('today.consumeOne') }}
      </button>
    </template>
  </li>
</template>
