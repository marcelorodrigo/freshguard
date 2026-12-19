<script setup lang="ts">
import { computed } from 'vue';
import { useI18n } from 'vue-i18n';

import type { TodayRow } from '../today';

/** The three urgency counts on Today; each tile filters the panels below. */
const props = defineProps<{
  expired: number;
  today: number;
  soon: number;
  active: TodayRow['kind'] | null;
}>();

const emit = defineEmits<{ toggle: [filter: TodayRow['kind']] }>();

const { t } = useI18n();

const tiles = computed(() => [
  {
    key: 'expired' as const,
    label: t('today.expired'),
    value: props.expired,
    tone: 'text-danger',
  },
  {
    key: 'today' as const,
    label: t('today.today'),
    value: props.today,
    tone: 'text-warn-muted',
  },
  {
    key: 'soon' as const,
    label: t('today.nextSevenDays'),
    value: props.soon,
    tone: 'text-ink-strong',
  },
]);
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
          : 'border-line bg-surface-raised hover:border-accent-line'
      "
      data-test="today-filter-tile"
      @click="emit('toggle', tile.key)"
    >
      <span class="block text-small text-ink-muted">{{ tile.label }}</span>
      <span
        class="block text-stat font-[var(--weight-display)]"
        :class="tile.tone"
      >
        {{ tile.value }}
      </span>
    </button>
  </div>
</template>
