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
 * card at full width, `actions` sits at the card's right edge.
 */
withDefaults(
  defineProps<{
    label?: string;
    variant?: 'default' | 'primary' | 'actions' | 'select';
  }>(),
  { label: undefined, variant: 'default' },
);

const VARIANTS: Record<'default' | 'primary' | 'actions' | 'select', string> = {
  default: '',
  primary: 'max-lg:w-full',
  actions: 'max-lg:ml-auto',
  select: 'max-lg:block',
};
</script>

<template>
  <td
    class="px-4 py-3 max-lg:block lg:table-cell"
    :class="VARIANTS[variant]"
  >
    <span
      v-if="label !== undefined"
      class="mr-1.5 text-micro font-semibold tracking-[var(--tracking-label)] text-ink-muted uppercase lg:hidden"
    >
      {{ label }}
    </span>
    <slot />
  </td>
</template>
