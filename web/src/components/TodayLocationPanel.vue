<script setup lang="ts">
import { useI18n } from 'vue-i18n';

import type { LocationGroup, TodayRow } from '../today';
import TodayLocationRow from './TodayLocationRow.vue';

/** One location's panel on Today, its name as the region's heading. */
defineProps<{
  location: LocationGroup;
  consuming: (id: string) => boolean;
}>();

const emit = defineEmits<{ consume: [row: TodayRow] }>();

const { t } = useI18n();
</script>

<template>
  <section
    class="rounded-container border border-line bg-surface p-4"
    :aria-labelledby="`today-location-${location.id}`"
    data-test="today-location"
  >
    <div class="flex flex-wrap items-center gap-2">
      <h2
        :id="`today-location-${location.id}`"
        class="text-h2 font-[var(--weight-heading)]"
      >
        {{ location.name }}
      </h2>
      <span
        class="rounded-badge bg-surface-muted px-2 py-0.5 text-xs font-semibold text-ink-muted"
      >
        {{ t('today.batchCount', { count: location.rows.length }, location.rows.length) }}
      </span>
    </div>

    <ul class="mt-2 divide-y divide-line">
      <TodayLocationRow
        v-for="row in location.rows"
        :key="row.id"
        :row="row"
        :consuming="consuming(row.id)"
        @consume="emit('consume', $event)"
      />
    </ul>
  </section>
</template>
