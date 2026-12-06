<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue';
import { useI18n } from 'vue-i18n';
import { useRoute, useRouter } from 'vue-router';

import {
  consumeBatch,
  searchItems,
  type SearchResult,
} from '../api';
import TodayBatchRow from '../components/TodayBatchRow.vue';
import { errorMessageKey, isProblem } from '../errorMessages';
import { pushToast } from '../toast';
import { rowKind, type TodayRow } from '../today';

const { t } = useI18n();
const route = useRoute();
const router = useRouter();

/** Reads the `?search=` value, which may be absent or repeated. */
function queryTerm(value: unknown): string {
  return typeof value === 'string' ? value : '';
}

/** Counts characters, not UTF-16 units, matching the server's rune count. */
function characters(term: string): number {
  return Array.from(term).length;
}

const heading = ref<{ focus: () => void } | null>(null);
const search = ref(queryTerm(route.query.search));
const results = ref<SearchResult[]>([]);
const loading = ref(false);
const failure = ref('');
/**
 * Batches with a consume in flight, one entry per row. A single id would let a
 * second row's request re-enable the first row while its request still runs.
 */
const consuming = ref(new Set<string>());

function isConsuming(id: string): boolean {
  return consuming.value.has(id);
}

const trimmed = computed(() => search.value.trim());
const canSearch = computed(() => characters(trimmed.value) >= 2);
const showEmpty = computed(
  () => canSearch.value && !loading.value && results.value.length === 0 && failure.value === '',
);

let debounceTimer: ReturnType<typeof setTimeout> | null = null;
let requestID = 0;
let applyingRoute = false;

function cancelDebounce(): void {
  if (debounceTimer !== null) {
    clearTimeout(debounceTimer);
    debounceTimer = null;
  }
}

/** One row per Batch, in the shape both consume surfaces draw. */
function rowsFor(result: SearchResult): TodayRow[] {
  return result.batches.map((batch) => ({
    id: batch.id,
    item: { id: result.id, name: result.name },
    location: batch.location,
    expiresAt: batch.expires_at,
    quantity: batch.quantity,
    kind: rowKind(batch.expires_at),
  }));
}

/** Runs one search and drops the answer when a newer one has started. */
async function runSearch(term: string): Promise<void> {
  const current = ++requestID;

  if (characters(term) < 2) {
    results.value = [];
    failure.value = '';
    loading.value = false;
    return;
  }

  loading.value = true;
  failure.value = '';

  try {
    const found = await searchItems(term);
    if (current === requestID) {
      results.value = found;
    }
  } catch (error) {
    if (current === requestID) {
      results.value = [];
      failure.value = t(errorMessageKey(error));
    }
  } finally {
    if (current === requestID) {
      loading.value = false;
    }
  }
}

/** Mirrors the trimmed term into `?search=`, dropping it when short. */
async function syncQuery(term: string): Promise<void> {
  if (queryTerm(route.query.search) === term) {
    return;
  }

  const next = { ...route.query };
  if (term === '') {
    delete next.search;
  } else {
    next.search = term;
  }
  await router.replace({ query: next });
}

function scheduleSearch(): void {
  cancelDebounce();
  debounceTimer = setTimeout(() => {
    debounceTimer = null;
    const term = canSearch.value ? trimmed.value : '';
    void syncQuery(term).then(() => runSearch(term));
  }, 200);
}

/** Back/forward changes the URL; load its term without another debounce. */
function applyRouteTerm(value: unknown): void {
  const term = queryTerm(value);
  if (term === trimmed.value) {
    return;
  }

  applyingRoute = true;
  search.value = term;
  void runSearch(term);
}

async function consume(row: TodayRow): Promise<void> {
  // A second request for the same Batch would consume two portions, not one.
  if (isConsuming(row.id)) {
    return;
  }
  consuming.value.add(row.id);

  try {
    await consumeBatch(row.id);
    pushToast({
      level: 'success',
      title: t('quickConsume.consumedTitle'),
      body: t('quickConsume.consumedBody', {
        item: row.item.name,
        location: row.location.name,
      }),
    });
  } catch (error) {
    if (isProblem(error, '/problems/batch-unavailable')) {
      pushToast({
        level: 'warning',
        title: t('quickConsume.unavailableTitle'),
        body: t('quickConsume.unavailableBody'),
      });
    } else {
      pushToast({ level: 'error', title: t(errorMessageKey(error)) });
    }
  } finally {
    consuming.value.delete(row.id);
  }

  await runSearch(trimmed.value);
}

