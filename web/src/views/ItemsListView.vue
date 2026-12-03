<script setup lang="ts">
import { onBeforeUnmount, onMounted, reactive, ref } from 'vue';
import { useI18n } from 'vue-i18n';
import { RouterLink } from 'vue-router';

import {
  deleteEach,
  deleteItem,
  listItems,
  type DeleteOutcome,
  type Item,
  type ItemSort,
} from '../api';
import { createCollection } from '../collection';
import ConfirmDialog from '../components/ConfirmDialog.vue';
import { errorMessageKey } from '../errorMessages';
import { formatDate } from '../format';
import { pushToast } from '../toast';

const { t } = useI18n();

/**
 * The paged collection: the rows, the cursors either side, the debounced
 * filter, the sort and the selection. The screen keeps its markup and rules.
 */
const {
  rows,
  loading,
  failure,
  cursors,
  search,
  selected,
  allSelected,
  load,
  sortBy,
  sortMark,
  goTo,
  toggleAll,
  toggleOne,
  dispose,
} = createCollection<Item, ItemSort>({
  read: listItems,
  initialSort: 'name',
  messageOf: (cause) => t(errorMessageKey(cause)),
});

onMounted(load);
onBeforeUnmount(dispose);

const columns = reactive({
  description: false,
  tags: false,
  barcode: false,
  created: false,
  updated: false,
});

type PendingDelete = { kind: 'single'; id: string } | { kind: 'bulk' };
const pendingDelete = ref<PendingDelete | null>(null);

function askDelete(item: Item): void {
  pendingDelete.value = { kind: 'single', id: item.id };
}

