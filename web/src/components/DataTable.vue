<script setup lang="ts">
/**
 * One semantic table behind the list screens (ADR 0009): a `<colgroup>` under
 * `table-layout: fixed` owns the column widths the drawn two-grid pattern used
 * to share by convention, and `<th scope="col">` owns the header association.
 * Below `lg` the header leaves the layout and the table, rows and cells become
 * block cards; each row's cells carry their own visible label there, so nothing
 * is announced twice or lost. Plain HTML owning no interaction (ADR 0006 §6) —
 * the controls inside its cells keep their own wrappers.
 */
defineProps<{
  columns: readonly {
    label: string;
    width?: string;
    align?: 'left' | 'right';
  }[];
  listTest?: string;
}>();
</script>

<template>
  <div
    class="overflow-hidden rounded-container border border-line bg-surface-raised"
    data-slot="data-table"
  >
    <table class="w-full table-fixed border-collapse text-sm">
      <colgroup>
        <col
          v-for="column in columns"
          :key="column.label"
          :style="column.width ? { width: column.width } : undefined"
        >
      </colgroup>
      <thead class="max-lg:hidden bg-surface-sunken">
        <tr>
          <th
            v-for="column in columns"
            :key="column.label"
            scope="col"
            class="px-4 py-2 text-micro font-semibold tracking-[var(--tracking-label)] text-ink-muted uppercase"
            :class="column.align === 'right' ? 'text-right' : 'text-left'"
          >
            {{ column.label }}
          </th>
        </tr>
      </thead>
      <tbody
        class="divide-y divide-line"
        :data-test="listTest"
      >
        <slot />
      </tbody>
    </table>
  </div>
</template>
