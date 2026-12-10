<script setup lang="ts">
import { computed, nextTick, reactive, ref, watch } from 'vue';
import { useI18n } from 'vue-i18n';
import { RouterLink, useRoute, useRouter } from 'vue-router';

import {
  ApiError,
  createBatch,
  createItem,
  deleteBatch,
  getItem,
  listEveryPage,
  listLocations,
  listTags,
  lookupBarcode,
  updateBatch,
  updateItem,
  type Batch,
  type BatchInput,
  type ItemDetail,
  type ItemInput,
  type Location,
  type Tag,
} from '../api';
import { isValidBarcode, prefillFields, type Prefill } from '../barcode';
import BarcodeScanner from '../components/BarcodeScanner.vue';
import BatchEditor from '../components/BatchEditor.vue';
import ConfirmDialog from '../components/ConfirmDialog.vue';
import Disclosure from '../components/Disclosure.vue';
import TagInput from '../components/TagInput.vue';
import { addDaysISO, isISODate } from '../dates';
import { errorMessageKey, fieldErrorKey, isProblem } from '../errorMessages';
import { formatDate } from '../format';
import { pushToast } from '../toast';
import { newUUIDv7 } from '../uuid';

const { t } = useI18n();
const route = useRoute();
const router = useRouter();

const isCreate = computed(() => route.name === 'item-new' && existingID.value === null);
const item = ref<ItemDetail | null>(null);
const suggestions = ref<Tag[]>([]);
const loading = ref(true);
const saving = ref(false);
const failure = ref('');
const detailsOpen = ref(false);

const form = reactive({
  name: '',
  barcode: '',
  description: '',
  tags: [] as string[],
});

const errors = reactive({
  name: '',
  barcode: '',
  description: '',
  tags: '',
  form: '',
});

const firstBatch = reactive<BatchInput>({
  location_id: '',
  expires_at: '',
  quantity: 1,
});

const firstBatchErrors = reactive({
  location_id: '',
  expires_at: '',
  quantity: '',
  form: '',
});

/** The client names the Item so a Retry returns the original instead of a second. */
const draftID = ref('');

/**
 * The exact payload an unanswered create sent. A retry resends it, because the
 * server may already hold it and would answer with that Item, not the edits
 * made since.
 */
const ambiguousAttempt = ref<ItemInput | null>(null);

/** Set when an ambiguous create is reconciled: the draft becomes an edit. */
const existingID = ref<string | null>(null);
let skipNextLoad = false;

const quantity = computed(() => item.value?.quantity ?? 0);

const scannerOpen = ref(false);
const lookupPending = ref(false);
const lastLookup = ref('');
let lookupSequence = 0;

/**
 * Bumped whenever a new form takes over, so a late save cannot steer a draft
 * that replaced the one it was submitted from.
 */
let formGeneration = 0;

const locations = ref<Location[]>([]);
const locationsLoading = ref(false);
const locationsError = ref('');
const batchFormOpen = ref(false);
const editingBatchID = ref<string | null>(null);
const batchSaving = ref(false);
const pendingBatchDelete = ref<Batch | null>(null);
const refreshError = ref('');

const batchForm = reactive<BatchInput>({
  location_id: '',
  expires_at: '',
  quantity: 1,
});

const batchErrors = reactive({
  location_id: '',
  expires_at: '',
  quantity: '',
  form: '',
});

/** Where a new batch's editor belongs: the row the new expiry sorts before. */
const newBatchIndex = computed(() => {
  if (!batchFormOpen.value || editingBatchID.value !== null) {
    return -1;
  }

  const index = batches.value.findIndex((batch) => batch.expires_at > batchForm.expires_at);

  return index === -1 ? batches.value.length : index;
});

/** Batches always read in expiry order, matching the old relation manager. */
const batches = computed(() =>
  [...(item.value?.batches ?? [])].sort(
    (left, right) =>
      left.expires_at.localeCompare(right.expires_at) ||
      left.id.localeCompare(right.id),
  ),
);

function defaultExpiresAt(): string {
  return addDaysISO(7);
}

async function loadLocations(): Promise<void> {
  locationsLoading.value = true;
  locationsError.value = '';

  try {
    // The select needs every location, so it follows the page links to the end
    // instead of guessing how many pages to fetch.
    locations.value = await listEveryPage((cursor) =>
      listLocations({ limit: 100, cursor }),
    );

    if (isCreate.value && firstBatch.location_id === '') {
      firstBatch.location_id = locations.value[0]?.id ?? '';
    }
  } catch (error) {
    locations.value = [];
    locationsError.value = t(errorMessageKey(error));
  } finally {
    locationsLoading.value = false;
  }
}

