<script setup lang="ts">
import type { BatchInput, Location } from '../api';
import BatchEditor from './BatchEditor.vue';

/**
 * The batch editor as a table row (ADR 0005 inserts the editor into the list;
 * ADR 0009 makes that list a table). One cell spans every column, because a
 * three-field form is not four columns of data, and it takes the row's place in
 * the table rather than opening beside it.
 *
 * It exists so the three places an editor appears — a new batch before the
 * list, an existing batch in it, and a new batch after it — cannot drift apart
 * in their bindings.
 */
defineProps<{
  span: number;
  heading: string;
  errors: {
    location_id: string;
    expires_at: string;
    quantity: string;
    form: string;
  };
  locations: Location[];
  locationsLoading: boolean;
  locationsError: string;
  saving: boolean;
}>();

const form = defineModel<BatchInput>({ required: true });

const emit = defineEmits<{
  save: [input: BatchInput];
  cancel: [];
  clear: [field: 'location_id' | 'expires_at' | 'quantity'];
  blur: [field: 'location_id' | 'expires_at' | 'quantity'];
  'retry-locations': [];
}>();
</script>

<template>
  <tr data-test="batch-editor-row">
    <td
      :colspan="span"
      class="bg-surface-sunken px-3 py-4 max-lg:block"
    >
      <BatchEditor
        v-model="form"
        :heading="heading"
        :errors="errors"
        :locations="locations"
        :locations-loading="locationsLoading"
        :locations-error="locationsError"
        :saving="saving"
        @save="(input) => emit('save', input)"
        @cancel="emit('cancel')"
        @clear="(field) => emit('clear', field)"
        @blur="(field) => emit('blur', field)"
        @retry-locations="emit('retry-locations')"
      />
    </td>
  </tr>
</template>
