<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue';
import { useI18n } from 'vue-i18n';
import { RouterLink, useRoute, useRouter } from 'vue-router';

import {
  deleteEach,
  deleteItem,
  listEveryPage,
  listItems,
  listLocations,
  listTags,
  type DeleteOutcome,
  type Item,
  type ItemFilterName,
  type ItemSort,
  type Location,
  type Tag,
} from '../api';
import {
  createCollection,
  type CollectionState,
  type SortOrder,
} from '../collection';
import { useCollectionURL } from '../collectionURL';
import AppSelect from '../components/AppSelect.vue';
import ConfirmDialog from '../components/ConfirmDialog.vue';
import Disclosure from '../components/Disclosure.vue';
import ItemRow from '../components/ItemRow.vue';
import { errorMessageKey } from '../errorMessages';
import { pushToast } from '../toast';

const { t } = useI18n();
const route = useRoute();
const router = useRouter();

/** The three keys the one sort control offers, both directions (ADR 0004 §5). */
const SCREEN_SORTS: readonly ItemSort[] = ['name', 'quantity', 'earliest_expiration'];

/** The exact filters this screen names in its URL (ADR 0004 §8–9). */
const FILTER_PARAMS = ['location', 'tag'] as const;

const URL_RULES = {
  sorts: SCREEN_SORTS,
  initialSort: 'name' as const,
  filters: FILTER_PARAMS,
};

const sortOptions = computed<readonly { value: SortOrder<ItemSort>; label: string }[]>(() => [
  { value: 'name', label: t('items.sortNameAsc') },
  { value: '-name', label: t('items.sortNameDesc') },
  { value: 'earliest_expiration', label: t('items.sortExpiryAsc') },
  { value: '-earliest_expiration', label: t('items.sortExpiryDesc') },
  { value: 'quantity', label: t('items.sortQuantityAsc') },
  { value: '-quantity', label: t('items.sortQuantityDesc') },
]);

const {
  rows,
  loading,
  failure,
  cursors,
  search,
  sort,
  descending,
  filters,
  staleCursor,
  selected,
  load,
  setSort,
  setFilter,
  applyState,
  goTo,
  toggleOne,
  dispose,
} = createCollection<Item, ItemSort, ItemFilterName>({
  read: listItems,
  initialSort: 'name',
  messageOf: (cause) => t(errorMessageKey(cause)),
  onChange: (state) => writeURL(state),
  onPage: (cursor) => writeURL(currentState(), cursor),
});

/** The URL the screen opened at, adopted and canonicalized on mount (§9). */
const { write: writeURL, start: startURL } = useCollectionURL(
  route,
  router,
  URL_RULES,
  applyState,
);

const locations = ref<Location[]>([]);
const locationsFailure = ref('');
const tags = ref<Tag[]>([]);
const tagsFailure = ref('');
const selecting = ref(false);

/** Below 1024 px the order and the filters are one disclosure (ADR 0004 §7). */
const filtersOpen = ref(false);
const wide = ref(false);
let widthQuery: ReturnType<typeof window.matchMedia> | undefined;

/** The disclosure is forced open at the width where its controls are inline. */
const filtersShown = computed(() => wide.value || filtersOpen.value);

/** The order the one control shows, in the API's spelling. */
const order = computed<SortOrder<ItemSort>>(() =>
  descending.value ? `-${sort.value}` : sort.value,
);

const selectionCount = computed(() => selected.value.length);

interface AppliedFilter {
  readonly name: ItemFilterName;
  readonly value: string;
  readonly label: string;
}

const appliedFilters = computed<AppliedFilter[]>(() => {
  const applied: AppliedFilter[] = [];

  const location = filters.value.location;
  if (location !== undefined && location !== '') {
    applied.push({ name: 'location', value: location, label: locationLabel(location) });
  }

  const tag = filters.value.tag;
  if (tag !== undefined && tag !== '') {
    applied.push({ name: 'tag', value: tag, label: tag });
  }

  return applied;
});

/** A location the URL named may since have gone; the chip still names it. */
function locationLabel(id: string): string {
  return locations.value.find((location) => location.id === id)?.name ?? id;
}

const locationOptions = computed<readonly { value: string; label: string }[]>(() => {
  const options = [
    { value: '', label: t('items.allLocations') },
    ...locations.value.map((location) => ({ value: location.id, label: location.name })),
  ];

  // A filter that has gone still says what was asked for, and clearing it is
  // choosing All again (ADR 0004 §8).
  const applied = filters.value.location;
  if (applied !== undefined && applied !== '' && !options.some((option) => option.value === applied)) {
    options.push({ value: applied, label: applied });
  }

  return options;
});