watch(search, () => {
  if (applyingRoute) {
    applyingRoute = false;
    return;
  }
  scheduleSearch();
});

watch(() => route.query.search, applyRouteTerm);

onMounted(() => {
  // §6: a route change announces the heading, never silently a search field.
  void nextTick(() => heading.value?.focus());

  if (canSearch.value) {
    void runSearch(trimmed.value);
    return;
  }
  void syncQuery('');
});

onBeforeUnmount(cancelDebounce);
</script>

<template>
  <section>
    <h1
      ref="heading"
      tabindex="-1"
      class="text-2xl font-semibold tracking-tight focus:outline-none"
    >
      {{ t('quickConsume.title') }}
    </h1>

    <div class="mt-5 max-w-xl">
      <label
        for="quick-consume-search"
        class="sr-only"
      >
        {{ t('quickConsume.searchPlaceholder') }}
      </label>
      <div class="relative">
        <svg
          class="pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2 text-ink-faint"
          viewBox="0 0 20 20"
          fill="currentColor"
          aria-hidden="true"
        >
          <path
            fill-rule="evenodd"
            d="M9 3.5a5.5 5.5 0 1 0 0 11 5.5 5.5 0 0 0 0-11ZM2 9a7 7 0 1 1 12.452 4.391l3.328 3.329a.75.75 0 1 1-1.06 1.06l-3.329-3.328A7 7 0 0 1 2 9Z"
            clip-rule="evenodd"
          />
        </svg>
        <input
          id="quick-consume-search"
          v-model="search"
          type="search"
          autocomplete="off"
          :placeholder="t('quickConsume.searchPlaceholder')"
          class="w-full rounded-lg border border-line-strong bg-surface py-2 pr-3 pl-10 text-sm focus:border-accent-focus focus:outline-none"
          data-test="quick-consume-search"
        >
      </div>
      <p
        class="mt-2 text-xs text-ink-subtle"
        data-test="quick-consume-help"
      >
        {{ t('quickConsume.searchHelp') }}
      </p>
    </div>

    <p
      v-if="failure"
      class="mt-4 rounded-lg bg-danger-surface px-4 py-3 text-sm text-danger-strong"
      role="alert"
      data-test="quick-consume-error"
    >
      {{ failure }}
    </p>

    <p
      v-else-if="loading"
      class="mt-4 text-sm text-ink-subtle"
      data-test="quick-consume-loading"
    >
      {{ t('common.loading') }}
    </p>

    <div
      v-else-if="showEmpty"
      class="mt-4 rounded-xl border border-dashed border-line-strong bg-surface p-10 text-center"
      data-test="quick-consume-empty"
    >
      <p class="font-medium text-ink-strong">
        {{ t('quickConsume.emptyTitle') }}
      </p>
      <p class="mt-1 text-sm text-ink-subtle">
        {{ t('quickConsume.emptyBody') }}
      </p>
    </div>

    <div
      v-else-if="!canSearch"
      class="mt-4 rounded-xl border border-dashed border-line-strong bg-surface p-10 text-center"
      data-test="quick-consume-initial"
    >
      <p class="font-medium text-ink-strong">
        {{ t('quickConsume.initialTitle') }}
      </p>
      <p class="mt-1 text-sm text-ink-subtle">
        {{ t('quickConsume.initialBody') }}
      </p>
    </div>

    <ul
      v-else
      class="mt-4 space-y-4"
    >
      <li
        v-for="result in results"
        :key="result.id"
        class="rounded-xl border border-line bg-surface-raised"
        data-test="search-result"
        :data-item-id="result.id"
      >
        <h2
          class="px-4 pt-4 text-lg font-bold text-ink"
          data-test="result-name"
          :title="result.description"
        >
          {{ result.name }}
        </h2>

        <p
          v-if="result.batches.length === 0"
          class="px-4 py-3 text-sm text-ink-subtle"
        >
          {{ t('quickConsume.noBatches') }}
        </p>

        <ul
          v-else
          class="mt-2 divide-y divide-line"
        >
          <TodayBatchRow
            v-for="row in rowsFor(result)"
            :key="row.id"
            :row="row"
            :consuming="isConsuming(row.id)"
            @consume="consume"
          />
        </ul>
      </li>
    </ul>
  </section>
</template>
