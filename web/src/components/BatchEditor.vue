<script setup lang="ts">
import { computed } from 'vue';
import { useI18n } from 'vue-i18n';
import { RouterLink } from 'vue-router';

import type { BatchInput, Location } from '../api';
import { addDaysISO } from '../dates';
import AppSelect from './AppSelect.vue';
import QuantityStepper from './QuantityStepper.vue';

/**
 * The batch fields, used inline for a new row, for an existing one and for the
 * first batch of a new Item (ADR 0005): three fields, the same rule tokens as
 * the API, and the expiry shortcuts that only write the date field.
 */
const props = defineProps<{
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
  hideActions?: boolean;
  idPrefix?: string;
  testPrefix?: string;
}>();

const form = defineModel<BatchInput>({ required: true });

const emit = defineEmits<{
  save: [input: BatchInput];
  cancel: [];
  clear: [field: 'location_id' | 'expires_at' | 'quantity'];
  blur: [field: 'location_id' | 'expires_at' | 'quantity'];
  'retry-locations': [];
}>();

const { t } = useI18n();

const idPrefix = computed(() => props.idPrefix ?? 'batch');
const testPrefix = computed(() => props.testPrefix ?? 'batch');
const showActions = computed(() => props.hideActions !== true);

const options = computed(() =>
  props.locations.map((location) => ({ value: location.id, label: location.name })),
);

function setExpiry(offset: number): void {
  form.value.expires_at = addDaysISO(offset);
  emit('clear', 'expires_at');
}
</script>

