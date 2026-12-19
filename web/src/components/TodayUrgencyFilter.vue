<script setup lang="ts">
import { computed } from 'vue';
import { useI18n } from 'vue-i18n';

import type { Urgency, UrgencyCounts } from '../today';

/** The three urgency counts on Today; each tile filters the panels below. */
const props = defineProps<{
  counts: UrgencyCounts;
  active: Urgency | null;
}>();

const emit = defineEmits<{ toggle: [filter: Urgency] }>();

const { t } = useI18n();

const tones: Record<Urgency, string> = {
  expired: 'text-danger',
  today: 'text-warn-muted',
  soon: 'text-ink-strong',
};

const tiles = computed(() => {
  const labels: Record<Urgency, string> = {
    expired: t('today.expired'),
    today: t('today.today'),
    soon: t('today.nextSevenDays'),
  };

  return (['expired', 'today', 'soon'] as const).map((key) => {
    const { count, capped } = props.counts[key];
    let tone = tones[key];
    if (props.active === key) {
      tone = 'text-accent-ink-strong';
    } else if (count === 0) {
      tone = 'text-ink-muted';
    }
    return {
      key,
      label: labels[key],
      value: `${count}${capped ? '+' : ''}`,
      tone,
    };
  });
});
</script>

<template>
  <fieldset
    class="mt-4 grid min-w-0 grid-cols-3 gap-3 border-0 p-0"
    data-test="today-filter"
  >
    <legend class="sr-only">
      {{ t('today.filterLabel') }}
    </legend>

    <button
      v-for="tile in tiles"
      :key="tile.key"
      type="button"
      :aria-pressed="active === tile.key"
      class="min-h-11 cursor-pointer rounded-container border px-4 py-3 text-left"
      :class="
        active === tile.key
          ? 'border-accent bg-accent-surface-strong'
          : 'border-line bg-surface-raised hover:border-line-strong'
      "
      data-test="today-filter-tile"
      @click="emit('toggle', tile.key)"
    >
      <span
        class="block text-small"
        :class="active === tile.key ? 'text-accent-ink-strong' : 'text-ink-muted'"
      >
        {{ tile.label }}
      </span>
      <span
        class="block text-stat font-[var(--weight-display)]"
        :class="tile.tone"
        data-test="today-filter-count"
      >
        {{ tile.value }}
      </span>
    </button>
  </fieldset>
</template>