async function loadSuggestions(): Promise<void> {
  try {
    suggestions.value = await listTags();
  } catch {
    // Suggestions are a convenience; the tag input still accepts typed tags.
  }
}

async function load(): Promise<void> {
  formGeneration += 1;
  loading.value = true;
  failure.value = '';
  errors.form = '';
  firstBatchErrors.location_id = '';
  firstBatchErrors.expires_at = '';
  firstBatchErrors.quantity = '';
  firstBatchErrors.form = '';
  batchFormOpen.value = false;
  editingBatchID.value = null;
  pendingBatchDelete.value = null;
  scannerOpen.value = false;
  lookupPending.value = false;
  lastLookup.value = '';
  detailsOpen.value = false;
  lookupSequence += 1;

  try {
    if (isCreate.value) {
      item.value = null;
      form.name = '';
      form.barcode = '';
      form.description = '';
      form.tags = [];
      firstBatch.location_id = '';
      firstBatch.expires_at = defaultExpiresAt();
      firstBatch.quantity = 1;
      draftID.value = newUUIDv7();
      ambiguousAttempt.value = null;
      existingID.value = null;
    } else {
      const detail = await getItem(String(route.params.id ?? ''));
      item.value = detail;
      form.name = detail.name;
      form.barcode = detail.barcode;
      form.description = detail.description;
      form.tags = [...detail.tags];
      lastLookup.value = detail.barcode.trim();
    }

    void loadLocations();
    void loadSuggestions();
  } catch (error) {
    failure.value = t(errorMessageKey(error));
  } finally {
    loading.value = false;
  }
}

watch(() => route.fullPath, () => {
  // Adopting a reconciled create changes the route, not the draft.
  if (skipNextLoad) {
    skipNextLoad = false;
    return;
  }
  void load();
}, { immediate: true });

function notifyInvalidBarcode(): void {
  pushToast({
    level: 'warning',
    title: t('barcode.invalidTitle'),
    body: t('barcode.invalidBody'),
  });
}

function notifyUpstreamUnavailable(): void {
  pushToast({
    level: 'error',
    title: t('barcode.upstreamTitle'),
    body: t('barcode.upstreamBody'),
  });
}

function markBarcodeChanged(): void {
  errors.barcode = '';
  lastLookup.value = '';
  lookupSequence += 1;
  lookupPending.value = false;
}

function lookupFromInput(): void {
  void runLookup(form.barcode);
}

function openScanner(): void {
  scannerOpen.value = true;
}

function onBarcodeDetected(code: string): void {
  scannerOpen.value = false;
  form.barcode = code;
  errors.barcode = '';
  lookupSequence += 1;
  lookupPending.value = false;
  void runLookup(code);
}

/** Applies only the empty fields the product can fill and names them for the toast. */
function applyPrefill(prefill: Prefill): string[] {
  const populated: string[] = [];

  if (prefill.name !== undefined) {
    form.name = prefill.name;
    errors.name = '';
    populated.push(t('barcode.fields.name'));
  }
  if (prefill.description !== undefined) {
    form.description = prefill.description;
    errors.description = '';
    populated.push(t('barcode.fields.description'));
  }
  if (prefill.tags !== undefined) {
    form.tags = prefill.tags;
    populated.push(t('barcode.fields.tags'));
  }

  return populated;
}

/**
 * Runs one lookup. Empty and unchanged codes are skipped; a stale response is
 * dropped so it cannot fill a form the user has already edited.
 */
async function runLookup(raw: string): Promise<void> {
  const code = raw.trim();
  if (code === '' || code === lastLookup.value) {
    return;
  }

  lastLookup.value = code;
  errors.barcode = '';

  if (!isValidBarcode(code)) {
    notifyInvalidBarcode();
    return;
  }

  const sequence = ++lookupSequence;
  lookupPending.value = true;

  try {
    const product = await lookupBarcode(code);
    if (sequence !== lookupSequence) {
      return;
    }

    const populated = applyPrefill(prefillFields(form, product));
    if (populated.length === 0) {
      pushToast({
        level: 'info',
        title: t('barcode.foundTitle'),
        body: t('barcode.foundBody'),
      });
      return;
    }

    pushToast({
      level: 'success',
      title: t('barcode.loadedTitle'),
      body: t('barcode.loadedBody', { fields: populated.join(', ') }),
    });
  } catch (error) {
    if (sequence !== lookupSequence) {
      return;
    }

    if (isProblem(error, '/problems/invalid-barcode')) {
      notifyInvalidBarcode();
      return;
    }

    if (isProblem(error, '/problems/not-found')) {
      pushToast({
        level: 'warning',
        title: t('barcode.notFoundTitle'),
        body: t('barcode.notFoundBody'),
      });
      return;
    }

    notifyUpstreamUnavailable();
  } finally {
    if (sequence === lookupSequence) {
      lookupPending.value = false;
    }
  }
}

