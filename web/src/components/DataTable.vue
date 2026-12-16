<script setup lang="ts">
import type { TableColumn } from '../dataTable';

/**
 * One semantic table behind the list screens (ADR 0009): a `<colgroup>` under
 * `table-layout: fixed` owns the column widths the drawn two-grid pattern used
 * to share by convention, and `<th scope="col">` owns the header association.
 * Below `lg` the table, its row group, rows and cells become block cards; each
 * labelled row cell carries its own visible label there, so nothing is
 * announced twice or lost. Plain HTML owning no interaction (ADR 0006 §6) —
 * the controls inside its cells keep their own wrappers.
 */
defineProps<{
  columns: readonly TableColumn[];
  listTest?: string;
}>();
</script>

<template>
  <div
    class="overflow-hidden rounded-container border border-line bg-surface-raised"
    data-slot="data-table"
  >
    <table class="w-full table-fixed border-collapse text-sm max-lg:block">
      <colgroup>
        <col
          v-for="column in columns"
          :key="column.key"
          :style="column.width ? { width: column.width } : undefined"
        >
      </colgroup>
      <thead class="max-lg:hidden bg-surface-sunken">
        <tr>
          <th
            v-for="column in columns"
            :key="column.key"
            scope="col"
            class="px-4 py-2 text-micro font-semibold tracking-[var(--tracking-label)] text-ink-muted uppercase"
            :class="column.align === 'right' ? 'text-right' : 'text-left'"
          >
            {{ column.label }}
          </th>
        </tr>
      </thead>
      <tbody
        class="divide-y divide-line max-lg:block"
        :data-test="listTest"
      >
        <slot />
      </tbody>
    </table>
  </div>
</template>