const tagOptions = computed<readonly { value: string; label: string }[]>(() => {
  const options = [
    { value: '', label: t('items.allTags') },
    ...tags.value.map((tag) => ({ value: tag.name, label: tag.name })),
  ];

  const applied = filters.value.tag;
  if (applied !== undefined && applied !== '' && !options.some((option) => option.value === applied)) {
    options.push({ value: applied, label: applied });
  }

  return options;
});

/** The collection this screen is showing, without its cursor. */
function currentState(): CollectionState<ItemSort, ItemFilterName> {
  return {
    q: search.value.trim(),
    sort: sort.value,
    desc: descending.value,
    filters: { ...filters.value },
  };
}

onMounted(() => {
  // Adopts the URL the screen opened at and folds the legacy `dir` the Android
  // digest writes into `sort`, never forwarding it to the API.
  startURL();

  // The one set of controls is inline from 1024 px; below it the disclosure
  // owns whether it is open.
  if (typeof window.matchMedia === 'function') {
    widthQuery = window.matchMedia('(min-width: 1024px)');
    wide.value = widthQuery.matches;
    widthQuery.addEventListener('change', onWidthChange);
  }

  void loadFilterChoices();
});

onBeforeUnmount(() => {
  widthQuery?.removeEventListener('change', onWidthChange);
  dispose();
});

function onWidthChange(event: { matches: boolean }): void {
  wide.value = event.matches;
}

/**
 * The two filter selects read endpoints that already exist (ADR 0004 §8), each
 * on its own: one failing must not throw away the other's choices, and each
 * failing one names itself and offers its own retry.
 */
async function loadLocationChoices(): Promise<void> {
  locationsFailure.value = '';
  try {
    // A household may have more locations than one page, and the select needs
    // every one of them.
    locations.value = await listEveryPage((cursor) => listLocations({ limit: 100, cursor }));
  } catch (error) {
    locationsFailure.value = t(errorMessageKey(error));
  }
}

async function loadTagChoices(): Promise<void> {
  tagsFailure.value = '';
  try {
    tags.value = await listTags();
  } catch (error) {
    tagsFailure.value = t(errorMessageKey(error));
  }
}

async function loadFilterChoices(): Promise<void> {
  await Promise.all([loadLocationChoices(), loadTagChoices()]);
}

/** One value from the order control, which offers exactly the six orders. */
function onSort(value: string): void {
  const option = sortOptions.value.find((candidate) => candidate.value === value);
  if (option !== undefined) {
    setSort(option.value);
  }
}

function onLocation(value: string): void {
  setFilter('location', value);
}

function onTag(value: string): void {
  setFilter('tag', value);
}

/** A no-results page still offers to stop asking: the filters go as a group. */
function clearFilters(): void {
  const next: CollectionState<ItemSort, ItemFilterName> = { ...currentState(), filters: {} };
  applyState({ ...next, cursor: undefined });
  writeURL(next);
}

function toggleMode(): void {
  selecting.value = !selecting.value;
  if (!selecting.value) {
    selected.value = [];
  }
}

type PendingDelete = { kind: 'single'; item: Item } | { kind: 'bulk' };
const pendingDelete = ref<PendingDelete | null>(null);

const deleteTitle = computed(() => {
  const pending = pendingDelete.value;
  if (pending?.kind === 'single') {
    return t('items.deleteTitleName', { name: pending.item.name });
  }

  return t('items.bulkDeleteTitle');
});

const deleteBody = computed(() => {
  const pending = pendingDelete.value;
  if (pending?.kind === 'single') {
    return t('items.deleteConfirmName', {
      name: pending.item.name,
      count: pending.item.batch_count,
    });
  }

  return t('items.bulkDeleteConfirmCount', { count: selectionCount.value });
});

function askDelete(item: Item): void {
  pendingDelete.value = { kind: 'single', item };
}

function askBulkDelete(): void {
  if (selectionCount.value === 0) {
    return;
  }
  pendingDelete.value = { kind: 'bulk' };
}