function validateName(): boolean {
  const name = form.name.trim();

  if (name === '') {
    errors.name = t('errors.required');
  } else if (name.length > 255) {
    errors.name = t('errors.max');
  } else {
    errors.name = '';
  }

  return errors.name === '';
}

function validateBarcode(): boolean {
  errors.barcode = form.barcode.trim().length > 255 ? t('errors.max') : '';
  return errors.barcode === '';
}

function validateDescription(): boolean {
  errors.description = form.description.trim().length > 1000 ? t('errors.max') : '';
  return errors.description === '';
}

type BatchField = 'location_id' | 'expires_at' | 'quantity';

function batchFieldError(input: BatchInput, field: BatchField): string {
  switch (field) {
    case 'location_id':
      return input.location_id === '' ? t('errors.required') : '';
    case 'expires_at':
      if (input.expires_at === '') {
        return t('errors.required');
      }
      return isISODate(input.expires_at) ? '' : t('errors.date');
    default:
      return !Number.isInteger(input.quantity) || input.quantity < 1 ? t('errors.min') : '';
  }
}

function validateFirstBatchField(field: BatchField): void {
  firstBatchErrors[field] = batchFieldError(firstBatch, field);
}

function validateFirstBatch(): boolean {
  for (const field of ['location_id', 'expires_at', 'quantity'] as const) {
    validateFirstBatchField(field);
  }

  return (
    firstBatchErrors.location_id === '' &&
    firstBatchErrors.expires_at === '' &&
    firstBatchErrors.quantity === ''
  );
}

function focusField(id: string): void {
  void nextTick(() => document.getElementById(id)?.focus());
}

/** On submit, the first invalid field is the one the form is asking about. */
function focusFirstInvalid(create: boolean): void {
  const order: [string, string][] = [
    ['item-barcode', errors.barcode],
    ['item-name', errors.name],
  ];
  if (create) {
    order.push(
      ['first-batch-quantity', firstBatchErrors.quantity],
      ['first-batch-location', firstBatchErrors.location_id],
      ['first-batch-expires', firstBatchErrors.expires_at],
    );
  }
  // A field inside the closed disclosure cannot take focus; its message
  // appears when the disclosure opens.
  if (!create || detailsOpen.value) {
    order.push(['item-description', errors.description]);
  }

  const first = order.find(([, message]) => message !== '');
  if (first !== undefined) {
    focusField(first[0]);
  }
}

function applyViolations(error: ApiError): void {
  for (const { field, rule } of error.violations) {
    const message = t(fieldErrorKey(rule));

    switch (field) {
      case 'name':
      case 'barcode':
      case 'description':
      case 'tags':
        errors[field] = message;
        break;
      case 'location_id':
        if (isCreate.value) {
          firstBatchErrors.location_id = message;
        } else {
          batchErrors.location_id = message;
        }
        break;
      case 'expires_at':
        if (isCreate.value) {
          firstBatchErrors.expires_at = message;
        } else {
          batchErrors.expires_at = message;
        }
        break;
      case 'quantity':
        if (isCreate.value) {
          firstBatchErrors.quantity = message;
        } else {
          batchErrors.quantity = message;
        }
        break;
      default:
        break;
    }
  }
}

function buildInput(): ItemInput {
  return {
    name: form.name.trim(),
    barcode: form.barcode.trim(),
    description: form.description.trim(),
    tags: [...form.tags],
  };
}

