<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue';
import { useI18n } from 'vue-i18n';
import { RouterLink, useRoute, useRouter } from 'vue-router';

import {
  deleteEach,
  deleteLocation,
  listLocations,
  type DeleteOutcome,
  type Location,
  type LocationSort,
} from '../api';
import {
  createCollection,
  type CollectionState,
  type SortOrder,
} from '../collection';
import { useCollectionURL } from '../collectionURL';
import AppSelect from '../components/AppSelect.vue';
import ConfirmDialog from '../components/ConfirmDialog.vue';
import { errorMessageKey, isProblem } from '../errorMessages';
import { pushToast } from '../toast';

const { t } = useI18n();
const route = useRoute();
const router = useRouter();

/** The three keys the one sort control offers, both directions (ADR 0007 §2). */
const SCREEN_SORTS: readonly LocationSort[] = ['name', 'created_at', 'updated_at'];

const URL_RULES = {
  sorts: SCREEN_SORTS,
  initialSort: 'name' as const,
  filters: [] as const,
};

const sortOptions = computed<readonly { value: SortOrder<LocationSort>; label: string }[]>(() => [
  { value: 'name', label: t('sort.nameAsc') },
  { value: '-name', label: t('sort.nameDesc') },
  { value: 'created_at', label: t('sort.createdAsc') },
  { value: '-created_at', label: t('sort.createdDesc') },
  { value: 'updated_at', label: t('sort.updatedAsc') },
  { value: '-updated_at', label: t('sort.updatedDesc') },
]);

const {
  rows,
  loading,
  failure,
  cursors,
  search,
  sort,
  descending,
  staleCursor,
  selected,
  load,
  setSort,
  applyState,
  goTo,
  toggleOne,
  dispose,
} = createCollection<Location, LocationSort>({
  read: listLocations,
  initialSort: 'name',
  messageOf: (cause) => t(errorMessageKey(cause)),
  onChange: (state) => writeURL(state),
  onPage: (cursor) => writeURL(currentState(), cursor),
});

/** The URL the screen opened at, adopted and canonicalized on mount. */
const { write: writeURL, start: startURL } = useCollectionURL(
  route,
  router,
  URL_RULES,
  applyState,
);

/** The collection this screen is showing, without its cursor. */
function currentState(): CollectionState<LocationSort> {
  return {
    q: search.value.trim(),
    sort: sort.value,
    desc: descending.value,
    filters: {},
  };
}

/** The order the one control shows, in the API's spelling. */
const order = computed<SortOrder<LocationSort>>(() =>
  descending.value ? `-${sort.value}` : sort.value,
);

const selecting = ref(false);
const selectionCount = computed(() => selected.value.length);

onMounted(() => {
  startURL();
});
onBeforeUnmount(dispose);

function onSort(value: string): void {
  const option = sortOptions.value.find((candidate) => candidate.value === value);
  if (option !== undefined) {
    setSort(option.value);
  }
}

function toggleMode(): void {
  selecting.value = !selecting.value;
  if (!selecting.value) {
    selected.value = [];
  }
}

/** A location's stock, in words: "No stock", "1 batch", "3 batches". */
function stockWord(location: Location): string {
  return t('locations.stock', location.batch_count);
}

/** Its notification window, in words: "No reminder", "1 day", "3 days". */
function notifyWord(location: Location): string {
  return t('locations.notify', location.expiration_notify_days);
}

/**
 * What the confirm is asking. A location that still holds stock never gets a
 * Delete answer — the refusal names the way out (ADR 0007 §6) — and a server
 * that refuses anyway reopens the same dialog instead of raising a toast.
 */
type Dialog =
  | { kind: 'delete'; location: Location }
  | { kind: 'blocked'; location: Location }
  | { kind: 'bulk' };

const dialog = ref<Dialog | null>(null);

const pendingLocation = computed<Location | undefined>(() => {
  const open = dialog.value;
  if (open === null || open.kind === 'bulk') {
    return undefined;
  }

  return open.location;
});

const blocked = computed(() => dialog.value?.kind === 'blocked');

const dialogTitle = computed(() => {
  const open = dialog.value;
  if (open === null) {
    return '';
  }
  if (open.kind === 'bulk') {
    return t('locations.bulkDeleteTitle');
  }
  if (open.kind === 'blocked') {
    return t('locations.deleteBlockedTitle');
  }

  return t('locations.deleteTitleName', { name: open.location.name });
});

