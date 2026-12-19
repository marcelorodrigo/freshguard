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

const tiles = computed(() =>
  (['expired', 'today', 'soon'] as const).map((key) => {
    const { count, capped } = props.counts[key];
    const active = props.active === key;
    let tone = 'text-ink-muted';
    if (active) {
      tone = 'text-accent-ink-strong';
    } else if (count > 0) {
      tone =
        key === 'expired'
          ? 'text-danger'
          : key === 'today'
            ? 'text-warn-muted'
            : 'text-ink-strong';
    }
    return {
      key,
      label:
        key === 'expired'
          ? t('today.expired')
          : key === 'today'
            ? t('today.today')
            : t('today.nextSevenDays'),
      value: `${count}${capped ? '+' : ''}`,
      tone,
    };
  }),
);
</script>

<template>
  <div
    class="mt-4 grid grid-cols-3 gap-3"
    role="group"
    :aria-label="t('today.filterLabel')"
    data-test="today-filter"
  >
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
  </div>
</template>