async function confirmDelete(): Promise<void> {
  const pending = pendingDelete.value;
  if (pending === null) {
    return;
  }
  pendingDelete.value = null;

  try {
    if (pending.kind === 'single') {
      await deleteItem(pending.item.id);
      pushToast({ level: 'success', title: t('items.deleted') });
    } else {
      const chosen = rows.value.filter((item) => selected.value.includes(item.id));
      selected.value = [];
      if (chosen.length > 0) {
        reportBulkOutcome(await deleteEach(chosen, deleteItem));
      }
    }
    await load();
  } catch (error) {
    pushToast({ level: 'error', title: t(errorMessageKey(error)) });
  }
}

/**
 * Reports a per-row delete: the rows that went are gone either way, so the
 * message names the ones that did not rather than claiming nothing happened.
 */
function reportBulkOutcome(outcome: DeleteOutcome): void {
  if (outcome.failed.length === 0) {
    pushToast({ level: 'success', title: t('items.bulkDeleted') });
    return;
  }

  pushToast({
    level: 'error',
    title: t('items.bulkDeletePartial'),
    body: t('items.bulkDeleteFailedNames', {
      names: outcome.failed.map((row) => row.name).join(', '),
    }),
  });
}

/** The term and the filters a no-results page names. */
const noResults = computed(() => {
  const term = search.value.trim();
  const named = appliedFilters.value.map((filter) => filter.label).join(', ');

  if (term !== '' && named !== '') {
    return {
      title: t('items.noResultsBoth', { term }),
      detail: t('items.noResultsDetail', { filters: named }),
    };
  }
  if (term !== '') {
    return { title: t('items.noMatches'), detail: '' };
  }

  return { title: t('items.noResultsFilters'), detail: t('items.noResultsDetail', { filters: named }) };
});

const hasFilters = computed(() => appliedFilters.value.length > 0);
const hasSearch = computed(() => search.value.trim() !== '');
const isNoResults = computed(() => !loading.value && failure.value === '' && rows.value.length === 0 && (hasFilters.value || hasSearch.value));
const isEmpty = computed(() => !loading.value && failure.value === '' && rows.value.length === 0 && !isNoResults.value);
</script>