const dialogBody = computed(() => {
  const open = dialog.value;
  if (open === null) {
    return '';
  }
  if (open.kind === 'bulk') {
    return t('locations.bulkDeleteModal');
  }
  if (open.kind === 'blocked') {
    return open.location.batch_count > 0
      ? t('locations.deleteBlockedBatches', { count: open.location.batch_count })
      : t('locations.deleteBlockedStock');
  }

  return t('locations.deleteConfirmName', { name: open.location.name });
});

function askDelete(location: Location): void {
  dialog.value = location.batch_count > 0
    ? { kind: 'blocked', location }
    : { kind: 'delete', location };
}

function askBulkDelete(): void {
  if (selectionCount.value === 0) {
    return;
  }
  dialog.value = { kind: 'bulk' };
}

/**
 * Reports a per-row delete: the rows that went are gone either way, so the
 * message names the ones that did not rather than claiming nothing happened.
 */
function reportBulkOutcome(outcome: DeleteOutcome): void {
  if (outcome.failed.length === 0) {
    pushToast({ level: 'success', title: t('locations.bulkDeleted') });
    return;
  }

  const names = outcome.failed.map((row) => row.name).join(', ');
  // Only claim inventory when every kept row was kept for that reason: a 500 on
  // one of them is a different sentence.
  const holdsStock = outcome.failed.every((row) =>
    isProblem(row.error, '/problems/location-has-batches'),
  );

  pushToast({
    level: 'error',
    title: t('locations.bulkBlockedTitle'),
    body: holdsStock
      ? t('locations.bulkBlockedBody', { names })
      : t('locations.bulkDeleteFailedNames', { names }),
  });
}

async function confirmDelete(): Promise<void> {
  const open = dialog.value;
  if (open === null || open.kind === 'blocked') {
    return;
  }
  dialog.value = null;

  if (open.kind === 'delete') {
    try {
      await deleteLocation(open.location.id);
      pushToast({ level: 'success', title: t('locations.deleted') });
    } catch (error) {
      // A confirmation the user opened while this request ran owns the dialog
      // now, and a refusal for the row before it must not replace it.
      if (isProblem(error, '/problems/location-has-batches') && dialog.value === null) {
        dialog.value = { kind: 'blocked', location: open.location };
      } else if (isProblem(error, '/problems/location-has-batches')) {
        // The user is looking at another confirmation; say it without taking it.
        pushToast({ level: 'error', title: t('locations.stillHasBatches') });
      } else {
        pushToast({ level: 'error', title: t(errorMessageKey(error)) });
      }
    }
  } else {
    const chosen = rows.value.filter((location) => selected.value.includes(location.id));
    selected.value = [];
    selecting.value = false;
    if (chosen.length > 0) {
      reportBulkOutcome(await deleteEach(chosen, deleteLocation));
    }
  }

  await load();
}

const hasSearch = computed(() => search.value.trim() !== '');
const isNoResults = computed(
  () => !loading.value && failure.value === '' && rows.value.length === 0 && hasSearch.value,
);
const isEmpty = computed(
  () => !loading.value && failure.value === '' && rows.value.length === 0 && !isNoResults.value,
);
</script>

