<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue';
import { useI18n } from 'vue-i18n';
import { RouterLink, useRoute, useRouter } from 'vue-router';

import {
  deleteEach,
  deleteItem,
  listItems,
  listLocations,
  listTags,
  type DeleteOutcome,
  type Item,
  type ItemSort,
  type Location,
  type Tag,
} from '../api';
import {
  createCollection,
  readCollectionState,
  writeCollectionState,
  type CollectionState,
  type SortOrder,
} from '../collection';
import ItemRow from '../components/ItemRow.vue';
import ConfirmDialog from '../components/ConfirmDialog.vue';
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

/** What the URL named when the screen opened: search, order, filters and page. */
const initial = readCollectionState(route.query, URL_RULES);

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
} = createCollection<Item, ItemSort>({
  read: listItems,
  initialSort: 'name',
  initial,
  messageOf: (cause) => t(errorMessageKey(cause)),
  onChange: (state) => writeURL(state),
  onPage: (cursor) => writeURL(currentState(), cursor),
});

const locations = ref<Location[]>([]);
const tags = ref<Tag[]>([]);
const selecting = ref(false);

/** The order the one control shows, in the API's spelling. */
const order = computed<SortOrder<ItemSort>>(() =>
  descending.value ? `-${sort.value}` : sort.value,
);

const selectionCount = computed(() => selected.value.length);

