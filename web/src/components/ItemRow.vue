<script setup lang="ts">
import { computed } from 'vue';
import { useI18n } from 'vue-i18n';
import { RouterLink } from 'vue-router';

import type { Item } from '../api';
import { expiryMarkClass, expiryMarkTone, type ExpiryMark } from '../expiryMark';
import { formatDate } from '../format';
import { useToday } from '../clock';
import { addDays, DIGEST_DAYS } from '../notifications';

/**
 * One Item as a table row (ADR 0009): name and tags, quantity, first batch
 * expiry with its state mark, batch count and its own Delete, at every width.
 * The `<th scope="col">` headers carry the column names on wide screens; below
 * `lg` the row is a block card and each value cell shows its label inline.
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

/** Recomputed at midnight, so a row open across it does not keep yesterday. */
const today = useToday();

const state = computed<ExpiryMark>(() => {
  const expiry = props.item.earliest_expiration;
  if (expiry === '' || props.item.batch_count === 0) {
    return 'none';
  }

  if (expiry < today.value) {
    return 'expired';
  }
  if (expiry === today.value) {
    return 'today';
  }

  return expiry <= addDays(today.value, DIGEST_DAYS - 1) ? 'soon' : 'fresh';
});

const markClass = computed(() => expiryMarkClass(state.value));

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

const stateTone = computed(() => expiryMarkTone(state.value));

const expiryDate = computed(() =>
  state.value === 'none' ? '' : formatDate(props.item.earliest_expiration),
);
</script>

<template>
  <tr
    class="max-lg:flex max-lg:flex-wrap max-lg:items-start max-lg:gap-x-4 max-lg:gap-y-1 max-lg:px-4 max-lg:py-3 lg:min-h-[58px]"
    data-test="item-row"
  >
    <td
      v-if="selecting"
      class="px-4 py-3 max-lg:block lg:table-cell"
    >
      <label class="flex min-h-11 min-w-11 items-center justify-center">
        <input
          type="checkbox"
          class="size-5 rounded border-line-strong"
          :checked="selected"
          :aria-label="t('items.selectItem', { name: item.name })"
          @change="emit('toggle', item.id)"
        >
      </label>
    </td>

    <td class="px-4 py-3 max-lg:w-full lg:table-cell">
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
    </td>

    <td class="px-4 py-3 max-lg:block lg:table-cell">
      <span class="mr-1.5 text-micro font-semibold tracking-[var(--tracking-label)] text-ink-muted uppercase lg:hidden">
        {{ t('common.quantity') }}
      </span>
      <span
        class="text-sm text-ink-strong tabular-nums"
        data-test="item-quantity"
      >{{ item.quantity }}</span>
    </td>

    <td class="px-4 py-3 max-lg:block lg:table-cell">
      <span class="mr-1.5 text-micro font-semibold tracking-[var(--tracking-label)] text-ink-muted uppercase lg:hidden">
        {{ t('items.firstExpiry') }}
      </span>
      <span class="inline-flex items-center gap-1.5">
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
      </span>
    </td>

    <td class="px-4 py-3 max-lg:block lg:table-cell">
      <span class="mr-1.5 text-micro font-semibold tracking-[var(--tracking-label)] text-ink-muted uppercase lg:hidden">
        {{ t('items.batchesLabel') }}
      </span>
      <span
        class="text-sm text-ink-muted tabular-nums"
        data-test="item-batches"
      >{{ item.batch_count }}</span>
    </td>

    <td class="px-4 py-3 max-lg:ml-auto max-lg:block lg:table-cell lg:text-right">
      <button
        type="button"
        class="inline-flex min-h-11 min-w-11 items-center justify-center rounded-control px-2 text-sm font-medium text-danger-strong hover:bg-danger-surface"
        :aria-label="t('items.deleteItemLabel', { name: item.name })"
        data-test="item-delete"
        @click="emit('delete', item)"
      >
        {{ t('common.delete') }}
      </button>
    </td>
  </tr>
</template>