<template>
  <section>
    <div class="flex flex-wrap items-end justify-between gap-3">
      <h1 class="text-h1 font-[var(--weight-heading)] tracking-[var(--tracking-heading)]">
        {{ t('locations.title') }}
      </h1>

      <RouterLink
        :to="{ name: 'location-new' }"
        class="inline-flex min-h-11 items-center gap-2 rounded-control bg-accent px-4 py-2 text-sm font-semibold text-on-accent hover:bg-accent-strong"
        data-test="new-location"
      >
        {{ t('locations.new') }}
      </RouterLink>
    </div>

    <!-- `items-end`: the sort group carries a label above its control, so the
         unlabelled search box and the Select button line up on the control's
         bottom edge. -->
    <div
      class="mt-5 flex flex-wrap items-end gap-2"
      data-test="locations-toolbar"
    >
      <label
        for="locations-search"
        class="sr-only"
      >
        {{ t('locations.searchPlaceholder') }}
      </label>
      <input
        id="locations-search"
        v-model="search"
        type="search"
        :placeholder="t('locations.searchPlaceholder')"
        class="min-h-11 w-full rounded-control border border-line-strong bg-surface px-3 text-sm focus:border-accent-focus focus:outline-none sm:max-w-sm"
        data-test="locations-search"
      >

      <div class="flex flex-col gap-1 text-sm font-medium text-ink-strong sm:min-w-52">
        <span>{{ t('sort.label') }}</span>
        <AppSelect
          :model-value="order"
          :label="t('sort.label')"
          :options="sortOptions"
          trigger-test="locations-sort"
          @update:model-value="onSort"
        />
      </div>

      <button
        type="button"
        class="ml-auto inline-flex min-h-11 items-center rounded-control border border-line-strong bg-surface-raised px-4 text-sm font-semibold text-ink-strong hover:bg-surface-muted"
        :aria-pressed="selecting"
        data-test="locations-select-mode"
        @click="toggleMode"
      >
        {{ selecting ? t('common.cancel') : t('locations.select') }}
      </button>
    </div>

    <output
      v-if="staleCursor"
      id="locations-stale-cursor"
      class="mt-4 block rounded-container bg-warn-surface px-4 py-3 text-sm text-warn-ink-strong"
      data-test="locations-stale-cursor"
    >
      {{ t('locations.staleCursor') }}
    </output>

    <output
      v-if="selecting"
      id="locations-selection"
      class="mt-4 flex flex-wrap items-center gap-3 rounded-container border border-line bg-surface-muted px-4 py-2"
      data-test="locations-selection"
    >
      <span class="text-sm font-medium text-ink-strong">
        {{ t('locations.selectionCount', { count: selectionCount }) }}
      </span>
      <button
        type="button"
        class="inline-flex min-h-11 items-center rounded-control bg-danger px-3 text-sm font-semibold text-on-danger hover:bg-danger-strong disabled:opacity-40"
        :disabled="selectionCount === 0"
        data-test="locations-bulk-delete"
        @click="askBulkDelete"
      >
        {{ t('locations.bulkDelete') }}
      </button>
    </output>

    <p
      v-if="failure"
      class="mt-4 flex flex-wrap items-center gap-3 rounded-container bg-danger-surface px-4 py-3 text-sm text-danger-ink-strong"
      role="alert"
      data-test="locations-error"
    >
      <span>{{ failure }}</span>
      <button
        type="button"
        class="min-h-11 rounded-control border border-danger-line-strong px-3 font-medium hover:bg-danger-surface-strong"
        data-test="locations-retry"
        @click="load"
      >
        {{ t('common.retry') }}
      </button>
    </p>

    <output
      v-if="loading"
      id="locations-loading"
      class="mt-4 block text-sm text-ink-subtle"
      data-test="locations-loading"
    >
      {{ t('locations.loadingRows') }}
    </output>

    <ul
      v-if="loading"
      class="mt-3 space-y-2"
      aria-hidden="true"
    >
      <li
        v-for="row in 3"
        :key="row"
        class="h-24 rounded-container bg-surface-muted motion-safe:animate-pulse lg:h-[58px]"
      />
    </ul>

    <div
      v-if="!loading && rows.length > 0"
      class="mt-4 overflow-hidden rounded-container border border-line bg-surface-raised"
    >
      <!-- The wide header is decorative: every value keeps its own hidden label. -->
      <div
        class="hidden bg-surface-sunken px-4 py-2 text-micro font-semibold tracking-[var(--tracking-label)] text-ink-muted uppercase lg:grid lg:grid-cols-[minmax(0,1fr)_9rem_9rem_auto] lg:gap-4"
        aria-hidden="true"
      >
        <span>{{ t('common.name') }} / {{ t('locations.pathLabel') }}</span>
        <span>{{ t('locations.stockLabel') }}</span>
        <span>{{ t('locations.notifyLabel') }}</span>
        <span class="text-right">{{ t('common.actions') }}</span>
      </div>

      <ul
        class="divide-y divide-line"
        data-test="locations-list"
      >
        <li
          v-for="location in rows"
          :key="location.id"
          class="flex flex-wrap items-start gap-x-4 gap-y-1 px-4 py-3 lg:grid lg:min-h-[58px] lg:grid-cols-[minmax(0,1fr)_9rem_9rem_auto] lg:items-center"
          data-test="location-row"
          :data-location-id="location.id"
        >
          <div class="flex min-w-0 basis-full items-start gap-3 lg:basis-auto">
            <label
              v-if="selecting"
              class="flex min-h-11 min-w-11 shrink-0 items-center justify-center"
            >
              <input
                type="checkbox"
                class="size-5 rounded border-line-strong"
                :checked="selected.includes(location.id)"
                :aria-label="t('locations.selectLocation', { name: location.name })"
                data-test="location-select"
                @change="toggleOne(location.id)"
              >
            </label>

            <div class="min-w-0">
              <RouterLink
                :to="{ name: 'location-edit', params: { id: location.id } }"
                class="inline-flex min-h-11 items-center break-words font-medium text-accent hover:underline"
                data-test="location-open"
              >
                {{ location.name }}
              </RouterLink>

              <p
                v-if="location.parent !== null"
                class="pb-1 text-sm break-words text-ink-muted"
                data-test="location-path"
              >
                {{ t('locations.path', { parent: location.parent.name, name: location.name }) }}
              </p>
            </div>
          </div>

          <div class="flex items-center gap-1.5">
            <span class="sr-only">{{ t('locations.stockLabel') }}</span>
            <span
              class="text-sm text-ink-muted tabular-nums"
              data-test="location-stock"
            >{{ stockWord(location) }}</span>
          </div>

          <div class="flex items-center gap-1.5">
            <span class="sr-only">{{ t('locations.notifyLabel') }}</span>
            <span
              class="text-sm text-ink-muted"
              data-test="location-notify"
            >{{ notifyWord(location) }}</span>
          </div>

          <div class="ml-auto flex items-center gap-2 lg:ml-0 lg:justify-end">
            <RouterLink
              :to="{ name: 'location-edit', params: { id: location.id } }"
              class="inline-flex min-h-11 items-center rounded-control border border-line-strong px-3 text-sm font-medium text-ink-strong hover:bg-surface-muted"
              data-test="location-edit"
            >
              {{ t('common.edit') }}
            </RouterLink>
            <button
              type="button"
              class="inline-flex min-h-11 items-center rounded-control px-3 text-sm font-medium text-danger-strong hover:bg-danger-surface"
              :aria-label="t('locations.deleteLabel', { name: location.name })"
              data-test="location-delete"
              @click="askDelete(location)"
            >
              {{ t('common.delete') }}
            </button>
          </div>
        </li>
      </ul>
    </div>

    <div
      v-if="isEmpty"
      class="mt-4 rounded-container border border-line bg-surface-raised px-6 py-12 text-center"
      data-test="locations-empty"
    >
      <p class="text-base font-semibold text-ink-strong">
        {{ t('locations.emptyTitle') }}
      </p>
      <p class="mt-1 text-sm text-ink-subtle">
        {{ t('locations.emptyBody') }}
      </p>
      <RouterLink
        :to="{ name: 'location-new' }"
        class="mt-4 inline-flex min-h-11 items-center rounded-control bg-accent px-4 py-2 text-sm font-semibold text-on-accent hover:bg-accent-strong"
      >
        {{ t('locations.new') }}
      </RouterLink>
    </div>

    <div
      v-if="isNoResults"
      class="mt-4 rounded-container border border-line bg-surface-raised px-6 py-12 text-center"
      data-test="locations-no-results"
    >
      <p class="text-base font-semibold text-ink-strong">
        {{ t('locations.noMatches') }}
      </p>
    </div>

    <div
      v-if="!loading && (cursors.prev !== undefined || cursors.next !== undefined)"
      class="mt-4 flex items-center justify-end gap-2 text-sm text-ink-muted"
    >
      <button
        type="button"
        class="inline-flex min-h-11 items-center rounded-control border border-line-strong bg-surface px-4 font-medium disabled:opacity-40"
        :disabled="cursors.prev === undefined"
        data-test="locations-previous"
        @click="goTo(cursors.prev)"
      >
        {{ t('common.previous') }}
      </button>
      <button
        type="button"
        class="inline-flex min-h-11 items-center rounded-control border border-line-strong bg-surface px-4 font-medium disabled:opacity-40"
        :disabled="cursors.next === undefined"
        data-test="locations-next"
        @click="goTo(cursors.next)"
      >
        {{ t('common.next') }}
      </button>
    </div>

    <ConfirmDialog
      :open="dialog !== null"
      :title="dialogTitle"
      :body="dialogBody"
      :confirm-label="blocked ? undefined : t('common.delete')"
      :cancel-label="t('common.cancel')"
      @confirm="confirmDelete"
      @cancel="dialog = null"
    >
      <template
        v-if="blocked && pendingLocation !== undefined"
        #body
      >
        <RouterLink
          :to="{ name: 'items', query: { location: pendingLocation.id } }"
          class="mt-3 inline-flex min-h-11 items-center rounded-control border border-line-strong px-4 font-semibold text-ink-strong hover:bg-surface-muted"
          data-test="location-see-batches"
        >
          {{ t('locations.seeItsBatches') }}
        </RouterLink>
      </template>
    </ConfirmDialog>
  </section>
</template>
