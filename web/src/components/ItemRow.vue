<script setup lang="ts">
import { computed } from 'vue';
import { useI18n } from 'vue-i18n';
import { RouterLink } from 'vue-router';

import type { Item } from '../api';
import { expiryMarkClass, expiryMarkTone, type ExpiryMark } from '../expiryMark';
import { formatDate } from '../format';
import { useToday } from '../clock';
import { addDays, DIGEST_DAYS } from '../notifications';
import DataTableCell from './DataTableCell.vue';
import SelectionCell from './SelectionCell.vue';

/**
 * One Item as a table row (ADR 0009): name and its tag count, quantity, first
 * batch expiry with its state mark, batch count and its own Delete, at every
 * width. From `lg` the `<th scope="col">` headers carry the column names;
 * below it the row is a compact card and each labelled value carries its name
 * inline.
 */
const props = defineProps<{
  item: Item;
  selecting: boolean;
  selected: boolean;
}>();

/** The empty `::after` token in the template is the mobile flex line break
 * between the name/actions line and the metadata line. */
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
    class="max-lg:flex max-lg:flex-wrap max-lg:items-center max-lg:gap-x-3 max-lg:gap-y-0 max-lg:px-3 max-lg:py-2 max-lg:after:order-3 max-lg:after:h-0 max-lg:after:basis-full max-lg:after:content-[''] lg:min-h-[58px]"
    data-test="item-row"
  >
    <SelectionCell
      v-if="selecting"
      layout="inline"
      :label="t('items.selectItem', { name: item.name })"
      :checked="selected"
      @toggle="emit('toggle', item.id)"
    />

    <DataTableCell
      variant="primary"
      layout="inline"
    >
      <div class="flex min-w-0 items-center gap-x-2 lg:block">
        <RouterLink
          :to="{ name: 'item-edit', params: { id: item.id } }"
          class="inline-flex min-h-11 min-w-0 items-center wrap-anywhere font-medium text-accent hover:underline lg:break-words"
          data-test="item-open"
        >
          {{ item.name }}
        </RouterLink>

        <span
          v-if="item.tags.length > 0"
          class="shrink-0 text-small text-ink-muted lg:mt-0.5 lg:block"
          data-test="item-tags"
        >{{ t('items.tagCount', item.tags.length) }}</span>
      </div>
    </DataTableCell>

    <DataTableCell
      :label="t('common.quantity')"
      layout="inline"
      class="max-lg:order-4 max-lg:mt-1"
    >
      <span
        class="text-sm text-ink-strong tabular-nums max-lg:text-small"
        data-test="item-quantity"
      >{{ item.quantity }}</span>
    </DataTableCell>

    <DataTableCell
      :label="t('items.firstExpiry')"
      layout="inline"
      class="max-lg:order-5 max-lg:mt-1"
    >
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
          class="text-sm text-ink-muted max-lg:text-small"
          data-test="item-expiry"
        >{{ expiryDate }}</time>
      </span>
    </DataTableCell>

    <DataTableCell
      :label="t('items.batchesLabel')"
      layout="inline"
      class="max-lg:order-6 max-lg:mt-1"
    >
      <span
        class="text-sm text-ink-muted tabular-nums max-lg:text-small"
        data-test="item-batches"
      >{{ item.batch_count }}</span>
    </DataTableCell>

    <DataTableCell
      variant="actions"
      layout="inline"
      class="lg:text-right"
    >
      <button
        type="button"
        class="inline-flex min-h-11 min-w-11 items-center justify-center rounded-control px-2 text-sm font-medium text-danger-strong hover:bg-danger-surface"
        :aria-label="t('items.deleteItemLabel', { name: item.name })"
        data-test="item-delete"
        @click="emit('delete', item)"
      >
        {{ t('common.delete') }}
      </button>
    </DataTableCell>
  </tr>
</template>