function askBulkDelete(): void {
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
      await deleteItem(pending.id);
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
</script>

<template>
  <section>
    <div class="flex flex-wrap items-center justify-between gap-3">
      <h1 class="text-2xl font-semibold tracking-tight">
        {{ t('items.title') }}
      </h1>
      <RouterLink
        :to="{ name: 'item-new' }"
        class="inline-flex items-center gap-2 rounded-lg bg-accent px-4 py-2 text-sm font-semibold text-on-accent hover:bg-accent-strong"
        data-test="new-item"
      >
        <svg
          class="size-4"
          viewBox="0 0 20 20"
          fill="currentColor"
          aria-hidden="true"
        >
          <path
            d="M10.75 4.75a.75.75 0 0 0-1.5 0v4.5h-4.5a.75.75 0 0 0 0 1.5h4.5v4.5a.75.75 0 0 0 1.5 0v-4.5h4.5a.75.75 0 0 0 0-1.5h-4.5v-4.5Z"
          />
        </svg>
        {{ t('items.new') }}
      </RouterLink>
    </div>

    <div class="mt-5 flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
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
        class="w-full rounded-lg border border-line-strong bg-surface px-3 py-2 text-sm focus:border-accent-focus focus:outline-none sm:max-w-sm"
        data-test="items-search"
      >

      <div class="flex items-center gap-2">
        <details class="relative">
          <summary
            class="cursor-pointer list-none rounded-lg border border-line-strong bg-surface px-3 py-2 text-sm font-medium text-ink-strong hover:bg-surface-sunken"
          >
            {{ t('common.columns') }}
          </summary>
          <div
            class="absolute right-0 z-20 mt-1 w-48 rounded-lg border border-line bg-surface-raised py-2 shadow-lg"
          >
            <label class="flex items-center gap-2 px-3 py-1.5 text-sm">
              <input
                v-model="columns.description"
                type="checkbox"
                class="rounded border-line-strong"
              >
              {{ t('common.description') }}
            </label>
            <label class="flex items-center gap-2 px-3 py-1.5 text-sm">
              <input
                v-model="columns.tags"
                type="checkbox"
                class="rounded border-line-strong"
              >
              {{ t('common.tags') }}
            </label>
            <label class="flex items-center gap-2 px-3 py-1.5 text-sm">
              <input
                v-model="columns.barcode"
                type="checkbox"
                class="rounded border-line-strong"
              >
              {{ t('common.barcode') }}
            </label>
            <label class="flex items-center gap-2 px-3 py-1.5 text-sm">
              <input
                v-model="columns.created"
                type="checkbox"
                class="rounded border-line-strong"
              >
              {{ t('common.created') }}
            </label>
            <label class="flex items-center gap-2 px-3 py-1.5 text-sm">
              <input
                v-model="columns.updated"
                type="checkbox"
                class="rounded border-line-strong"
              >
              {{ t('common.updated') }}
            </label>
          </div>
        </details>

        <button
          v-if="selected.length > 0"
          type="button"
          class="rounded-lg bg-danger px-3 py-2 text-sm font-semibold text-on-danger hover:bg-danger-strong"
          data-test="bulk-delete"
          @click="askBulkDelete"
        >
          {{ t('items.bulkDelete') }} ({{ selected.length }})
        </button>
      </div>
    </div>

    <p
      v-if="failure"
      class="mt-4 rounded-lg bg-danger-surface px-4 py-3 text-sm text-danger-strong"
      role="alert"
      data-test="items-error"
    >
      {{ failure }}
    </p>

    <div
      v-if="!loading && rows.length > 0"
      class="mt-4 overflow-x-auto rounded-xl border border-line bg-surface-raised"
    >
      <table class="min-w-full divide-y divide-line text-sm">
        <thead class="bg-surface-sunken">
          <tr>
            <th class="w-10 px-3 py-3 text-left">
              <label
                for="select-all-items"
                class="sr-only"
              >
                {{ t('items.selectAll') }}
              </label>
              <input
                id="select-all-items"
                type="checkbox"
                class="rounded border-line-strong"
                :checked="allSelected"
                @change="toggleAll"
              >
            </th>
            <th class="px-3 py-3 text-left font-semibold text-ink-muted">
              <button
                type="button"
                class="inline-flex items-center gap-1"
                data-test="sort-name"
                @click="sortBy('name')"
              >
                {{ t('common.name') }} {{ sortMark('name') }}
              </button>
            </th>
            <th class="px-3 py-3 text-left font-semibold text-ink-muted">
              <button
                type="button"
                class="inline-flex items-center gap-1"
                @click="sortBy('quantity')"
              >
                {{ t('common.quantity') }} {{ sortMark('quantity') }}
              </button>
            </th>
            <th class="px-3 py-3 text-left font-semibold text-ink-muted">
              <button
                type="button"
                class="inline-flex items-center gap-1"
                @click="sortBy('earliest_expiration')"
              >
                {{ t('items.firstBatchExpiration') }} {{ sortMark('earliest_expiration') }}
              </button>
            </th>
            <th
              v-if="columns.description"
              class="px-3 py-3 text-left font-semibold text-ink-muted"
            >
              {{ t('common.description') }}
            </th>
            <th
              v-if="columns.tags"
              class="px-3 py-3 text-left font-semibold text-ink-muted"
            >
              {{ t('common.tags') }}
            </th>
            <th
              v-if="columns.barcode"
              class="px-3 py-3 text-left font-semibold text-ink-muted"
            >
              {{ t('common.barcode') }}
            </th>
            <th
              v-if="columns.created"
              class="px-3 py-3 text-left font-semibold text-ink-muted"
            >
              <button
                type="button"
                class="inline-flex items-center gap-1"
                @click="sortBy('created_at')"
              >
                {{ t('common.created') }} {{ sortMark('created_at') }}
              </button>
            </th>
            <th
              v-if="columns.updated"
              class="px-3 py-3 text-left font-semibold text-ink-muted"
            >
              <button
                type="button"
                class="inline-flex items-center gap-1"
                @click="sortBy('updated_at')"
              >
                {{ t('common.updated') }} {{ sortMark('updated_at') }}
              </button>
            </th>
            <th class="px-3 py-3 text-right font-semibold text-ink-muted">
              {{ t('common.actions') }}
            </th>
          </tr>
        </thead>

        <tbody class="divide-y divide-line-muted">
          <tr
            v-for="item in rows"
            :key="item.id"
            class="hover:bg-surface-sunken"
            data-test="item-row"
          >
            <td class="px-3 py-3">
              <input
                type="checkbox"
                class="rounded border-line-strong"
                :checked="selected.includes(item.id)"
                :aria-label="item.name"
                @change="toggleOne(item.id)"
              >
            </td>
            <td class="px-3 py-3 font-medium">
              <RouterLink
                :to="{ name: 'item-edit', params: { id: item.id } }"
                class="text-accent hover:underline"
              >
                {{ item.name }}
              </RouterLink>
            </td>
            <td class="px-3 py-3 tabular-nums">
              {{ item.quantity }}
            </td>
            <td class="px-3 py-3 whitespace-nowrap">
              {{ formatDate(item.earliest_expiration) }}
            </td>
            <td
              v-if="columns.description"
              class="max-w-64 truncate px-3 py-3 text-ink-muted"
            >
              {{ item.description }}
            </td>
            <td
              v-if="columns.tags"
              class="px-3 py-3"
            >
              <span class="flex flex-wrap gap-1">
                <span
                  v-for="tag in item.tags"
                  :key="tag"
                  class="rounded-full bg-accent-surface px-2 py-0.5 text-xs font-medium text-accent-strong"
                >
                  {{ tag }}
                </span>
              </span>
            </td>
            <td
              v-if="columns.barcode"
              class="px-3 py-3 whitespace-nowrap text-ink-muted"
            >
              {{ item.barcode }}
            </td>
            <td
              v-if="columns.created"
              class="px-3 py-3 whitespace-nowrap"
            >
              {{ formatDate(item.created_at) }}
            </td>
            <td
              v-if="columns.updated"
              class="px-3 py-3 whitespace-nowrap"
            >
              {{ formatDate(item.updated_at) }}
            </td>
            <td class="px-3 py-3">
              <div class="flex justify-end gap-2">
                <RouterLink
                  :to="{ name: 'item-edit', params: { id: item.id } }"
                  class="rounded px-2 py-1 text-xs font-medium text-ink-muted hover:bg-surface-muted"
                >
                  {{ t('common.edit') }}
                </RouterLink>
                <button
                  type="button"
                  class="rounded px-2 py-1 text-xs font-medium text-danger-strong hover:bg-danger-surface"
                  @click="askDelete(item)"
                >
                  {{ t('common.delete') }}
                </button>
              </div>
            </td>
          </tr>
        </tbody>
      </table>
    </div>

    <p
      v-if="loading"
      class="mt-4 text-sm text-ink-subtle"
    >
      {{ t('common.loading') }}
    </p>

    <div
      v-else-if="failure === '' && rows.length === 0"
      class="mt-4 rounded-xl border border-dashed border-line-strong bg-surface p-10 text-center"
      data-test="items-empty"
    >
      <template v-if="search.trim() !== ''">
        <p class="font-medium text-ink-strong">
          {{ t('items.noMatches') }}
        </p>
      </template>
      <template v-else>
        <p class="font-medium text-ink-strong">
          {{ t('items.emptyTitle') }}
        </p>
        <p class="mt-1 text-sm text-ink-subtle">
          {{ t('items.emptyBody') }}
        </p>
        <RouterLink
          :to="{ name: 'item-new' }"
          class="mt-4 inline-flex rounded-lg bg-accent px-4 py-2 text-sm font-semibold text-on-accent hover:bg-accent-strong"
        >
          {{ t('items.new') }}
        </RouterLink>
      </template>
    </div>

    <div
      v-if="!loading && (cursors.prev !== undefined || cursors.next !== undefined)"
      class="mt-4 flex items-center justify-end text-sm text-ink-muted"
    >
      <div class="flex gap-2">
        <button
          type="button"
          class="rounded-lg border border-line-strong bg-surface px-3 py-1.5 font-medium disabled:opacity-40"
          :disabled="cursors.prev === undefined"
          data-test="items-previous"
          @click="goTo(cursors.prev)"
        >
          {{ t('common.previous') }}
        </button>
        <button
          type="button"
          class="rounded-lg border border-line-strong bg-surface px-3 py-1.5 font-medium disabled:opacity-40"
          :disabled="cursors.next === undefined"
          data-test="items-next"
          @click="goTo(cursors.next)"
        >
          {{ t('common.next') }}
        </button>
      </div>
    </div>

    <ConfirmDialog
      :open="pendingDelete !== null"
      :title="pendingDelete?.kind === 'bulk' ? t('items.bulkDeleteTitle') : t('items.deleteTitle')"
      :body="pendingDelete?.kind === 'bulk' ? t('items.bulkDeleteConfirm') : t('items.deleteConfirm')"
      :confirm-label="t('common.delete')"
      :cancel-label="t('common.cancel')"
      @confirm="confirmDelete"
      @cancel="pendingDelete = null"
    />
  </section>
</template>
