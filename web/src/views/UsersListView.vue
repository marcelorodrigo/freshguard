<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue';
import { useI18n } from 'vue-i18n';

import {
  ApiError,
  createUser,
  cursorOf,
  deleteUser,
  listUsers,
  updateUser,
  type User,
  type UserSort,
} from '../api';
import ConfirmDialog from '../components/ConfirmDialog.vue';
import ModalDialog from '../components/ModalDialog.vue';
import { errorMessageKey, fieldErrorKey, isProblem } from '../errorMessages';
import { formatDateTime } from '../format';
import { session } from '../session';
import { pushToast } from '../toast';

const { t } = useI18n();

const users = ref<User[]>([]);
/** The neighbouring pages this one names; an absent one is a disabled button. */
const cursors = ref<{ next?: string; prev?: string }>({});
/** The cursor this page was read at, so a reload re-reads the same page. */
const cursor = ref<string | undefined>(undefined);
const loading = ref(false);
const failure = ref('');
const search = ref('');
const sort = ref<UserSort>('name');
const dir = ref<'asc' | 'desc'>('asc');
const columns = reactive({ created: false, updated: false });

const formOpen = ref(false);
const saving = ref(false);
const editingID = ref<string | null>(null);
const pendingDelete = ref<User | null>(null);

const form = reactive({ name: '', email: '', password: '', is_admin: false });
const formErrors = reactive({ name: '', email: '', password: '', form: '' });

let searchTimer: ReturnType<typeof setTimeout> | null = null;
// Which load a response belongs to, so a slow one cannot land after
// a newer one and repaint the screen with another query's rows.
let latestLoad = 0;

const currentUserID = computed(() => session.user?.id ?? '');
const editingSelf = computed(
  () => editingID.value !== null && editingID.value === currentUserID.value,
);
const formTitle = computed(() =>
  editingID.value === null ? t('users.createTitle') : t('users.editTitle'),
);
/** The order as the API spells it: a "-" prefix descends. */
const order = computed<UserSort | `-${UserSort}`>(() =>
  dir.value === 'desc' ? `-${sort.value}` : sort.value,
);

async function load(): Promise<void> {
  loading.value = true;
  failure.value = '';

  // A later load wins: an older response may land after it, with rows and
  // cursors for a query the screen no longer shows.
  const request = ++latestLoad;
  const resumed = cursor.value;
  const previous = cursors.value.prev;

  try {
    const result = await listUsers({
      q: search.value.trim(),
      sort: order.value,
      limit: 10,
      cursor: cursor.value,
    });
    if (request !== latestLoad) {
      return;
    }

    users.value = result.items;
    cursors.value = { next: cursorOf(result.next), prev: cursorOf(result.prev) };

    await recoverFromEmptyPage(resumed, previous, users.value.length);
  } catch (error) {
    if (request !== latestLoad) {
      return;
    }
    users.value = [];
    failure.value = t(errorMessageKey(error));
  } finally {
    if (request === latestLoad) {
      loading.value = false;
    }
  }
}

watch(search, () => {
  // The cursor names the filter it was built for, so it stops being usable the
  // moment the box changes: clearing it here also disables Next and Previous
  // until the debounced read answers.
  cursor.value = undefined;
  cursors.value = {};

  if (searchTimer !== null) {
    clearTimeout(searchTimer);
  }
  searchTimer = setTimeout(() => {
    void load();
  }, 250);
});

onMounted(() => {
  void load();
});

onBeforeUnmount(() => {
  if (searchTimer !== null) {
    clearTimeout(searchTimer);
  }
});

function sortBy(field: UserSort): void {
  if (sort.value === field) {
    dir.value = dir.value === 'asc' ? 'desc' : 'asc';
  } else {
    sort.value = field;
    dir.value = 'asc';
  }
  cursor.value = undefined;
  void load();
}

/**
 * A page can empty out under its cursor — another client deleted its rows — and
 * an empty page answers no links at all, so it has no way back of its own. Such
 * a load steps to the page before it, or to the first page when there is none,
 * rather than leaving the screen with no way out.
 */