/** Whether the form holds values the attempt did not send. */
function editedSince(attempt: ItemInput): boolean {
  const compare = (a: string, b: string): number => a.localeCompare(b);
  const tags = [...form.tags].sort(compare).join('\n');
  const sent = [...attempt.tags].sort(compare).join('\n');

  return (
    form.name.trim() !== attempt.name ||
    form.barcode.trim() !== (attempt.barcode ?? '') ||
    form.description.trim() !== (attempt.description ?? '') ||
    tags !== sent ||
    firstBatch.location_id !== (attempt.batch?.location_id ?? '') ||
    firstBatch.expires_at !== (attempt.batch?.expires_at ?? '') ||
    firstBatch.quantity !== (attempt.batch?.quantity ?? 1)
  );
}

/**
 * Sends a create and reports it. After an unanswered attempt the original
 * payload is the only one the server can recognize, and the response describes
 * that payload — not the edits made since, which stay in the form to be saved.
 */
async function createAndReport(): Promise<void> {
  const generation = formGeneration;
  const sent: ItemInput = ambiguousAttempt.value ?? {
    ...buildInput(),
    id: draftID.value,
    batch: {
      location_id: firstBatch.location_id,
      expires_at: firstBatch.expires_at,
      quantity: firstBatch.quantity,
    },
  };

  let created: ItemDetail;
  try {
    created = await createItem(sent);
  } catch (error) {
    // A validation refusal wrote nothing, so a corrected create may follow;
    // anything else may have been written, so its payload must be resent.
    ambiguousAttempt.value = error instanceof ApiError && error.status < 500 ? null : sent;
    throw error;
  }

  // Cancel stays available while the request runs: another draft may own the
  // form by now, and this response must not navigate away from it.
  if (generation !== formGeneration) {
    return;
  }

  ambiguousAttempt.value = null;

  if (editedSince(sent)) {
    // The Item holds what the attempt sent; these edits are not in it yet.
    existingID.value = created.id;
    draftID.value = created.id;
    item.value = created;
    pushToast({ level: 'info', title: t('items.createdWithChanges') });
    skipNextLoad = true;
    await router.replace({ name: 'item-edit', params: { id: created.id } });
    return;
  }

  pushToast({ level: 'success', title: t('items.created') });
  await router.push({ name: 'items' });
}

async function submit(): Promise<void> {
  errors.form = '';

  const validItem = [validateName(), validateBarcode(), validateDescription()].every(Boolean);
  const validBatch = !isCreate.value || validateFirstBatch();

  if (!validItem || !validBatch) {
    errors.form = t('items.checkFields');
    focusFirstInvalid(isCreate.value);
    return;
  }

  saving.value = true;

  const generation = formGeneration;

  try {
    if (isCreate.value) {
      await createAndReport();
      return;
    }

    const updated = await updateItem(
      existingID.value ?? String(route.params.id ?? ''),
      buildInput(),
    );
    if (generation !== formGeneration) {
      return;
    }
    item.value = updated;
    form.name = updated.name;
    form.barcode = updated.barcode;
    form.description = updated.description;
    form.tags = [...updated.tags];
    lastLookup.value = updated.barcode.trim();
    lookupSequence += 1;
    lookupPending.value = false;
    pushToast({ level: 'success', title: t('items.updated') });
  } catch (error) {
    if (generation !== formGeneration) {
      return;
    }
    if (error instanceof ApiError) {
      applyViolations(error);
    }
    errors.form = t(errorMessageKey(error));
    focusFirstInvalid(isCreate.value);
  } finally {
    if (generation === formGeneration) {
      saving.value = false;
    }
  }
}

function resetBatchErrors(): void {
  batchErrors.location_id = '';
  batchErrors.expires_at = '';
  batchErrors.quantity = '';
  batchErrors.form = '';
}

function clearBatchError(field: 'location_id' | 'expires_at' | 'quantity'): void {
  batchErrors[field] = '';
}

function openCreateBatch(): void {
  if (batchSaving.value) {
    return;
  }
  resetBatchErrors();
  editingBatchID.value = null;
  batchForm.location_id = locations.value[0]?.id ?? '';
  batchForm.expires_at = defaultExpiresAt();
  batchForm.quantity = 1;
  batchFormOpen.value = true;
}

function openEditBatch(batch: Batch): void {
  if (batchSaving.value) {
    return;
  }
  resetBatchErrors();
  editingBatchID.value = batch.id;
  batchForm.location_id = batch.location.id;
  batchForm.expires_at = batch.expires_at;
  batchForm.quantity = batch.quantity;
  batchFormOpen.value = true;
}

function closeBatchForm(): void {
  batchFormOpen.value = false;
  editingBatchID.value = null;
  resetBatchErrors();
}

