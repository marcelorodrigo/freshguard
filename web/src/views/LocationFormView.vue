<script setup lang="ts">
import { computed, nextTick, reactive, ref, watch } from 'vue';
import { useI18n } from 'vue-i18n';
import { RouterLink, useRoute, useRouter } from 'vue-router';
import { ChevronLeft } from '@lucide/vue';

import {
  ApiError,
  createLocation,
  findLocation,
  listEveryPage,
  listLocations,
  updateLocation,
  type Location,
  type LocationInput,
} from '../api';
import AppSelect from '../components/AppSelect.vue';
import { errorMessageKey, fieldErrorKey } from '../errorMessages';
import { pushToast } from '../toast';

const { t } = useI18n();
const route = useRoute();
const router = useRouter();

const isCreate = computed(() => route.name === 'location-new');
const editingID = computed(() => (isCreate.value ? '' : String(route.params.id ?? '')));

const locations = ref<Location[]>([]);
const loading = ref(true);
const failure = ref('');
const saving = ref(false);
const parentSearch = ref('');

const form = reactive({
  name: '',
  description: '',
  expiration_notify_days: 0,
  parent_id: '',
});

const errors = reactive({
  name: '',
  description: '',
  expiration_notify_days: '',
  parent_id: '',
  form: '',
});

/** The page's fields in the order focus moves to the first invalid one. */
const FOCUS_ORDER = [
  ['name', 'location-name'],
  ['description', 'location-description'],
  ['expiration_notify_days', 'location-notify-days'],
  ['parent_id', 'location-parent'],
] as const;

/**
 * The parent search filters the select's options; the chosen one stays, so a
 * value the term no longer matches is still what the field holds (ADR 0007 §4).
 */
const parentOptions = computed(() => {
  const term = parentSearch.value.trim().toLowerCase();
  const options = locations.value.filter(
    (location) => term === '' || location.name.toLowerCase().includes(term),
  );

  if (form.parent_id !== '' && !options.some((location) => location.id === form.parent_id)) {
    const chosen = locations.value.find((location) => location.id === form.parent_id);
    if (chosen !== undefined) {
      options.unshift(chosen);
    }
  }

  return options.map((location) => ({ value: location.id, label: location.name }));
});

/** Counts loads, so a response for a route the form left cannot fill it. */
let loadGeneration = 0;

async function load(): Promise<void> {
  const generation = ++loadGeneration;
  // Read the target before the first await: the route may name another by then.
  const requestedID = editingID.value;
  const creating = isCreate.value;

  loading.value = true;
  failure.value = '';
  errors.form = '';

  try {
    // The select needs every location, not just the visible page, and the cycle
    // rule needs them too: the page reads the collection once.
    const all = await listEveryPage((cursor) => listLocations({ limit: 100, cursor }));
    if (generation !== loadGeneration) {
      return;
    }
    locations.value = all;

    if (creating) {
      form.name = '';
      form.description = '';
      form.expiration_notify_days = 0;
      form.parent_id = '';
    } else {
      const found = await findLocation(requestedID);
      if (generation !== loadGeneration) {
        return;
      }
      if (found === undefined) {
        failure.value = t('errors.missing');
        return;
      }
      form.name = found.name;
      form.description = found.description;
      form.expiration_notify_days = found.expiration_notify_days;
      form.parent_id = found.parent?.id ?? '';
    }

    parentSearch.value = '';
  } catch (error) {
    if (generation !== loadGeneration) {
      return;
    }
    failure.value = t(errorMessageKey(error));
  } finally {
    if (generation === loadGeneration) {
      loading.value = false;
    }
  }
}

watch(() => route.fullPath, () => {
  void load();
}, { immediate: true });

/** Walks the candidate's ancestors; the edited location must not appear. */
function isSelfOrDescendant(candidateID: string, locationID: string): boolean {
  const parents = new Map(
    locations.value.map((location) => [location.id, location.parent?.id ?? '']),
  );
  const seen = new Set<string>();

  for (let current = candidateID; current !== ''; ) {
    if (current === locationID || seen.has(current)) {
      return true;
    }
    seen.add(current);
    current = parents.get(current) ?? '';
  }

  return false;
}

function validateName(): void {
  const name = form.name.trim();

  if (name === '') {
    errors.name = t('errors.required');
  } else if (name.length > 255) {
    errors.name = t('errors.max');
  } else {
    errors.name = '';
  }
}

function validateDescription(): void {
  errors.description = form.description.trim().length > 255 ? t('errors.max') : '';
}