async function recoverFromEmptyPage(
  resumed: string | undefined,
  previous: string | undefined,
  rows: number,
): Promise<void> {
  if (rows > 0 || resumed === undefined) {
    return;
  }

  cursor.value = previous;
  await load();
}

function sortMark(field: UserSort): string {
  if (sort.value !== field) {
    return '';
  }
  return dir.value === 'asc' ? '↑' : '↓';
}

/** Reads the page a link points at; an absent neighbour is a disabled button. */
function goTo(link: string | undefined): void {
  if (link === undefined) {
    return;
  }
  cursor.value = link;
  void load();
}


function resetFormErrors(): void {
  formErrors.name = '';
  formErrors.email = '';
  formErrors.password = '';
  formErrors.form = '';
}

function openCreate(): void {
  if (saving.value) {
    return;
  }
  resetFormErrors();
  editingID.value = null;
  form.name = '';
  form.email = '';
  form.password = '';
  form.is_admin = false;
  formOpen.value = true;
}

function openEdit(user: User): void {
  if (saving.value) {
    return;
  }
  resetFormErrors();
  editingID.value = user.id;
  form.name = user.name;
  form.email = user.email;
  form.password = '';
  form.is_admin = user.is_admin;
  formOpen.value = true;
}

function closeForm(): void {
  if (saving.value) {
    return;
  }
  formOpen.value = false;
  editingID.value = null;
  resetFormErrors();
}

function handleFormClose(): void {
  if (formOpen.value) {
    closeForm();
  }
}

function validateName(name: string): string {
  if (name === '') {
    return t('errors.required');
  }
  return name.length > 255 ? t('errors.max') : '';
}

function validateEmail(email: string): string {
  if (email === '') {
    return t('errors.required');
  }
  if (email.length > 255) {
    return t('errors.max');
  }
  return /^[^\s@]+@[^\s@]+$/.test(email) ? '' : t('errors.email');
}

function validatePassword(password: string): string {
  if (password === '') {
    return editingID.value === null ? t('errors.required') : '';
  }
  if (password.length < 8) {
    return t('errors.min');
  }
  return password.length > 255 ? t('errors.max') : '';
}

function validateForm(): boolean {
  formErrors.name = validateName(form.name.trim());
  formErrors.email = validateEmail(form.email.trim());
  formErrors.password = validatePassword(form.password);
  formErrors.form = '';

  return (
    formErrors.name === '' && formErrors.email === '' && formErrors.password === ''
  );
}

function applyFieldErrors(error: ApiError): void {
  for (const { field, rule } of error.violations) {
    if (field in formErrors) {
      formErrors[field as keyof typeof formErrors] = t(fieldErrorKey(rule));
    }
  }
}

async function saveNewUser(): Promise<void> {
  await createUser({
    name: form.name.trim(),
    email: form.email.trim(),
    password: form.password,
    is_admin: form.is_admin,
  });
  pushToast({ level: 'success', title: t('users.created') });
}

async function saveEditedUser(id: string): Promise<void> {
  const patch = {
    name: form.name.trim(),
    email: form.email.trim(),
    is_admin: form.is_admin,
    ...(form.password === '' ? {} : { password: form.password }),
  };
  const updated = await updateUser(id, patch);
  if (id === currentUserID.value) {
    session.user = updated;
  }
  pushToast({ level: 'success', title: t('users.updated') });
}

async function submit(): Promise<void> {
  if (saving.value || !validateForm()) {
    return;
  }

  const editing = editingID.value;
  saving.value = true;
  try {
    if (editing === null) {
      await saveNewUser();
    } else {
      await saveEditedUser(editing);
    }
  } catch (error) {
    if (error instanceof ApiError) {
      applyFieldErrors(error);
    }
    formErrors.form = t(errorMessageKey(error));
    return;
  } finally {
    saving.value = false;
  }

  formOpen.value = false;
  editingID.value = null;
  await load();
}

function canDelete(user: User): boolean {
  return user.id !== currentUserID.value;
}