function cancelBatchForm(): void {
  if (batchSaving.value) {
    return;
  }
  closeBatchForm();
}

function askDeleteBatch(batch: Batch): void {
  if (batchSaving.value) {
    return;
  }
  pendingBatchDelete.value = batch;
}

async function refreshItem(): Promise<void> {
  const id = String(route.params.id ?? '');
  if (id === '') {
    return;
  }

  const detail = await getItem(id);
  if (String(route.params.id ?? '') !== id) {
    return;
  }

  item.value = detail;
  refreshError.value = '';
}

/** A failed refresh leaves a read-only retry path; it never repeats a write. */
async function refreshAfterMutation(): Promise<void> {
  try {
    await refreshItem();
  } catch (error) {
    refreshError.value = t(errorMessageKey(error));
  }
}

/** Drops the deleted row immediately so a failed refresh cannot repeat DELETE. */
function removeBatchLocally(batchID: string): void {
  const detail = item.value;
  if (detail === null) {
    return;
  }

  const remaining = detail.batches.filter((batch) => batch.id !== batchID);
  item.value = {
    ...detail,
    batches: remaining,
    quantity: remaining.reduce((total, batch) => total + batch.quantity, 0),
    batch_count: remaining.length,
    earliest_expiration: remaining.reduce(
      (earliest, batch) =>
        earliest === '' || batch.expires_at < earliest ? batch.expires_at : earliest,
      '',
    ),
  };
}

function validateBatchFormField(field: BatchField): void {
  batchErrors[field] = batchFieldError(batchForm, field);
}

function validateBatch(input: BatchInput): boolean {
  for (const field of ['location_id', 'expires_at', 'quantity'] as const) {
    batchErrors[field] = batchFieldError(input, field);
  }

  return (
    batchErrors.location_id === '' &&
    batchErrors.expires_at === '' &&
    batchErrors.quantity === ''
  );
}

async function saveBatch(input: BatchInput): Promise<void> {
  if (batchSaving.value) {
    return;
  }
  batchErrors.form = '';
  if (!validateBatch(input)) {
    return;
  }

  const itemID = String(route.params.id ?? '');
  const editingID = editingBatchID.value;

  batchSaving.value = true;
  try {
    if (editingID === null) {
      await createBatch(itemID, input);
      pushToast({ level: 'success', title: t('items.batchCreated') });
    } else {
      await updateBatch(editingID, input);
      pushToast({ level: 'success', title: t('items.batchUpdated') });
    }
  } catch (error) {
    if (error instanceof ApiError) {
      applyViolations(error);
    }
    batchErrors.form = t(errorMessageKey(error));
    return;
  } finally {
    batchSaving.value = false;
  }

  if (String(route.params.id ?? '') === itemID) {
    closeBatchForm();
    await refreshAfterMutation();
  }
}

async function confirmDeleteBatch(): Promise<void> {
  const batch = pendingBatchDelete.value;
  pendingBatchDelete.value = null;
  if (batch === null) {
    return;
  }

  try {
    await deleteBatch(batch.id);
  } catch (error) {
    pushToast({ level: 'error', title: t(errorMessageKey(error)) });
    return;
  }

  removeBatchLocally(batch.id);
  pushToast({ level: 'success', title: t('items.batchDeleted') });
  await refreshAfterMutation();
}
</script>