<template>
  <div data-test="batch-editor">
    <h3 class="text-sm font-semibold text-ink-strong">
      {{ heading }}
    </h3>

    <div class="mt-3 grid gap-4 sm:grid-cols-3">
      <div>
        <label
          :for="`${idPrefix}-location`"
          class="block text-sm font-medium text-ink-strong"
        >
          {{ t('common.location') }} <span class="text-danger">*</span>
        </label>
        <div class="mt-1">
          <AppSelect
            :model-value="form.location_id"
            :label="t('common.location')"
            :options="options"
            :placeholder="t('items.selectLocation')"
            :trigger-id="`${idPrefix}-location`"
            :trigger-test="`${testPrefix}-location`"
            :invalid="errors.location_id !== ''"
            :described-by="`${idPrefix}-location-error`"
            @update:model-value="form.location_id = $event; emit('clear', 'location_id')"
            @blur="emit('blur', 'location_id')"
          />
        </div>
        <p
          v-if="errors.location_id"
          :id="`${idPrefix}-location-error`"
          class="mt-1 text-sm text-danger"
          :data-test="`${testPrefix}-location-error`"
        >
          {{ errors.location_id }}
        </p>
      </div>

      <div>
        <label
          :for="`${idPrefix}-expires`"
          class="block text-sm font-medium text-ink-strong"
        >
          {{ t('items.expirationDate') }} <span class="text-danger">*</span>
        </label>
        <input
          :id="`${idPrefix}-expires`"
          v-model="form.expires_at"
          type="date"
          class="mt-1 min-h-11 w-full rounded-control border border-line-strong bg-surface px-3 text-sm focus:border-accent-focus focus:outline-none"
          :aria-invalid="errors.expires_at !== ''"
          :aria-describedby="`${idPrefix}-expires-error`"
          :data-test="`${testPrefix}-expires`"
          @input="emit('clear', 'expires_at')"
          @blur="emit('blur', 'expires_at')"
        >
        <div class="mt-1 flex flex-wrap gap-1">
          <button
            type="button"
            class="min-h-9 rounded-control border border-line-strong px-2 text-xs font-medium text-ink-strong hover:bg-surface-muted"
            :data-test="`${testPrefix}-expires-today`"
            @click="setExpiry(0)"
          >
            {{ t('items.today') }}
          </button>
          <button
            type="button"
            class="min-h-9 rounded-control border border-line-strong px-2 text-xs font-medium text-ink-strong hover:bg-surface-muted"
            :data-test="`${testPrefix}-expires-tomorrow`"
            @click="setExpiry(1)"
          >
            {{ t('items.tomorrow') }}
          </button>
          <button
            type="button"
            class="min-h-9 rounded-control border border-line-strong px-2 text-xs font-medium text-ink-strong hover:bg-surface-muted"
            :data-test="`${testPrefix}-expires-week`"
            @click="setExpiry(7)"
          >
            {{ t('items.inSevenDays') }}
          </button>
        </div>
        <p
          v-if="errors.expires_at"
          :id="`${idPrefix}-expires-error`"
          class="mt-1 text-sm text-danger"
          :data-test="`${testPrefix}-expires-error`"
        >
          {{ errors.expires_at }}
        </p>
      </div>

      <div>
        <label
          :for="`${idPrefix}-quantity`"
          class="block text-sm font-medium text-ink-strong"
        >
          {{ t('common.quantity') }} <span class="text-danger">*</span>
        </label>
        <div class="mt-1">
          <QuantityStepper
            v-model="form.quantity"
            :input-id="`${idPrefix}-quantity`"
            :input-test="`${testPrefix}-quantity`"
            :invalid="errors.quantity !== ''"
            :described-by="`${idPrefix}-quantity-error`"
            @update:model-value="emit('clear', 'quantity')"
            @blur="emit('blur', 'quantity')"
          />
        </div>
        <p
          v-if="errors.quantity"
          :id="`${idPrefix}-quantity-error`"
          class="mt-1 text-sm text-danger"
          :data-test="`${testPrefix}-quantity-error`"
        >
          {{ errors.quantity }}
        </p>
      </div>
    </div>

    <p
      v-if="locationsLoading"
      class="mt-3 text-sm text-ink-muted"
      data-test="batches-locations-loading"
    >
      {{ t('common.loading') }}
    </p>

    <div
      v-else-if="locationsError"
      class="mt-3 flex flex-wrap items-center gap-3 text-sm text-danger-strong"
      data-test="batches-locations-error"
    >
      <span>{{ locationsError }}</span>
      <button
        type="button"
        class="min-h-11 font-semibold underline"
        data-test="batches-locations-retry"
        @click="emit('retry-locations')"
      >
        {{ t('common.retry') }}
      </button>
    </div>

    <p
      v-else-if="locations.length === 0"
      class="mt-3 text-sm text-ink-muted"
      data-test="batches-no-locations"
    >
      {{ t('items.noLocations') }}
      <RouterLink
        :to="{ name: 'locations' }"
        class="font-semibold text-accent hover:underline"
        data-test="batches-no-locations-link"
      >
        {{ t('items.goToLocations') }}
      </RouterLink>
    </p>

    <p
      v-if="errors.form"
      class="mt-3 rounded-lg bg-danger-surface px-4 py-3 text-sm text-danger-strong"
      role="alert"
      data-test="batch-error"
    >
      {{ errors.form }}
    </p>

    <div
      v-if="showActions"
      class="mt-3 flex items-center justify-end gap-3"
    >
      <button
        type="button"
        class="min-h-11 rounded-control border border-line-strong px-4 text-sm font-medium text-ink-strong hover:bg-surface-sunken disabled:opacity-60"
        :disabled="saving"
        data-test="batch-cancel"
        @click="emit('cancel')"
      >
        {{ t('common.cancel') }}
      </button>
      <button
        type="button"
        class="min-h-11 rounded-control bg-accent px-4 text-sm font-semibold text-on-accent hover:bg-accent-strong disabled:opacity-60"
        :disabled="saving || locationsLoading"
        data-test="batch-save"
        @click="emit('save', { location_id: form.location_id, expires_at: form.expires_at, quantity: Number(form.quantity) })"
      >
        {{ saving ? t('common.saving') : t('common.save') }}
      </button>
    </div>
  </div>
</template>
