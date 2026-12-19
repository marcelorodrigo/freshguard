<script setup lang="ts">
import { useI18n } from 'vue-i18n';
import { RouterLink } from 'vue-router';

import { formatDate } from '../format';
import type { TodayRow } from '../today';
import { useConsumeRow } from './consumeRow';

/**
 * One Batch inside its location panel on Today: the item name wraps freely,
 * the mark and status word, quantity, date and location sit under it, and
 * Consume 1 confirms in place without hiding the row's identity.
 */
const props = defineProps<{
  row: TodayRow;
  consuming: boolean;
}>();

const emit = defineEmits<{ consume: [row: TodayRow] }>();

const { t } = useI18n();

const {
  confirming,
  confirmButton,
  consumeButton,
  markClass,
  statusTone,
  statusWord,
  consumeLabel,
  confirmation,
  start,
  cancel,
  confirm,
  onKeydown,
} = useConsumeRow(
  () => props.row,
  (row) => emit('consume', row),
);
</script>

<template>
  <li
    class="flex items-start gap-x-3 py-3"
    data-test="today-row"
    @keydown="onKeydown"
  >
    <div class="min-w-0 flex-1">
      <div class="flex flex-wrap items-start gap-x-3 gap-y-1">
        <div class="min-w-0 flex-1 basis-48">
          <RouterLink
            :to="{ name: 'item-edit', params: { id: row.item.id } }"
            class="inline-flex min-h-11 max-w-full min-w-0 items-center break-words font-medium text-accent hover:underline"
            data-test="today-item"
          >
            {{ row.item.name }}
          </RouterLink>
          <p
            class="flex flex-wrap items-baseline justify-between gap-x-2 gap-y-1 text-small text-ink-muted"
          >
            <span class="flex flex-wrap items-baseline gap-x-2">
              <!-- The mark and its word travel together (ADR 0002). -->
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
              <span>{{ t('common.quantity') }} {{ row.quantity }}</span>
              <span class="sr-only">{{ row.location.name }}</span>
            </span>
            <time
              :datetime="row.expiresAt"
              :class="statusTone"
            >{{ formatDate(row.expiresAt) }}</time>
          </p>
        </div>

        <div
          v-if="confirming"
          class="flex shrink-0 flex-wrap items-center gap-1 self-center"
        >
          <button
            ref="confirmButton"
            type="button"
            class="min-h-11 rounded-control bg-danger px-3 py-1 text-sm font-semibold text-on-danger hover:bg-danger-strong disabled:opacity-60"
            :disabled="consuming"
            :aria-label="confirmation"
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
        <button
          v-else
          ref="consumeButton"
          type="button"
          class="min-h-11 shrink-0 self-center rounded-control border border-line-strong px-3 py-1 text-sm font-medium text-ink-strong hover:bg-surface-muted disabled:opacity-60"
          :disabled="consuming"
          :aria-label="consumeLabel"
          data-test="today-consume"
          @click="start"
        >
          {{ t('today.consumeOne') }}
        </button>
      </div>

      <p
        v-if="confirming"
        class="mt-1 text-sm text-ink-strong"
        data-test="consume-confirm-text"
      >
        {{ confirmation }}
      </p>
    </div>
  </li>
</template>