function validateNotifyDays(): void {
  const days = Number(form.expiration_notify_days);

  if (!Number.isInteger(days)) {
    errors.expiration_notify_days = t('errors.integer');
  } else if (days < 0) {
    errors.expiration_notify_days = t('errors.min');
  } else {
    errors.expiration_notify_days = '';
  }
}

function validateParent(): void {
  if (form.parent_id === '') {
    errors.parent_id = '';
  } else if (!isCreate.value && isSelfOrDescendant(form.parent_id, editingID.value)) {
    errors.parent_id = t('errors.cycle');
  } else if (!locations.value.some((location) => location.id === form.parent_id)) {
    errors.parent_id = t('errors.exists');
  } else {
    errors.parent_id = '';
  }
}

const VALIDATORS = {
  name: validateName,
  description: validateDescription,
  expiration_notify_days: validateNotifyDays,
  parent_id: validateParent,
} as const;

const FOCUS_FIELDS = new Map<string, string>(FOCUS_ORDER);

/** Focus moves to the first invalid field on submit (ADR 0007 §13). */
async function focusFirstInvalid(): Promise<void> {
  const first = Object.entries(errors).find(([field, message]) =>
    message !== '' && FOCUS_FIELDS.has(field),
  );
  if (first === undefined) {
    return;
  }

  await nextTick();
  document.getElementById(FOCUS_FIELDS.get(first[0]) ?? '')?.focus();
}

/** Runs every field rule; the page's Save is never disabled for one (§13). */
function validateAll(): boolean {
  for (const validate of Object.values(VALIDATORS)) {
    validate();
  }

  return Object.values(errors).every((message) => message === '');
}

/** One save path for create and edit; the API's rules land under their fields. */
async function save(input: LocationInput): Promise<void> {
  if (isCreate.value) {
    await createLocation(input);
    pushToast({ level: 'success', title: t('locations.created') });
    return;
  }

  await updateLocation(editingID.value, input);
  pushToast({ level: 'success', title: t('locations.updated') });
}

function applyFailure(error: unknown): void {
  if (error instanceof ApiError) {
    for (const { field, rule } of error.violations) {
      if (field in errors) {
        errors[field as keyof typeof errors] = t(fieldErrorKey(rule));
      }
    }
  }

  errors.form = t(errorMessageKey(error));
}

async function submit(): Promise<void> {
  if (saving.value) {
    return;
  }

  errors.form = '';
  if (!validateAll()) {
    await focusFirstInvalid();
    return;
  }

  const input: LocationInput = {
    name: form.name.trim(),
    description: form.description.trim(),
    expiration_notify_days: Number(form.expiration_notify_days),
    parent_id: form.parent_id === '' ? null : form.parent_id,
  };

  saving.value = true;
  try {
    await save(input);
  } catch (error) {
    applyFailure(error);
    return;
  } finally {
    saving.value = false;
  }

  await router.push({ name: 'locations' });
}
</script>