interface AppliedFilter {
  readonly name: (typeof FILTER_PARAMS)[number];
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

/** The collection this screen is showing, without its cursor. */
function currentState(): CollectionState<ItemSort> {
  return {
    q: search.value.trim(),
    sort: sort.value,
    desc: descending.value,
    filters: { ...filters.value },
  };
}

/** One URL query as a comparable string, with its keys and values ordered. */
function queryKey(query: Readonly<Record<string, unknown>>): string {
  const pairs: [string, string][] = [];

  for (const [name, value] of Object.entries(query)) {
    if (typeof value === 'string') {
      pairs.push([name, value]);
    } else if (Array.isArray(value)) {
      for (const item of value) {
        if (typeof item === 'string') {
          pairs.push([name, item]);
        }
      }
    }
  }

  return pairs
    .map(([name, value]) => `${encodeURIComponent(name)}=${encodeURIComponent(value)}`)
    .sort()
    .join('&');
}

// The last query this screen wrote, so two state changes in one tick do not
// queue two identical navigations before the route catches up.
let lastWritten = '';

/**
 * Puts the collection in the URL. A change to what the collection is — the
 * search, the order, a filter — replaces the entry, so Back does not walk
 * through keystrokes; reading another page pushes one, so Back returns to the
 * page it left (ADR 0004 §9).
 */
function writeURL(state: CollectionState<ItemSort>, cursor?: string): void {
  const query = writeCollectionState({ ...state, ...(cursor === undefined ? {} : { cursor }) });
  const key = queryKey(query);
  if (key === lastWritten || key === queryKey(route.query)) {
    return;
  }

  lastWritten = key;
  void (cursor === undefined
    ? router.replace({ query })
    : router.push({ query }));
}

/** Adopts a URL the browser moved to — Back, Forward or a pasted address. */
watch(
  () => route.query,
  (query) => {
    // This screen's own write is already in the collection; anything else —
    // Back, Forward, a pasted address — is a state to adopt.
    const key = queryKey(query);
    if (key === lastWritten) {
      return;
    }

    lastWritten = '';
    applyState(readCollectionState(query, URL_RULES));
  },
  { deep: true },
);

onMounted(() => {
  applyState(initial);

  // The URL is canonicalized once: the legacy `dir` the Android digest writes
  // is folded into `sort`, and never forwarded to the API.
  const canonical = writeCollectionState(initial);
  if (queryKey(route.query) !== queryKey(canonical)) {
    lastWritten = queryKey(canonical);
    void router.replace({ query: canonical });
  }

  void loadFilterChoices();
});

onBeforeUnmount(dispose);

/** The two filter selects read endpoints that already exist (ADR 0004 §8). */
async function loadFilterChoices(): Promise<void> {
  try {
    const [page, names] = await Promise.all([listLocations({ limit: 100 }), listTags()]);
    locations.value = page.items;
    tags.value = names;
  } catch {
    // The list is still usable: an applied filter keeps its chip and answers
    // the page it asked for, and the selects simply offer no suggestion.
  }
}

/** The value a select fired its change with; anything else names nothing. */
function selectedValue(event: Event): string {
  const target: unknown = event.target;

  if (typeof target === 'object' && target !== null && 'value' in target) {
    const value = target.value;
    return typeof value === 'string' ? value : '';
  }

  return '';
}

function onSort(event: Event): void {
  const value = selectedValue(event);
  const option = sortOptions.value.find((candidate) => candidate.value === value);
  if (option !== undefined) {
    setSort(option.value);
  }
}

function onFilter(name: (typeof FILTER_PARAMS)[number], event: Event): void {
  setFilter(name, selectedValue(event));
}

/** A no-results page still offers to stop asking: the filters go as a group. */
function clearFilters(): void {
  const next: CollectionState<ItemSort> = { ...currentState(), filters: {} };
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
      <div class="flex flex-wrap items-center gap-2">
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

        <!-- Below 1024 px the order and the two filters are one disclosure. -->
        <details class="relative w-full sm:w-auto lg:hidden">
          <summary
            class="flex min-h-11 cursor-pointer list-none items-center rounded-control border border-line-strong bg-surface-raised px-3 text-sm font-semibold text-ink-strong hover:bg-surface-muted"
            data-test="items-filters-toggle"
          >
            {{ t('items.filtersCount', { count: appliedFilters.length }) }}
          </summary>

          <div class="mt-2 flex flex-col gap-3 rounded-container border border-line bg-surface-raised p-3">
            <label class="flex flex-col gap-1 text-sm font-medium text-ink-strong">
              {{ t('items.sortLabel') }}
              <select
                :value="order"
                class="min-h-11 rounded-control border border-line-strong bg-surface px-3 text-sm font-normal"
                data-test="items-sort"
                @change="onSort"
              >
                <option
                  v-for="option in sortOptions"
                  :key="option.value"
                  :value="option.value"
                >
                  {{ option.label }}
                </option>
              </select>
            </label>

            <label class="flex flex-col gap-1 text-sm font-medium text-ink-strong">
              {{ t('items.locationFilter') }}
              <select
                :value="filters.location ?? ''"
                class="min-h-11 rounded-control border border-line-strong bg-surface px-3 text-sm font-normal"
                data-test="items-location-filter"
                @change="onFilter('location', $event)"
              >
                <option value="">
                  {{ t('items.allLocations') }}
                </option>
                <option
                  v-for="location in locations"
                  :key="location.id"
                  :value="location.id"
                >
                  {{ location.name }}
                </option>
              </select>
            </label>

            <label class="flex flex-col gap-1 text-sm font-medium text-ink-strong">
              {{ t('items.tagFilter') }}
              <select
                :value="filters.tag ?? ''"
                class="min-h-11 rounded-control border border-line-strong bg-surface px-3 text-sm font-normal"
                data-test="items-tag-filter"
                @change="onFilter('tag', $event)"
              >
                <option value="">
                  {{ t('items.allTags') }}
                </option>
                <option
                  v-for="tag in tags"
                  :key="tag.id"
                  :value="tag.name"
                >
                  {{ tag.name }}
                </option>
              </select>
            </label>
          </div>
        </details>

        <!-- From 1024 px the order and the filters are inline. -->
        <div class="hidden items-center gap-2 lg:flex">
          <label
            for="items-sort-inline"
            class="sr-only"
          >
            {{ t('items.sortLabel') }}
          </label>
          <select
            id="items-sort-inline"
            :value="order"
            class="min-h-11 rounded-control border border-line-strong bg-surface-raised px-3 text-sm"
            data-test="items-sort"
            @change="onSort"
          >
            <option
              v-for="option in sortOptions"
              :key="option.value"
              :value="option.value"
            >
              {{ option.label }}
            </option>
          </select>

          <label
            for="items-location-inline"
            class="sr-only"
          >
            {{ t('items.locationFilter') }}
          </label>
          <select
            id="items-location-inline"
            :value="filters.location ?? ''"
            class="min-h-11 rounded-control border border-line-strong bg-surface-raised px-3 text-sm"
            data-test="items-location-filter"
            @change="onFilter('location', $event)"
          >
            <option value="">
              {{ t('items.allLocations') }}
            </option>
            <option
              v-for="location in locations"
              :key="location.id"
              :value="location.id"
            >
              {{ location.name }}
            </option>
          </select>

          <label
            for="items-tag-inline"
            class="sr-only"
          >
            {{ t('items.tagFilter') }}
          </label>
          <select
            id="items-tag-inline"
            :value="filters.tag ?? ''"
            class="min-h-11 rounded-control border border-line-strong bg-surface-raised px-3 text-sm"
            data-test="items-tag-filter"
            @change="onFilter('tag', $event)"
          >
            <option value="">
              {{ t('items.allTags') }}
            </option>
            <option
              v-for="tag in tags"
              :key="tag.id"
              :value="tag.name"
            >
              {{ tag.name }}
            </option>
          </select>
        </div>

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

    <p
      v-if="staleCursor"
      class="mt-4 rounded-container bg-warn-surface px-4 py-3 text-sm text-warn-ink-strong"
      role="status"
      data-test="items-stale-cursor"
    >
      {{ t('items.staleCursor') }}
    </p>

    <div
      v-if="selecting"
      class="mt-4 flex flex-wrap items-center gap-3 rounded-container border border-line bg-surface-muted px-4 py-2"
      role="status"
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
    </div>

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

    <p
      v-if="loading"
      class="mt-4 text-sm text-ink-subtle"
      role="status"
      data-test="items-loading"
    >
      {{ t('items.loadingRows') }}
    </p>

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
