<script setup lang="ts">
import { computed } from 'vue';
import { useI18n } from 'vue-i18n';
import { RouterLink } from 'vue-router';

import { formatDate } from '../format';
import type { TodayRow } from '../today';

const props = defineProps<{
  row: TodayRow;
  consuming: boolean;
}>();

defineEmits<{ consume: [row: TodayRow] }>();

const { t } = useI18n();

/** ADR 0002: "soon" is today's mark as a ring, so the legend stays three colours. */
const markClass = computed(() => {
  if (props.row.kind === 'expired') {
    return 'bg-mark-expired';
  }
  if (props.row.kind === 'today') {
    return 'bg-mark-today';
  }
  return 'border-[1.5px] border-mark-today';
});

const statusWord = computed(() => {
  if (props.row.kind === 'expired') {
    return t('today.statusExpired');
  }
  return props.row.kind === 'today' ? t('today.statusToday') : t('today.statusSoon');
});

const statusTone = computed(() =>
  props.row.kind === 'expired' ? 'text-danger' : 'text-warn-muted',
);

/** The target identity is complete before activation: item, location, quantity, date. */
const consumeLabel = computed(() =>
  t('today.consumeLabel', {
    item: props.row.item.name,
    location: props.row.location.name,
    quantity: props.row.quantity,
    date: formatDate(props.row.expiresAt),
  }),
);
</script>

<template>
  <li
    class="flex min-h-14 flex-wrap items-center gap-x-3 gap-y-1 px-4 py-3"
    data-test="today-row"
  >
    <RouterLink
      :to="{ name: 'item-edit', params: { id: row.item.id } }"
      class="font-medium text-accent hover:underline"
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
      @click="$emit('consume', row)"
    >
      {{ t('today.consume') }}
    </button>
  </li>
</template>
