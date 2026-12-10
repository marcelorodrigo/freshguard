<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue';
import { useI18n } from 'vue-i18n';
import { RouterLink, useRoute, useRouter } from 'vue-router';

import {
  deleteUser,
  listUsers,
  type User,
  type UserSort,
} from '../api';
import {
  createCollection,
  type CollectionState,
  type SortOrder,
} from '../collection';
import { useCollectionURL } from '../collectionURL';
import AppSelect from '../components/AppSelect.vue';
import ConfirmDialog from '../components/ConfirmDialog.vue';
import DataTable from '../components/DataTable.vue';
import type { TableColumn } from '../dataTable';
import { errorMessageKey, isProblem } from '../errorMessages';
import { session } from '../session';
import { pushToast } from '../toast';

const { t } = useI18n();
const route = useRoute();
const router = useRouter();

/** The four keys the one sort control offers, both directions (ADR 0007 §2). */
const SCREEN_SORTS: readonly UserSort[] = ['name', 'email', 'is_admin', 'created_at'];

const URL_RULES = {
  sorts: SCREEN_SORTS,
  initialSort: 'name' as const,
  filters: [] as const,
};

const sortOptions = computed<readonly { value: SortOrder<UserSort>; label: string }[]>(() => [
  { value: 'name', label: t('sort.nameAsc') },
  { value: '-name', label: t('sort.nameDesc') },
  { value: 'email', label: t('sort.emailAsc') },
  { value: '-email', label: t('sort.emailDesc') },
  { value: 'is_admin', label: t('sort.roleAsc') },
  { value: '-is_admin', label: t('sort.roleDesc') },
  { value: 'created_at', label: t('sort.createdAsc') },
  { value: '-created_at', label: t('sort.createdDesc') },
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
  load,
  setSort,
  applyState,
  goTo,
  dispose,
} = createCollection<User, UserSort>({
  read: listUsers,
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
function currentState(): CollectionState<UserSort> {
  return {
    q: search.value.trim(),
    sort: sort.value,
    desc: descending.value,
    filters: {},
  };
}

/** The order the one control shows, in the API's spelling. */
const order = computed<SortOrder<UserSort>>(() =>
  descending.value ? `-${sort.value}` : sort.value,
);

/** The table's columns (ADR 0009): Members keeps no selection mode. */
const tableColumns = computed<TableColumn[]>(() => [
  { label: t('common.name') },
  { label: t('common.email') },
  { label: t('common.role'), width: '9rem' },
  { label: t('common.actions'), width: '10rem', align: 'right' },
]);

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

const currentUserID = computed(() => session.user?.id ?? '');

/** Members keeps no selection: a household's member list is five rows (§3). */
type Dialog =
  | { kind: 'delete'; user: User }
  | { kind: 'blocked'; rule: 'self' | 'lastAdmin'; user: User };

const dialog = ref<Dialog | null>(null);

const blocked = computed(() => dialog.value?.kind === 'blocked');

const dialogTitle = computed(() => {
  const open = dialog.value;
  if (open === null) {
    return '';
  }

  return open.kind === 'blocked'
    ? t('users.deleteBlockedTitle')
    : t('users.deleteTitleName', { name: open.user.name });
});

const dialogBody = computed(() => {
  const open = dialog.value;
  if (open === null) {
    return '';
  }
  if (open.kind === 'blocked') {
    return open.rule === 'self' ? t('users.selfDeleteRule') : t('users.lastAdminRule');
  }

  return t('users.deleteConfirmName', { name: open.user.name });
});

/**
 * Delete is always a control (ADR 0007 §6): deleting yourself names the rule
 * instead of asking, and the last administrator is named when the API refuses.
 */
function askDelete(user: User): void {
  dialog.value = user.id === currentUserID.value
    ? { kind: 'blocked', rule: 'self', user }
    : { kind: 'delete', user };
}

async function confirmDelete(): Promise<void> {
  const open = dialog.value;
  if (open === null || open.kind === 'blocked') {
    return;
  }
  dialog.value = null;

  try {
    await deleteUser(open.user.id);
    pushToast({ level: 'success', title: t('users.deleted') });
  } catch (error) {
    if (dialog.value !== null) {
      // A newer confirmation owns the dialog; name the refusal without it.
      pushToast({ level: 'error', title: t(errorMessageKey(error)) });
    } else if (isProblem(error, '/problems/last-admin')) {
      dialog.value = { kind: 'blocked', rule: 'lastAdmin', user: open.user };
    } else if (isProblem(error, '/problems/cannot-delete-self')) {
      dialog.value = { kind: 'blocked', rule: 'self', user: open.user };
    } else {
      pushToast({ level: 'error', title: t(errorMessageKey(error)) });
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
        {{ t('users.title') }}
      </h1>

      <RouterLink
        :to="{ name: 'user-new' }"
        class="inline-flex min-h-11 items-center gap-2 rounded-control bg-accent px-4 py-2 text-sm font-semibold text-on-accent hover:bg-accent-strong"
        data-test="new-user"
      >
        {{ t('users.new') }}
      </RouterLink>
    </div>

    <div
      class="mt-5 flex flex-wrap items-end gap-2"
      data-test="users-toolbar"
    >
      <label
        for="users-search"
        class="sr-only"
      >
        {{ t('users.searchPlaceholder') }}
      </label>
      <input
        id="users-search"
        v-model="search"
        type="search"
        :placeholder="t('users.searchPlaceholder')"
        class="min-h-11 w-full rounded-control border border-line-strong bg-surface px-3 text-sm focus:border-accent-focus focus:outline-none sm:max-w-sm"
        data-test="users-search"
      >

      <div class="flex flex-col gap-1 text-sm font-medium text-ink-strong sm:min-w-52">
        <span>{{ t('sort.label') }}</span>
        <AppSelect
          :model-value="order"
          :label="t('sort.label')"
          :options="sortOptions"
          trigger-test="users-sort"
          @update:model-value="onSort"
        />
      </div>
    </div>

    <output
      v-if="staleCursor"
      id="users-stale-cursor"
      class="mt-4 block rounded-container bg-warn-surface px-4 py-3 text-sm text-warn-ink-strong"
      data-test="users-stale-cursor"
    >
      {{ t('users.staleCursor') }}
    </output>

    <p
      v-if="failure"
      class="mt-4 flex flex-wrap items-center gap-3 rounded-container bg-danger-surface px-4 py-3 text-sm text-danger-ink-strong"
      role="alert"
      data-test="users-error"
    >
      <span>{{ failure }}</span>
      <button
        type="button"
        class="min-h-11 rounded-control border border-danger-line-strong px-3 font-medium hover:bg-danger-surface-strong"
        data-test="users-retry"
        @click="load"
      >
        {{ t('common.retry') }}
      </button>
    </p>

    <output
      v-if="loading"
      id="users-loading"
      class="mt-4 block text-sm text-ink-subtle"
      data-test="users-loading"
    >
      {{ t('users.loadingRows') }}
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

    <DataTable
      v-if="!loading && rows.length > 0"
      :columns="tableColumns"
      list-test="users-list"
      class="mt-4"
    >
      <tr
        v-for="user in rows"
        :key="user.id"
        class="max-lg:flex max-lg:flex-wrap max-lg:items-start max-lg:gap-x-4 max-lg:gap-y-1 max-lg:px-4 max-lg:py-3 lg:min-h-[58px]"
        data-test="user-row"
        :data-user-id="user.id"
      >
        <td class="px-4 py-3 max-lg:w-full lg:table-cell">
          <div class="min-w-0">
            <RouterLink
              :to="{ name: 'user-edit', params: { id: user.id } }"
              class="inline-flex min-h-11 items-center font-medium text-accent hover:underline"
              data-test="user-open"
            >
              {{ user.name }}
            </RouterLink>
            <p
              v-if="user.id === currentUserID"
              class="pb-1 text-sm text-ink-subtle"
              data-test="user-you"
            >
              {{ t('users.you') }}
            </p>
          </div>
        </td>

        <td class="min-w-0 px-4 py-3 max-lg:block lg:table-cell">
          <span class="mr-1.5 text-micro font-semibold tracking-[var(--tracking-label)] text-ink-muted uppercase lg:hidden">
            {{ t('common.email') }}
          </span>
          <!-- A long address truncates inside the cell instead of pushing its
               text over the role column. `truncate` needs a block box; an
               inline span ignores it, and in the mobile card the label sits
               above the address so nothing has to share the line. -->
          <span
            class="block max-w-full truncate text-sm text-ink-muted lg:inline-block lg:align-bottom"
            data-test="user-email"
          >{{ user.email }}</span>
        </td>

        <td class="px-4 py-3 max-lg:block lg:table-cell">
          <span class="mr-1.5 text-micro font-semibold tracking-[var(--tracking-label)] text-ink-muted uppercase lg:hidden">
            {{ t('common.role') }}
          </span>
          <span
            class="inline-flex items-center rounded-full px-2 py-0.5 text-micro font-medium"
            :class="user.is_admin ? 'bg-accent-surface-strong text-accent-strong' : 'bg-surface-muted text-ink-muted'"
            data-test="user-role"
          >
            {{ user.is_admin ? t('users.administrator') : t('users.member') }}
          </span>
        </td>

        <td class="px-4 py-3 max-lg:ml-auto max-lg:block lg:table-cell">
          <div class="flex items-center gap-2 lg:justify-end">
            <RouterLink
              :to="{ name: 'user-edit', params: { id: user.id } }"
              class="inline-flex min-h-11 items-center rounded-control border border-line-strong px-3 text-sm font-medium text-ink-strong hover:bg-surface-muted"
              data-test="user-edit"
            >
              {{ t('common.edit') }}
            </RouterLink>
            <button
              type="button"
              class="inline-flex min-h-11 items-center rounded-control px-3 text-sm font-medium text-danger-strong hover:bg-danger-surface"
              :aria-label="t('users.deleteLabel', { name: user.name })"
              data-test="user-delete"
              @click="askDelete(user)"
            >
              {{ t('common.delete') }}
            </button>
          </div>
        </td>
      </tr>
    </DataTable>

    <div
      v-if="isEmpty"
      class="mt-4 rounded-container border border-line bg-surface-raised px-6 py-12 text-center"
      data-test="users-empty"
    >
      <p class="text-base font-semibold text-ink-strong">
        {{ t('users.emptyTitle') }}
      </p>
      <p class="mt-1 text-sm text-ink-subtle">
        {{ t('users.emptyBody') }}
      </p>
      <RouterLink
        :to="{ name: 'user-new' }"
        class="mt-4 inline-flex min-h-11 items-center rounded-control bg-accent px-4 py-2 text-sm font-semibold text-on-accent hover:bg-accent-strong"
      >
        {{ t('users.new') }}
      </RouterLink>
    </div>

    <div
      v-if="isNoResults"
      class="mt-4 rounded-container border border-line bg-surface-raised px-6 py-12 text-center"
      data-test="users-no-results"
    >
      <p class="text-base font-semibold text-ink-strong">
        {{ t('users.noMatches') }}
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
        data-test="users-previous"
        @click="goTo(cursors.prev)"
      >
        {{ t('common.previous') }}
      </button>
      <button
        type="button"
        class="inline-flex min-h-11 items-center rounded-control border border-line-strong bg-surface px-4 font-medium disabled:opacity-40"
        :disabled="cursors.next === undefined"
        data-test="users-next"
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
    />
  </section>
</template>
