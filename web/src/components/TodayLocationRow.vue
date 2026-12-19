<script setup lang="ts">
import { computed, nextTick, ref } from 'vue';
import { useI18n } from 'vue-i18n';
import { RouterLink } from 'vue-router';

import { expiryMarkClass, expiryMarkTone } from '../expiryMark';
import { formatDate } from '../format';
import type { TodayRow } from '../today';

/**
 * One Batch on Today, inside its location panel: the item name wraps freely,
 * the status word and quantity sit with the date under the name, and Consume 1
 * confirms in place (ADR 0005, decision 14).
 */
const props = defineProps<{
  row: TodayRow;
  consuming: boolean;
}>();

const emit = defineEmits<{ consume: [row: TodayRow] }>();

const { t } = useI18n();

const confirming = ref(false);
const confirmButton = ref<{ focus: () => void } | null>(null);

const markClass = computed(() => expiryMarkClass(props.row.kind));
const statusTone = computed(() => expiryMarkTone(props.row.kind));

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
    class="flex items-start gap-x-3 py-3"
    data-test="today-row"
    @keydown="onKeydown"
  >
    <span class="mt-1.5 inline-flex shrink-0 items-center">
      <span
        class="size-2.5 rounded-full"
        :class="markClass"
        aria-hidden="true"
      />
    </span>

    <div class="min-w-0 flex-1">
      <template v-if="confirming">
        <div class="flex flex-wrap items-center gap-2">
          <p
            class="min-w-0 flex-1 text-sm text-ink-strong"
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
        </div>
      </template>

      <div
        v-else
        class="flex flex-wrap items-start gap-x-3 gap-y-1"
      >
        <div class="min-w-0 flex-1 basis-48">
          <RouterLink
            :to="{ name: 'item-edit', params: { id: row.item.id } }"
            class="block break-words font-medium text-ink-strong hover:underline"
            data-test="today-item"
          >
            {{ row.item.name }}
          </RouterLink>
          <p
            class="mt-1 flex flex-wrap items-baseline justify-between gap-x-2 gap-y-1 text-small text-ink-muted"
          >
            <span class="flex flex-wrap items-baseline gap-x-2">
              <span
                class="text-xs font-semibold tracking-[var(--tracking-label)] uppercase"
                :class="statusTone"
                data-test="today-status"
              >{{ statusWord }}</span>
              <span>{{ t('common.quantity') }} {{ row.quantity }}</span>
            </span>
            <time
              :datetime="row.expiresAt"
              :class="statusTone"
            >{{ formatDate(row.expiresAt) }}</time>
          </p>
        </div>

        <div class="flex shrink-0 gap-1 self-center">
          <button
            type="button"
            class="min-h-11 rounded-control border border-line-strong px-3 py-1 text-sm font-medium text-ink-strong hover:bg-surface-muted disabled:opacity-60"
            :disabled="consuming"
            :aria-label="consumeLabel"
            data-test="today-consume"
            @click="start"
          >
            {{ t('today.consumeOne') }}
          </button>
        </div>
      </div>
    </div>
  </li>
</template>
