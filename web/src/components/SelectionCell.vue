<script setup lang="ts">
import DataTableCell from './DataTableCell.vue';

/**
 * The checkbox column's cell while selection is the mode (ADR 0009 decision
 * 4). Plain HTML: a checkbox owns no behaviour beyond the change it emits, and
 * the label wraps it so the whole 44 px target activates it.
 */
defineProps<{
  label: string;
  checked: boolean;
  test?: string;
  layout?: 'stacked' | 'inline';
}>();

const emit = defineEmits<{ toggle: [] }>();
</script>

<template>
  <DataTableCell
    variant="select"
    :layout="layout"
  >
    <label class="flex min-h-11 min-w-11 items-center justify-center">
      <input
        type="checkbox"
        class="size-5 rounded border-line-strong"
        :checked="checked"
        :aria-label="label"
        :data-test="test"
        @change="emit('toggle')"
      >
    </label>
  </DataTableCell>
</template>