<template>
  <section class="max-w-3xl pb-24">
    <h1 class="text-2xl font-semibold tracking-tight">
      {{ isCreate ? t('items.createTitle') : t('items.editTitle') }}
    </h1>

    <p
      v-if="loading"
      class="mt-6 text-sm text-ink-subtle"
      data-test="item-loading"
    >
      {{ t('common.loading') }}
    </p>

    <div
      v-else-if="failure"
      class="mt-6 rounded-lg bg-danger-surface px-4 py-3 text-sm text-danger-strong"
      role="alert"
      data-test="item-load-error"
    >
      <p>{{ failure }}</p>
      <button
        type="button"
        class="mt-2 min-h-11 font-semibold underline"
        data-test="item-load-retry"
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
      <div class="rounded-xl border border-line bg-surface-raised p-4 sm:p-6">
        <div>
          <label
            for="item-barcode"
            class="block text-sm font-medium text-ink-strong"
          >
            {{ t('common.barcode') }}
          </label>
          <div class="mt-1 flex gap-2">
            <!-- The scan is the first content action (ADR 0005, decision 6). -->
            <button
              type="button"
              class="inline-flex min-h-11 min-w-11 shrink-0 items-center justify-center rounded-control border border-line-strong text-ink-muted hover:bg-surface-sunken"
              :aria-label="t('barcode.scan')"
              data-test="barcode-scan"
              @click="openScanner"
            >
              <svg
                class="size-5"
                viewBox="0 0 20 20"
                fill="currentColor"
                aria-hidden="true"
              >
                <path d="M1.5 4.5h1.5v11H1.5v-11Zm3 0h2v11h-2v-11Zm3.5 0h1v11h-1v-11Zm2.5 0h2.5v11H10.5v-11Zm4 0h1v11h-1v-11Zm2.5 0h2v11h-2v-11Z" />
              </svg>
            </button>
            <input
              id="item-barcode"
              v-model="form.barcode"
              type="text"
              maxlength="255"
              inputmode="numeric"
              class="min-h-11 min-w-0 flex-1 rounded-control border border-line-strong px-3 text-sm focus:border-accent-focus focus:outline-none"
              :aria-invalid="errors.barcode !== ''"
              aria-describedby="item-barcode-error"
              data-test="item-barcode"
              @input="markBarcodeChanged"
              @blur="lookupFromInput"
            >
          </div>
          <p
            v-if="lookupPending"
            class="mt-1 text-xs text-ink-subtle"
            data-test="barcode-looking-up"
          >
            {{ t('barcode.lookingUp') }}
          </p>
          <p
            v-if="errors.barcode"
            id="item-barcode-error"
            class="mt-1 text-sm text-danger"
            data-test="item-barcode-error"
          >
            {{ errors.barcode }}
          </p>
        </div>

        <div class="mt-4">
          <label
            for="item-name"
            class="block text-sm font-medium text-ink-strong"
          >
            {{ t('common.name') }} <span class="text-danger">*</span>
          </label>
          <input
            id="item-name"
            v-model="form.name"
            type="text"
            maxlength="255"
            class="mt-1 min-h-11 w-full rounded-control border border-line-strong px-3 text-sm focus:border-accent-focus focus:outline-none"
            :aria-invalid="errors.name !== ''"
            aria-describedby="item-name-error"
            data-test="item-name"
            @input="errors.name = ''"
            @blur="validateName"
          >
          <p
            v-if="errors.name"
            id="item-name-error"
            class="mt-1 text-sm text-danger"
            data-test="item-name-error"
          >
            {{ errors.name }}
          </p>
        </div>

        <div class="mt-4">
          <Disclosure
            :label="t('items.descriptionAndTags')"
            :open="detailsOpen"
            trigger-class="min-h-11 rounded-control border border-line-strong px-3 text-sm font-medium text-ink-strong hover:bg-surface-sunken"
            trigger-test="description-tags-toggle"
            panel-class="mt-3 space-y-4"
            @update:open="detailsOpen = $event"
          >
            <div>
              <label
                for="item-description"
                class="block text-sm font-medium text-ink-strong"
              >
                {{ t('common.description') }}
              </label>
              <textarea
                id="item-description"
                v-model="form.description"
                rows="4"
                maxlength="1000"
                class="mt-1 w-full rounded-control border border-line-strong px-3 py-2 text-sm focus:border-accent-focus focus:outline-none"
                :aria-invalid="errors.description !== ''"
                aria-describedby="item-description-error"
                data-test="item-description"
                @input="errors.description = ''"
                @blur="validateDescription"
              />
              <p
                v-if="errors.description"
                id="item-description-error"
                class="mt-1 text-sm text-danger"
                data-test="item-description-error"
              >
                {{ errors.description }}
              </p>
            </div>

            <div>
              <label
                for="item-tags"
                class="block text-sm font-medium text-ink-strong"
              >
                {{ t('common.tags') }}
              </label>
              <div class="mt-1">
                <TagInput
                  v-model="form.tags"
                  :suggestions="suggestions"
                  input-id="item-tags"
                />
              </div>
              <p
                v-if="errors.tags"
                class="mt-1 text-sm text-danger"
                data-test="item-tags-error"
              >
                {{ errors.tags }}
              </p>
            </div>
          </Disclosure>
        </div>
      </div>

      <div
        v-if="isCreate"
        class="rounded-xl border border-line bg-surface-raised p-4 sm:p-6"
        data-test="first-batch"
      >
        <BatchEditor
          v-model="firstBatch"
          :heading="t('items.firstBatch')"
          :errors="firstBatchErrors"
          :locations="locations"
          :locations-loading="locationsLoading"
          :locations-error="locationsError"
          :saving="false"
          hide-actions
          id-prefix="first-batch"
          test-prefix="first-batch"
          @clear="(field) => { firstBatchErrors[field] = ''; }"
          @blur="validateFirstBatchField"
          @retry-locations="loadLocations"
        />
      </div>

      <section
        v-if="!isCreate"
        class="rounded-xl border border-line bg-surface-raised p-4 sm:p-6"
        data-test="batches-section"
      >
        <div class="flex flex-wrap items-center justify-between gap-3">
          <div>
            <h2 class="text-lg font-semibold">
              {{ t('items.batches') }}
            </h2>
            <p class="mt-1 text-sm text-ink-muted">
              {{ t('common.quantity') }}:
              <span
                class="font-semibold text-ink-strong tabular-nums"
                data-test="item-quantity"
              >{{ quantity }}</span>
              <span class="ml-1 text-xs text-ink-subtle">{{ t('items.quantityHelp') }}</span>
            </p>
          </div>

          <button
            type="button"
            class="inline-flex min-h-11 items-center gap-2 rounded-control bg-accent px-4 text-sm font-semibold text-on-accent hover:bg-accent-strong disabled:opacity-60"
            :disabled="batchSaving"
            data-test="new-batch"
            @click="openCreateBatch"
          >
            {{ t('items.newBatch') }}
          </button>
        </div>

        <p
          v-if="batches.length === 0 && !batchFormOpen"
          class="mt-4 text-sm text-ink-subtle"
          data-test="batches-empty"
        >
          {{ t('items.noBatches') }}
        </p>

        <div
          v-if="batches.length > 0 || batchFormOpen"
          class="mt-4 overflow-x-auto rounded-xl border border-line"
        >
          <table class="min-w-full divide-y divide-line text-sm">
            <thead class="bg-surface-sunken">
              <tr>
                <th
                  scope="col"
                  class="min-h-11 px-3 py-3 text-left font-semibold text-ink-muted"
                >
                  {{ t('common.location') }}
                </th>
                <th
                  scope="col"
                  class="min-h-11 px-3 py-3 text-left font-semibold text-ink-muted"
                >
                  {{ t('items.expirationDate') }}
                </th>
                <th
                  scope="col"
                  class="min-h-11 px-3 py-3 text-left font-semibold text-ink-muted"
                >
                  {{ t('common.quantity') }}
                </th>
                <th
                  scope="col"
                  class="min-h-11 px-3 py-3 text-right font-semibold text-ink-muted"
                >
                  {{ t('common.actions') }}
                </th>
              </tr>
            </thead>

            <tbody class="divide-y divide-line-muted">
              <template
                v-for="(batch, index) in batches"
                :key="batch.id"
              >
                <tr
                  v-if="batchFormOpen && editingBatchID === null && index === newBatchIndex"
                  data-test="batch-editor-row"
                >
                  <td
                    colspan="4"
                    class="bg-surface-sunken px-3 py-4"
                  >
                    <BatchEditor
                      v-model="batchForm"
                      :heading="t('items.newBatch')"
                      :errors="batchErrors"
                      :locations="locations"
                      :locations-loading="locationsLoading"
                      :locations-error="locationsError"
                      :saving="batchSaving"
                      @save="saveBatch"
                      @cancel="cancelBatchForm"
                      @clear="clearBatchError"
                      @blur="validateBatchFormField"
                      @retry-locations="loadLocations"
                    />
                  </td>
                </tr>

                <tr
                  v-if="batchFormOpen && editingBatchID === batch.id"
                  data-test="batch-editor-row"
                >
                  <td
                    colspan="4"
                    class="bg-surface-sunken px-3 py-4"
                  >
                    <BatchEditor
                      v-model="batchForm"
                      :heading="t('items.editBatch')"
                      :errors="batchErrors"
                      :locations="locations"
                      :locations-loading="locationsLoading"
                      :locations-error="locationsError"
                      :saving="batchSaving"
                      @save="saveBatch"
                      @cancel="cancelBatchForm"
                      @clear="clearBatchError"
                      @blur="validateBatchFormField"
                      @retry-locations="loadLocations"
                    />
                  </td>
                </tr>

                <tr
                  class="hover:bg-surface-sunken"
                  data-test="batch-row"
                >
                  <td
                    class="px-3 py-3 font-medium"
                    data-test="batch-location-value"
                  >
                    {{ batch.location.name }}
                  </td>
                  <td
                    class="px-3 py-3 whitespace-nowrap"
                    data-test="batch-expires-value"
                  >
                    {{ formatDate(batch.expires_at) }}
                  </td>
                  <td
                    class="px-3 py-3 tabular-nums"
                    data-test="batch-quantity-value"
                  >
                    {{ batch.quantity }}
                  </td>
                  <td class="px-3 py-3">
                    <div class="flex min-h-11 justify-end gap-2">
                      <button
                        type="button"
                        class="min-h-11 rounded-control border border-line-strong px-3 text-xs font-medium text-ink-strong hover:bg-surface-sunken disabled:opacity-60"
                        :disabled="batchSaving"
                        data-test="batch-edit"
                        @click="openEditBatch(batch)"
                      >
                        {{ t('common.edit') }}
                      </button>
                      <button
                        type="button"
                        class="min-h-11 rounded-control border border-danger-line px-3 text-xs font-medium text-danger-strong hover:bg-danger-surface disabled:opacity-60"
                        :disabled="batchSaving"
                        data-test="batch-delete"
                        @click="askDeleteBatch(batch)"
                      >
                        {{ t('common.delete') }}
                      </button>
                    </div>
                  </td>
                </tr>
              </template>

              <tr
                v-if="batchFormOpen && editingBatchID === null && newBatchIndex === batches.length"
                data-test="batch-editor-row"
              >
                <td
                  colspan="4"
                  class="bg-surface-sunken px-3 py-4"
                >
                  <BatchEditor
                    v-model="batchForm"
                    :heading="t('items.newBatch')"
                    :errors="batchErrors"
                    :locations="locations"
                    :locations-loading="locationsLoading"
                    :locations-error="locationsError"
                    :saving="batchSaving"
                    @save="saveBatch"
                    @cancel="cancelBatchForm"
                    @clear="clearBatchError"
                    @blur="validateBatchFormField"
                    @retry-locations="loadLocations"
                  />
                </td>
              </tr>
            </tbody>
          </table>
        </div>

        <p
          v-if="refreshError"
          class="mt-4 flex flex-wrap items-center gap-3 rounded-lg bg-warn-surface px-4 py-3 text-sm text-warn-ink-strong"
          role="alert"
          data-test="batches-refresh-error"
        >
          {{ refreshError }}
          <button
            type="button"
            class="min-h-11 font-semibold underline"
            data-test="batches-refresh-retry"
            @click="refreshAfterMutation"
          >
            {{ t('common.retry') }}
          </button>
        </p>
      </section>

      <p
        v-if="errors.form"
        class="rounded-lg bg-danger-surface px-4 py-3 text-sm text-danger-strong"
        role="alert"
        data-test="item-error"
      >
        <span>{{ errors.form }}</span>
        <button
          type="button"
          class="ml-2 min-h-11 font-semibold underline"
          data-test="item-retry"
          @click="submit"
        >
          {{ t('common.retry') }}
        </button>
      </p>

      <div
        class="sticky bottom-0 z-10 -mx-4 flex items-center justify-end gap-3 border-t border-line bg-surface px-4 py-3"
        data-test="item-actions"
      >
        <RouterLink
          :to="{ name: 'items' }"
          class="inline-flex min-h-11 items-center rounded-control border border-line-strong px-4 text-sm font-medium text-ink-strong hover:bg-surface-sunken"
        >
          {{ t('common.cancel') }}
        </RouterLink>
        <button
          type="submit"
          class="min-h-11 rounded-control bg-accent px-4 text-sm font-semibold text-on-accent hover:bg-accent-strong disabled:opacity-60"
          :disabled="saving"
          data-test="item-save"
        >
          {{ saving ? t('common.saving') : t('common.save') }}
        </button>
      </div>
    </form>

    <ConfirmDialog
      :open="pendingBatchDelete !== null"
      :title="t('items.deleteBatchTitle')"
      :body="t('items.deleteBatchConfirm')"
      :confirm-label="t('common.delete')"
      :cancel-label="t('common.cancel')"
      @confirm="confirmDeleteBatch"
      @cancel="pendingBatchDelete = null"
    />

    <BarcodeScanner
      :open="scannerOpen"
      @detected="onBarcodeDetected"
      @close="scannerOpen = false"
    />
  </section>
</template>
