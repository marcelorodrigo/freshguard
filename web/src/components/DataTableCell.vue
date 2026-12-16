<script setup lang="ts">
/**
 * One cell of the list tables (ADR 0009).
 *
 * The same `<td>` renders two ways: a table cell from `lg`, where the column's
 * `<th scope="col">` carries its name, and a block inside the card row below
 * it, where nothing does — so an optional `label` is drawn there and hidden
 * from `lg`. The prop is caller-supplied: only convention keeps it on the same
 * i18n key as the header's `column.label`, so the two can drift.
 *
 * `variant` carries the layout differences a row needs: `primary` leads the
 * card at full width, `actions` sits at the card's right edge. `layout`
 * chooses the card treatment: `stacked` (the default labelled block) or
 * `inline` for dense rows whose cells share lines below `lg`.
 */
type CellLayout = 'stacked' | 'inline';
type CellVariant = 'default' | 'primary' | 'actions' | 'select';

withDefaults(
  defineProps<{
    label?: string;
    variant?: CellVariant;
    layout?: CellLayout;
  }>(),
  { label: undefined, variant: 'default', layout: 'stacked' },
);

const BASE: Record<CellLayout, string> = {
  stacked: 'px-4 py-3 max-lg:block lg:table-cell',
  inline:
    'max-lg:inline-flex max-lg:min-w-0 max-lg:items-center max-lg:gap-x-1 max-lg:px-0 max-lg:py-0 lg:table-cell lg:px-4 lg:py-3',
};

const VARIANTS: Record<CellLayout, Record<CellVariant, string>> = {
  stacked: {
    default: '',
    primary: 'max-lg:w-full',
    actions: 'max-lg:ml-auto',
    select: 'max-lg:block',
  },
  inline: {
    default: '',
    primary: 'max-lg:order-1 max-lg:flex-1',
    actions: 'max-lg:order-2 max-lg:shrink-0',
    select: 'max-lg:order-0',
  },
};
</script>

<template>
  <td
    :class="[BASE[layout], VARIANTS[layout][variant]]"
  >
    <span
      v-if="label !== undefined"
      class="text-micro font-semibold tracking-[var(--tracking-label)] text-ink-muted uppercase lg:hidden"
      :class="layout === 'inline' ? 'shrink-0' : 'mr-1.5'"
    >
      {{ label }}
    </span>
    <slot />
  </td>
</template>
