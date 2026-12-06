<script setup lang="ts">
import { computed } from 'vue';
import { useI18n } from 'vue-i18n';
import { RouterLink } from 'vue-router';

import type { Item } from '../api';
import { formatDate } from '../format';
import { localDate } from '../notifications';

/**
 * One Item as ADR 0004's row: name and tags, quantity, first batch expiry with
 * its state mark, batch count and its own Delete, at every width. The wide
 * alignment is drawn, not tabular; every value keeps a visually-hidden label so
 * nothing depends on a column position.
 */
const props = defineProps<{
  item: Item;
  selecting: boolean;
  selected: boolean;
}>();

const emit = defineEmits<{
  toggle: [id: string];
  delete: [item: Item];
}>();

const { t } = useI18n();

/** The four attention states ADR 0002 marks, plus an item with no stock. */
type RowState = 'none' | 'expired' | 'today' | 'soon' | 'fresh';

const state = computed<RowState>(() => {
  const expiry = props.item.earliest_expiration;
  if (expiry === '' || props.item.batch_count === 0) {
    return 'none';
  }

  const today = localDate();
  if (expiry < today) {
    return 'expired';
  }
  if (expiry === today) {
    return 'today';
  }

  const limit = new Date(`${today}T00:00:00Z`);
  limit.setUTCDate(limit.getUTCDate() + 7);

  return expiry <= limit.toISOString().slice(0, 10) ? 'soon' : 'fresh';
});

const markClass = computed(() => {
  switch (state.value) {
    case 'expired':
      return 'bg-mark-expired';
    case 'today':
      return 'bg-mark-today';
    case 'soon':
      return 'border-[1.5px] border-mark-today';
    default:
      return 'bg-mark-fresh';
  }
});

const stateWord = computed(() => {
  switch (state.value) {
    case 'expired':
      return t('items.stateExpired');
    case 'today':
      return t('items.stateToday');
    case 'soon':
      return t('items.stateSoon');
    case 'fresh':
      return t('items.stateFresh');
    default:
      return t('items.noStock');
  }
});

const stateTone = computed(() => {
  if (state.value === 'expired') {
    return 'text-danger';
  }
  if (state.value === 'today' || state.value === 'soon') {
    return 'text-warn-muted';
  }

  return 'text-ink-subtle';
});

const expiryDate = computed(() =>
  state.value === 'none' ? '' : formatDate(props.item.earliest_expiration),
);
</script>

<template>
  <li
    class="flex flex-wrap items-start gap-x-4 gap-y-1 px-4 py-3 lg:grid lg:min-h-[58px] lg:grid-cols-[minmax(0,1fr)_4.5rem_11rem_5.5rem_auto] lg:items-center"
    data-test="item-row"
  >
    <div class="flex min-w-0 basis-full items-start gap-3 lg:basis-auto">
      <label
        v-if="selecting"
        class="flex min-h-11 min-w-11 shrink-0 items-center justify-center"
      >
        <input
          type="checkbox"
          class="size-5 rounded border-line-strong"
          :checked="selected"
          :aria-label="t('items.selectItem', { name: item.name })"
          @change="emit('toggle', item.id)"
        >
      </label>

      <div class="min-w-0">
        <RouterLink
          :to="{ name: 'item-edit', params: { id: item.id } }"
          class="inline-flex min-h-11 items-center font-medium text-accent hover:underline"
          data-test="item-open"
        >
          {{ item.name }}
        </RouterLink>

        <span
          v-if="item.tags.length > 0"
          class="flex flex-wrap gap-1 pb-1"
          data-test="item-tags"
        >
          <span
            v-for="tag in item.tags"
            :key="tag"
            class="rounded-full bg-accent-surface px-2 py-0.5 text-micro font-medium text-accent-ink-strong"
          >
            {{ tag }}
          </span>
        </span>
      </div>
    </div>

    <div class="flex items-center gap-1.5 tabular-nums">
      <span class="sr-only">{{ t('common.quantity') }}</span>
      <span
        class="text-sm text-ink-strong"
        data-test="item-quantity"
      >{{ item.quantity }}</span>
    </div>

    <div class="flex items-center gap-1.5">
      <span class="sr-only">{{ t('items.firstExpiry') }}</span>
      <span
        class="size-2.5 shrink-0 rounded-full"
        :class="markClass"
        aria-hidden="true"
      />
      <span
        class="text-micro font-semibold tracking-[var(--tracking-label)] uppercase"
        :class="stateTone"
        data-test="item-state"
      >{{ stateWord }}</span>
      <time
        v-if="expiryDate !== ''"
        :datetime="item.earliest_expiration"
        class="text-sm text-ink-muted"
        data-test="item-expiry"
      >{{ expiryDate }}</time>
    </div>

    <div class="flex items-center gap-1.5">
      <span class="sr-only">{{ t('items.batchesLabel') }}</span>
      <span
        class="text-sm text-ink-muted tabular-nums"
        data-test="item-batches"
      >{{ item.batch_count }}</span>
    </div>

    <div class="ml-auto lg:ml-0">
      <button
        type="button"
        class="inline-flex min-h-11 min-w-11 items-center justify-center rounded-control px-2 text-sm font-medium text-danger-strong hover:bg-danger-surface"
        :aria-label="t('items.deleteItemLabel', { name: item.name })"
        data-test="item-delete"
        @click="emit('delete', item)"
      >
        {{ t('common.delete') }}
      </button>
    </div>
  </li>
</template>