function askDelete(user: User): void {
  if (canDelete(user)) {
    pendingDelete.value = user;
  }
}

function reportDeleteFailure(error: unknown): void {
  if (isProblem(error, '/problems/cannot-delete-self')) {
    pushToast({
      level: 'error',
      title: t('users.deleteBlockedTitle'),
      body: t('users.selfDeleteBody'),
    });
    return;
  }
  if (isProblem(error, '/problems/last-admin')) {
    pushToast({
      level: 'error',
      title: t('users.deleteBlockedTitle'),
      body: t('users.lastAdminBody'),
    });
    return;
  }
  pushToast({ level: 'error', title: t(errorMessageKey(error)) });
}

async function confirmDelete(): Promise<void> {
  const pending = pendingDelete.value;
  if (pending === null) {
    return;
  }
  pendingDelete.value = null;

  try {
    await deleteUser(pending.id);
    pushToast({ level: 'success', title: t('users.deleted') });
  } catch (error) {
    reportDeleteFailure(error);
  }

  await load();
}
</script>

<template>
  <section>
    <div class="flex flex-wrap items-center justify-between gap-3">
      <h1 class="text-2xl font-semibold tracking-tight">
        {{ t('users.title') }}
      </h1>
      <button
        type="button"
        class="inline-flex items-center gap-2 rounded-lg bg-accent px-4 py-2 text-sm font-semibold text-on-accent hover:bg-accent-strong"
        data-test="new-user"
        @click="openCreate"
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
        {{ t('users.new') }}
      </button>
    </div>

    <div class="mt-5 flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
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
        class="w-full rounded-lg border border-line-strong bg-surface px-3 py-2 text-sm focus:border-accent-focus focus:outline-none sm:max-w-sm"
        data-test="users-search"
      >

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
              v-model="columns.created"
              type="checkbox"
              class="rounded border-line-strong"
              data-test="user-column-created"
            >
            {{ t('common.created') }}
          </label>
          <label class="flex items-center gap-2 px-3 py-1.5 text-sm">
            <input
              v-model="columns.updated"
              type="checkbox"
              class="rounded border-line-strong"
              data-test="user-column-updated"
            >
            {{ t('common.updated') }}
          </label>
        </div>
      </details>
    </div>

    <p
      v-if="failure"
      class="mt-4 rounded-lg bg-danger-surface px-4 py-3 text-sm text-danger-strong"
      role="alert"
      data-test="users-error"
    >
      {{ failure }}
    </p>

    <p
      v-if="loading"
      class="mt-4 text-sm text-ink-subtle"
    >
      {{ t('common.loading') }}
    </p>

    <div
      v-if="!loading && users.length > 0"
      class="mt-4 overflow-x-auto rounded-xl border border-line bg-surface-raised"
    >
      <table class="min-w-full divide-y divide-line text-sm">
        <thead class="bg-surface-sunken">
          <tr>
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
                data-test="sort-email"
                @click="sortBy('email')"
              >
                {{ t('common.email') }} {{ sortMark('email') }}
              </button>
            </th>
            <th class="px-3 py-3 text-left font-semibold text-ink-muted">
              <button
                type="button"
                class="inline-flex items-center gap-1"
                data-test="sort-is_admin"
                @click="sortBy('is_admin')"
              >
                {{ t('common.admin') }} {{ sortMark('is_admin') }}
              </button>
            </th>
            <th
              v-if="columns.created"
              class="px-3 py-3 text-left font-semibold text-ink-muted"
            >
              <button
                type="button"
                class="inline-flex items-center gap-1"
                data-test="sort-created_at"
                @click="sortBy('created_at')"
              >
                {{ t('common.createdAt') }} {{ sortMark('created_at') }}
              </button>
            </th>
            <th
              v-if="columns.updated"
              class="px-3 py-3 text-left font-semibold text-ink-muted"
            >
              {{ t('common.updatedAt') }}
            </th>
            <th class="px-3 py-3 text-right font-semibold text-ink-muted">
              {{ t('common.actions') }}
            </th>
          </tr>
        </thead>

        <tbody class="divide-y divide-line-muted">
          <tr
            v-for="user in users"
            :key="user.id"
            :data-user-id="user.id"
            data-test="user-row"
          >
            <td
              class="px-3 py-3 font-medium text-ink"
              data-test="user-name"
            >
              {{ user.name }}
            </td>
            <td
              class="px-3 py-3 text-ink-muted"
              data-test="user-email"
            >
              {{ user.email }}
            </td>
            <td class="px-3 py-3">
              <span
                class="inline-flex items-center rounded-full px-2 py-0.5 text-xs font-medium"
                :class="user.is_admin ? 'bg-accent-surface-strong text-accent-strong' : 'bg-surface-muted text-ink-muted'"
                data-test="user-admin"
              >
                {{ user.is_admin ? t('common.admin') : t('users.member') }}
              </span>
            </td>
            <td
              v-if="columns.created"
              class="px-3 py-3 text-ink-muted"
              data-test="user-created"
            >
              {{ formatDateTime(user.created_at) }}
            </td>
            <td
              v-if="columns.updated"
              class="px-3 py-3 text-ink-muted"
              data-test="user-updated"
            >
              {{ formatDateTime(user.updated_at) }}
            </td>
            <td class="px-3 py-3">
              <div class="flex items-center justify-end gap-2">
                <button
                  type="button"
                  class="rounded-lg border border-line-strong px-3 py-1.5 text-xs font-medium text-ink-strong hover:bg-surface-sunken"
                  data-test="user-edit"
                  @click="openEdit(user)"
                >
                  {{ t('common.edit') }}
                </button>
                <button
                  v-if="canDelete(user)"
                  type="button"
                  class="rounded-lg border border-danger-line px-3 py-1.5 text-xs font-medium text-danger-strong hover:bg-danger-surface"
                  data-test="user-delete"
                  @click="askDelete(user)"
                >
                  {{ t('common.delete') }}
                </button>
                <button
                  v-else
                  type="button"
                  class="cursor-not-allowed rounded-lg border border-line px-3 py-1.5 text-xs font-medium text-ink-faint"
                  :title="t('users.selfDeleteTooltip')"
                  :aria-label="t('users.selfDeleteTooltip')"
                  disabled
                  data-test="user-delete-disabled"
                >
                  {{ t('common.delete') }}
                </button>
              </div>
            </td>
          </tr>
        </tbody>
      </table>
    </div>

    <div
      v-if="!loading && users.length === 0"
      class="mt-4 rounded-xl border border-dashed border-line-strong bg-surface px-6 py-12 text-center"
      data-test="users-empty"
    >
      <p class="text-base font-semibold">
        {{ search.trim() === '' ? t('users.emptyTitle') : t('users.noMatches') }}
      </p>
      <p
        v-if="search.trim() === ''"
        class="mt-1 text-sm text-ink-subtle"
      >
        {{ t('users.emptyBody') }}
      </p>
    </div>

    <div
      v-if="cursors.prev !== undefined || cursors.next !== undefined"
      class="mt-4 flex items-center justify-between text-sm text-ink-muted"
    >
      <button
        type="button"
        class="rounded-lg border border-line-strong px-3 py-1.5 font-medium hover:bg-surface-sunken disabled:opacity-40"
        :disabled="cursors.prev === undefined"
        data-test="users-previous"
        @click="goTo(cursors.prev)"
      >
        {{ t('common.previous') }}
      </button>
      <button
        type="button"
        class="rounded-lg border border-line-strong px-3 py-1.5 font-medium hover:bg-surface-sunken disabled:opacity-40"
        :disabled="cursors.next === undefined"
        data-test="users-next"
        @click="goTo(cursors.next)"
      >
        {{ t('common.next') }}
      </button>
    </div>

    <ModalDialog
      :open="formOpen"
      :transition="true"
      class="max-w-lg"
      data-test="user-form"
      @close="handleFormClose"
    >
      <form
        class="p-6"
        @submit.prevent="submit"
        @keydown.enter.prevent="submit"
      >
        <h2
          class="text-lg font-semibold"
          data-test="user-form-title"
        >
          {{ formTitle }}
        </h2>

        <div class="mt-4 space-y-4">
          <div>
            <label
              for="user-name"
              class="block text-sm font-medium text-ink-strong"
            >
              {{ t('common.name') }}
            </label>
            <input
              id="user-name"
              v-model="form.name"
              type="text"
              required
              maxlength="255"
              class="mt-1 w-full rounded-lg border border-line-strong px-3 py-2 text-sm focus:border-accent-focus focus:outline-none"
              data-test="user-name-input"
            >
            <p
              v-if="formErrors.name"
              class="mt-1 text-sm text-danger"
            >
              {{ formErrors.name }}
            </p>
          </div>

          <div>
            <label
              for="user-email"
              class="block text-sm font-medium text-ink-strong"
            >
              {{ t('common.email') }}
            </label>
            <input
              id="user-email"
              v-model="form.email"
              type="email"
              required
              maxlength="255"
              class="mt-1 w-full rounded-lg border border-line-strong px-3 py-2 text-sm focus:border-accent-focus focus:outline-none"
              data-test="user-email-input"
            >
            <p
              v-if="formErrors.email"
              class="mt-1 text-sm text-danger"
            >
              {{ formErrors.email }}
            </p>
          </div>

          <div>
            <label
              for="user-password"
              class="block text-sm font-medium text-ink-strong"
            >
              {{ t('users.password') }}
            </label>
            <input
              id="user-password"
              v-model="form.password"
              type="password"
              :required="editingID === null"
              minlength="8"
              maxlength="255"
              autocomplete="new-password"
              class="mt-1 w-full rounded-lg border border-line-strong px-3 py-2 text-sm focus:border-accent-focus focus:outline-none"
              data-test="user-password-input"
            >
            <p
              v-if="formErrors.password"
              class="mt-1 text-sm text-danger"
            >
              {{ formErrors.password }}
            </p>
            <p
              v-else-if="editingID !== null"
              class="mt-1 text-xs text-ink-subtle"
            >
              {{ t('users.passwordKeep') }}
            </p>
            <p
              v-if="editingID !== null && !editingSelf"
              class="mt-1 text-xs text-ink-subtle"
            >
              {{ t('users.temporaryPasswordHelp') }}
            </p>
          </div>

          <div>
            <label class="flex items-center gap-2 text-sm font-medium text-ink-strong">
              <input
                v-model="form.is_admin"
                type="checkbox"
                class="rounded border-line-strong"
                :disabled="editingSelf"
                data-test="user-admin-input"
              >
              {{ t('users.administrator') }}
            </label>
            <p class="mt-1 text-xs text-ink-subtle">
              {{ t('users.administratorHelp') }}
            </p>
          </div>
        </div>

        <p
          v-if="formErrors.form"
          class="mt-4 rounded-lg bg-danger-surface px-3 py-2 text-sm text-danger-strong"
          role="alert"
          data-test="user-form-error"
        >
          {{ formErrors.form }}
        </p>
      </form>

      <template #footer>
        <div class="flex justify-end gap-3">
          <button
            type="button"
            class="rounded-lg border border-line-strong px-4 py-2 text-sm font-medium text-ink-strong hover:bg-surface-sunken"
            @click="closeForm"
          >
            {{ t('common.cancel') }}
          </button>
          <button
            type="button"
            class="rounded-lg bg-accent px-4 py-2 text-sm font-semibold text-on-accent hover:bg-accent-strong disabled:opacity-60"
            :disabled="saving"
            data-test="user-save"
            @click="submit"
          >
            {{ saving ? t('common.saving') : t('common.save') }}
          </button>
        </div>
      </template>
    </ModalDialog>

    <ConfirmDialog
      :open="pendingDelete !== null"
      :title="t('users.deleteTitle')"
      :body="t('users.deleteConfirm')"
      :confirm-label="t('common.delete')"
      :cancel-label="t('common.cancel')"
      @confirm="confirmDelete"
      @cancel="pendingDelete = null"
    />
  </section>
</template>