<template>
  <section>
    <div class="flex flex-wrap items-end justify-between gap-3">
      <h1 class="text-h1 font-[var(--weight-heading)] tracking-[var(--tracking-heading)]">
        {{ t('items.title') }}
      </h1>

      <div class="flex flex-wrap items-center gap-2">
        <RouterLink
          :to="{ name: 'item-new' }"
          class="inline-flex min-h-11 items-center gap-2 rounded-control bg-accent px-4 py-2 text-sm font-semibold text-on-accent hover:bg-accent-strong"
          data-test="new-item"
        >
          {{ t('items.new') }}
        </RouterLink>
        <RouterLink
          to="/quick-consume"
          class="inline-flex min-h-11 items-center rounded-control border border-line-strong bg-surface-raised px-4 py-2 text-sm font-semibold text-ink hover:bg-surface-muted"
          data-test="items-find-consume"
        >
          {{ t('items.findConsume') }}
        </RouterLink>
      </div>
    </div>

    <div class="mt-5 flex flex-col gap-3">
      <!-- `items-end`: the filter groups carry a label above their control, so
           the unlabelled search box and the Select button line up on the
           control's bottom edge instead of floating half a label higher. -->
      <div
        class="flex flex-wrap items-end gap-2"
        data-test="items-toolbar"
      >
        <label
          for="items-search"
          class="sr-only"
        >
          {{ t('items.searchPlaceholder') }}
        </label>
        <input
          id="items-search"
          v-model="search"
          type="search"
          :placeholder="t('items.searchPlaceholder')"
          class="min-h-11 w-full rounded-control border border-line-strong bg-surface px-3 text-sm focus:border-accent-focus focus:outline-none sm:max-w-sm"
          data-test="items-search"
        >

        <!-- One set of controls: behind a disclosure below 1024 px, inline above it. -->
        <Disclosure
          :label="t('items.filtersCount', { count: appliedFilters.length })"
          :open="filtersShown"
          trigger-test="items-filters-toggle"
          trigger-class="flex min-h-11 w-full items-center justify-center rounded-control border border-line-strong bg-surface-raised px-3 text-sm font-semibold text-ink-strong hover:bg-surface-muted sm:w-auto lg:hidden"
          panel-class="mt-2 flex w-full flex-col gap-3 rounded-container border border-line bg-surface-raised p-3 lg:mt-0 lg:w-auto lg:flex-row lg:items-end lg:border-0 lg:bg-transparent lg:p-0"
          @update:open="filtersOpen = $event"
        >
          <div class="flex flex-col gap-1 text-sm font-medium text-ink-strong lg:min-w-44">
            <span>{{ t('items.sortLabel') }}</span>
            <AppSelect
              :model-value="order"
              :label="t('items.sortLabel')"
              :options="sortOptions"
              trigger-test="items-sort"
              @update:model-value="onSort"
            />
          </div>

          <div class="flex flex-col gap-1 text-sm font-medium text-ink-strong lg:min-w-40">
            <span>{{ t('items.locationFilter') }}</span>
            <AppSelect
              :model-value="filters.location ?? ''"
              :label="t('items.locationFilter')"
              :options="locationOptions"
              :placeholder="t('items.allLocations')"
              trigger-test="items-location-filter"
              @update:model-value="onLocation"
            />
            <p
              v-if="locationsFailure"
              class="text-small text-danger-strong"
              data-test="items-locations-error"
            >
              {{ locationsFailure }}
              <button
                type="button"
                class="ml-1 min-h-11 font-semibold underline"
                data-test="items-locations-retry"
                @click="loadLocationChoices"
              >
                {{ t('common.retry') }}
              </button>
            </p>
          </div>

          <div class="flex flex-col gap-1 text-sm font-medium text-ink-strong lg:min-w-36">
            <span>{{ t('items.tagFilter') }}</span>
            <AppSelect
              :model-value="filters.tag ?? ''"
              :label="t('items.tagFilter')"
              :options="tagOptions"
              :placeholder="t('items.allTags')"
              trigger-test="items-tag-filter"
              @update:model-value="onTag"
            />
            <p
              v-if="tagsFailure"
              class="text-small text-danger-strong"
              data-test="items-tags-error"
            >
              {{ tagsFailure }}
              <button
                type="button"
                class="ml-1 min-h-11 font-semibold underline"
                data-test="items-tags-retry"
                @click="loadTagChoices"
              >
                {{ t('common.retry') }}
              </button>
            </p>
          </div>
        </Disclosure>

        <button
          type="button"
          class="ml-auto inline-flex min-h-11 items-center rounded-control border border-line-strong bg-surface-raised px-4 text-sm font-semibold text-ink-strong hover:bg-surface-muted"
          :aria-pressed="selecting"
          data-test="items-select-mode"
          @click="toggleMode"
        >
          {{ selecting ? t('common.cancel') : t('items.select') }}
        </button>
      </div>

      <ul
        v-if="appliedFilters.length > 0"
        class="flex flex-wrap gap-2 lg:hidden"
        data-test="items-chips"
      >
        <li
          v-for="filter in appliedFilters"
          :key="filter.name"
        >
          <button
            type="button"
            class="inline-flex min-h-11 items-center gap-1 rounded-full border border-line-strong bg-surface-raised px-3 text-sm font-medium text-ink-strong hover:bg-surface-muted"
            :aria-label="t('items.removeFilter', { filter: filter.label })"
            data-test="items-chip"
            @click="setFilter(filter.name, '')"
          >
            {{ filter.label }}
            <span aria-hidden="true">×</span>
          </button>
        </li>
      </ul>
    </div>

    <output
      v-if="staleCursor"
      id="items-stale-cursor"
      class="mt-4 block rounded-container bg-warn-surface px-4 py-3 text-sm text-warn-ink-strong"
      data-test="items-stale-cursor"
    >
      {{ t('items.staleCursor') }}
    </output>

    <output
      v-if="selecting"
      id="items-selection"
      class="mt-4 flex flex-wrap items-center gap-3 rounded-container border border-line bg-surface-muted px-4 py-2"
      data-test="items-selection"
    >
      <span class="text-sm font-medium text-ink-strong">
        {{ t('items.selectionCount', { count: selectionCount }) }}
      </span>
      <button
        type="button"
        class="inline-flex min-h-11 items-center rounded-control bg-danger px-3 text-sm font-semibold text-on-danger hover:bg-danger-strong disabled:opacity-40"
        :disabled="selectionCount === 0"
        data-test="items-bulk-delete"
        @click="askBulkDelete"
      >
        {{ t('items.bulkDelete') }}
      </button>
      <button
        type="button"
        class="inline-flex min-h-11 items-center rounded-control border border-line-strong bg-surface px-3 text-sm font-medium text-ink-strong hover:bg-surface-sunken"
        data-test="items-selection-cancel"
        @click="toggleMode"
      >
        {{ t('common.cancel') }}
      </button>
    </output>

    <p
      v-if="failure"
      class="mt-4 flex flex-wrap items-center gap-3 rounded-container bg-danger-surface px-4 py-3 text-sm text-danger-ink-strong"
      role="alert"
      data-test="items-error"
    >
      <span>{{ failure }}</span>
      <button
        type="button"
        class="min-h-11 rounded-control border border-danger-line-strong px-3 font-medium hover:bg-danger-surface-strong"
        data-test="items-retry"
        @click="load"
      >
        {{ t('common.retry') }}
      </button>
    </p>

    <output
      v-if="loading"
      id="items-loading"
      class="mt-4 block text-sm text-ink-subtle"
      data-test="items-loading"
    >
      {{ t('items.loadingRows') }}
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
        class="hidden bg-surface-sunken px-4 py-2 text-micro font-semibold tracking-[var(--tracking-label)] text-ink-muted uppercase lg:grid lg:grid-cols-[minmax(0,1fr)_4.5rem_11rem_5.5rem_auto] lg:gap-4"
        aria-hidden="true"
      >
        <span>{{ t('common.name') }} / {{ t('common.tags') }}</span>
        <span>{{ t('common.quantity') }}</span>
        <span>{{ t('items.firstExpiry') }}</span>
        <span>{{ t('items.batchesLabel') }}</span>
        <span class="text-right">{{ t('common.actions') }}</span>
      </div>

      <ul
        class="divide-y divide-line"
        data-test="items-list"
      >
        <ItemRow
          v-for="item in rows"
          :key="item.id"
          :item="item"
          :selecting="selecting"
          :selected="selected.includes(item.id)"
          @toggle="toggleOne"
          @delete="askDelete"
        />
      </ul>
    </div>

    <div
      v-if="isEmpty"
      class="mt-4 rounded-container border border-line bg-surface-raised px-6 py-12 text-center"
      data-test="items-empty"
    >
      <p class="text-base font-semibold text-ink-strong">
        {{ t('items.emptyTitle') }}
      </p>
      <p class="mt-1 text-sm text-ink-subtle">
        {{ t('items.emptyBody') }}
      </p>
      <RouterLink
        :to="{ name: 'item-new' }"
        class="mt-4 inline-flex min-h-11 items-center rounded-control bg-accent px-4 py-2 text-sm font-semibold text-on-accent hover:bg-accent-strong"
      >
        {{ t('items.new') }}
      </RouterLink>
    </div>

    <div
      v-if="isNoResults"
      class="mt-4 rounded-container border border-line bg-surface-raised px-6 py-12 text-center"
      data-test="items-no-results"
    >
      <p class="text-base font-semibold text-ink-strong">
        {{ noResults.title }}
      </p>
      <p
        v-if="noResults.detail !== ''"
        class="mt-1 text-sm text-ink-subtle"
      >
        {{ noResults.detail }}
      </p>
      <button
        v-if="hasFilters"
        type="button"
        class="mt-4 inline-flex min-h-11 items-center rounded-control border border-line-strong bg-surface px-4 py-2 text-sm font-semibold text-ink-strong hover:bg-surface-muted"
        data-test="items-clear-filters"
        @click="clearFilters"
      >
        {{ t('items.clearFilters') }}
      </button>
    </div>

    <div
      v-if="!loading && (cursors.prev !== undefined || cursors.next !== undefined)"
      class="mt-4 flex items-center justify-end gap-2 text-sm text-ink-muted"
    >
      <button
        type="button"
        class="inline-flex min-h-11 items-center rounded-control border border-line-strong bg-surface px-4 font-medium disabled:opacity-40"
        :disabled="cursors.prev === undefined"
        data-test="items-previous"
        @click="goTo(cursors.prev)"
      >
        {{ t('common.previous') }}
      </button>
      <button
        type="button"
        class="inline-flex min-h-11 items-center rounded-control border border-line-strong bg-surface px-4 font-medium disabled:opacity-40"
        :disabled="cursors.next === undefined"
        data-test="items-next"
        @click="goTo(cursors.next)"
      >
        {{ t('common.next') }}
      </button>
    </div>

    <ConfirmDialog
      :open="pendingDelete !== null"
      :title="deleteTitle"
      :body="deleteBody"
      :confirm-label="t('common.delete')"
      :cancel-label="t('common.cancel')"
      @confirm="confirmDelete"
      @cancel="pendingDelete = null"
    />
  </section>
</template>
