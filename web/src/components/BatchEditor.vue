<script setup lang="ts">
import { reactive } from 'vue';
import { useI18n } from 'vue-i18n';
import { RouterLink } from 'vue-router';

import type { BatchInput, Location } from '../api';
import QuantityStepper from './QuantityStepper.vue';

/**
 * The batch editor, used inline for a new row and for an existing one
 * (ADR 0005, decision 4): three fields, the same rule tokens as the API, and
 * the expiry shortcuts that only write the date field.
 */
const props = defineProps<{
  initial: BatchInput;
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

const emit = defineEmits<{
  save: [input: BatchInput];
  cancel: [];
  clear: [field: 'location_id' | 'expires_at' | 'quantity'];
  'retry-locations': [];
}>();

const { t } = useI18n();

const form = reactive<BatchInput>({ ...props.initial });

function toISODate(date: Date): string {
  const year = date.getFullYear();
  const month = String(date.getMonth() + 1).padStart(2, '0');
  const day = String(date.getDate()).padStart(2, '0');
  return `${year}-${month}-${day}`;
}

function setExpiry(offset: number): void {
  const date = new Date();
  date.setDate(date.getDate() + offset);
  form.expires_at = toISODate(date);
  emit('clear', 'expires_at');
}

function submit(): void {
  emit('save', {
    location_id: form.location_id,
    expires_at: form.expires_at,
    quantity: Number(form.quantity),
  });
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
          for="batch-location"
          class="block text-sm font-medium text-ink-strong"
        >
          {{ t('common.location') }} <span class="text-danger">*</span>
        </label>
        <select
          id="batch-location"
          v-model="form.location_id"
          required
          class="mt-1 min-h-11 w-full rounded-control border border-line-strong bg-surface px-3 text-sm focus:border-accent-focus focus:outline-none"
          :aria-invalid="errors.location_id !== ''"
          aria-describedby="batch-location-error"
          data-test="batch-location"
          @change="emit('clear', 'location_id')"
        >
          <option value="">
            {{ t('items.selectLocation') }}
          </option>
          <option
            v-for="location in locations"
            :key="location.id"
            :value="location.id"
          >
            {{ location.name }}
          </option>
        </select>
        <p
          v-if="errors.location_id"
          id="batch-location-error"
          class="mt-1 text-sm text-danger"
          data-test="batch-location-error"
        >
          {{ errors.location_id }}
        </p>
      </div>

      <div>
        <label
          for="batch-expires"
          class="block text-sm font-medium text-ink-strong"
        >
          {{ t('items.expirationDate') }} <span class="text-danger">*</span>
        </label>
        <input
          id="batch-expires"
          v-model="form.expires_at"
          type="date"
          required
          class="mt-1 min-h-11 w-full rounded-control border border-line-strong bg-surface px-3 text-sm focus:border-accent-focus focus:outline-none"
          :aria-invalid="errors.expires_at !== ''"
          aria-describedby="batch-expires-error"
          data-test="batch-expires"
          @input="emit('clear', 'expires_at')"
        >
        <div class="mt-1 flex flex-wrap gap-1">
          <button
            type="button"
            class="min-h-9 rounded-control border border-line-strong px-2 text-xs font-medium text-ink-strong hover:bg-surface-muted"
            data-test="batch-expires-today"
            @click="setExpiry(0)"
          >
            {{ t('items.today') }}
          </button>
          <button
            type="button"
            class="min-h-9 rounded-control border border-line-strong px-2 text-xs font-medium text-ink-strong hover:bg-surface-muted"
            data-test="batch-expires-tomorrow"
            @click="setExpiry(1)"
          >
            {{ t('items.tomorrow') }}
          </button>
          <button
            type="button"
            class="min-h-9 rounded-control border border-line-strong px-2 text-xs font-medium text-ink-strong hover:bg-surface-muted"
            data-test="batch-expires-week"
            @click="setExpiry(7)"
          >
            {{ t('items.inSevenDays') }}
          </button>
        </div>
        <p
          v-if="errors.expires_at"
          id="batch-expires-error"
          class="mt-1 text-sm text-danger"
          data-test="batch-expires-error"
        >
          {{ errors.expires_at }}
        </p>
      </div>

      <div>
        <label
          for="batch-quantity"
          class="block text-sm font-medium text-ink-strong"
        >
          {{ t('common.quantity') }} <span class="text-danger">*</span>
        </label>
        <div class="mt-1">
          <QuantityStepper
            v-model="form.quantity"
            input-id="batch-quantity"
            input-test="batch-quantity-input"
            :invalid="errors.quantity !== ''"
            described-by="batch-quantity-error"
            @update:model-value="emit('clear', 'quantity')"
          />
        </div>
        <p
          v-if="errors.quantity"
          id="batch-quantity-error"
          class="mt-1 text-sm text-danger"
          data-test="batch-quantity-error"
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

    <div class="mt-3 flex items-center justify-end gap-3">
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
        @click="submit"
      >
        {{ saving ? t('common.saving') : t('common.save') }}
      </button>
    </div>
  </div>
</template>