<template>
  <section class="max-w-3xl pb-24">
    <RouterLink
      :to="{ name: 'locations' }"
      class="inline-flex min-h-11 items-center gap-1 rounded-control text-sm font-medium text-ink-strong hover:underline"
      data-test="location-breadcrumb"
    >
      <ChevronLeft
        class="size-4"
        aria-hidden="true"
      />
      {{ t('locations.backToLocations') }}
    </RouterLink>

    <h1 class="text-h1 font-[var(--weight-heading)] tracking-[var(--tracking-heading)]">
      {{ isCreate ? t('locations.createTitle') : t('locations.editTitle') }}
    </h1>

    <p
      v-if="loading"
      class="mt-6 text-sm text-ink-subtle"
      data-test="location-loading"
    >
      {{ t('common.loading') }}
    </p>

    <div
      v-else-if="failure"
      class="mt-6 rounded-container bg-danger-surface px-4 py-3 text-sm text-danger-ink-strong"
      role="alert"
      data-test="location-load-error"
    >
      <p>{{ failure }}</p>
      <button
        type="button"
        class="mt-2 min-h-11 font-semibold underline"
        data-test="location-load-retry"
        @click="load"
      >
        {{ t('common.retry') }}
      </button>
    </div>

    <form
      v-else
      class="mt-6 space-y-6"
      @submit.prevent="submit"
    >
      <div class="rounded-container border border-line bg-surface-raised p-4 sm:p-6">
        <div>
          <label
            for="location-name"
            class="block text-sm font-medium text-ink-strong"
          >
            {{ t('common.name') }} <span class="text-danger">*</span>
          </label>
          <input
            id="location-name"
            v-model="form.name"
            type="text"
            maxlength="255"
            class="mt-1 min-h-11 w-full rounded-control border border-line-strong px-3 text-sm focus:border-accent-focus focus:outline-none"
            :aria-invalid="errors.name !== ''"
            aria-describedby="location-name-error"
            data-test="location-name"
            @input="errors.name = ''"
            @blur="validateName"
          >
          <p
            v-if="errors.name"
            id="location-name-error"
            class="mt-1 text-sm text-danger"
            data-test="location-name-error"
          >
            {{ errors.name }}
          </p>
        </div>

        <div class="mt-4">
          <label
            for="location-description"
            class="block text-sm font-medium text-ink-strong"
          >
            {{ t('common.description') }}
          </label>
          <textarea
            id="location-description"
            v-model="form.description"
            rows="3"
            maxlength="255"
            class="mt-1 w-full rounded-control border border-line-strong px-3 py-2 text-sm focus:border-accent-focus focus:outline-none"
            :aria-invalid="errors.description !== ''"
            aria-describedby="location-description-error"
            data-test="location-description"
            @input="errors.description = ''"
            @blur="validateDescription"
          />
          <p
            v-if="errors.description"
            id="location-description-error"
            class="mt-1 text-sm text-danger"
            data-test="location-description-error"
          >
            {{ errors.description }}
          </p>
        </div>

        <div class="mt-4">
          <label
            for="location-notify-days"
            class="block text-sm font-medium text-ink-strong"
          >
            {{ t('locations.notifyDays') }}
          </label>
          <input
            id="location-notify-days"
            v-model.number="form.expiration_notify_days"
            type="number"
            min="0"
            inputmode="numeric"
            class="mt-1 min-h-11 w-32 rounded-control border border-line-strong px-3 text-sm tabular-nums focus:border-accent-focus focus:outline-none"
            :aria-invalid="errors.expiration_notify_days !== ''"
            aria-describedby="location-notify-days-error"
            data-test="location-notify-days"
            @input="errors.expiration_notify_days = ''"
            @blur="validateNotifyDays"
          >
          <p
            v-if="errors.expiration_notify_days"
            id="location-notify-days-error"
            class="mt-1 text-sm text-danger"
            data-test="location-notify-days-error"
          >
            {{ errors.expiration_notify_days }}
          </p>
        </div>

        <div class="mt-4">
          <label
            for="location-parent-search"
            class="block text-sm font-medium text-ink-strong"
          >
            {{ t('locations.parent') }}
          </label>
          <input
            id="location-parent-search"
            v-model="parentSearch"
            type="search"
            :placeholder="t('locations.searchParent')"
            class="mt-1 min-h-11 w-full rounded-control border border-line-strong bg-surface px-3 text-sm focus:border-accent-focus focus:outline-none"
            data-test="location-parent-search"
          >
          <div class="mt-2">
            <AppSelect
              :model-value="form.parent_id"
              :label="t('locations.parent')"
              :options="parentOptions"
              :placeholder="t('locations.selectParent')"
              trigger-id="location-parent"
              trigger-test="location-parent"
              :invalid="errors.parent_id !== ''"
              described-by="location-parent-error"
              @update:model-value="form.parent_id = $event; errors.parent_id = ''"
              @blur="validateParent"
            />
          </div>
          <p
            v-if="errors.parent_id"
            id="location-parent-error"
            class="mt-1 text-sm text-danger"
            data-test="location-parent-error"
          >
            {{ errors.parent_id }}
          </p>
        </div>
      </div>

      <p
        v-if="errors.form"
        class="rounded-container bg-danger-surface px-4 py-3 text-sm text-danger-ink-strong"
        role="alert"
        data-test="location-error"
      >
        <span>{{ errors.form }}</span>
        <button
          type="button"
          class="ml-2 min-h-11 font-semibold underline"
          data-test="location-retry"
          @click="submit"
        >
          {{ t('common.retry') }}
        </button>
      </p>

      <div
        class="sticky bottom-0 z-10 -mx-4 flex items-center justify-end gap-3 border-t border-line bg-surface px-4 py-3"
        data-test="location-actions"
      >
        <RouterLink
          :to="{ name: 'locations' }"
          class="inline-flex min-h-11 items-center rounded-control border border-line-strong px-4 text-sm font-medium text-ink-strong hover:bg-surface-sunken"
        >
          {{ t('common.cancel') }}
        </RouterLink>
        <button
          type="submit"
          class="min-h-11 rounded-control bg-accent px-4 text-sm font-semibold text-on-accent hover:bg-accent-strong disabled:opacity-60"
          :disabled="saving"
          data-test="location-save"
        >
          {{ saving ? t('common.saving') : t('common.save') }}
        </button>
      </div>
    </form>
  </section>
</template>
