<script setup lang="ts">
import { computed, nextTick, reactive, ref, watch } from 'vue';
import { useI18n } from 'vue-i18n';
import { RouterLink, useRoute, useRouter } from 'vue-router';
import { ChevronLeft } from '@lucide/vue';

import {
  ApiError,
  createUser,
  findUser,
  updateUser,
  type UserInput,
} from '../api';
import AppSelect from '../components/AppSelect.vue';
import { errorMessageKey, fieldErrorKey, isProblem } from '../errorMessages';
import { session } from '../session';
import { pushToast } from '../toast';

const { t } = useI18n();
const route = useRoute();
const router = useRouter();

const isCreate = computed(() => route.name === 'user-new');
const editingID = computed(() => (isCreate.value ? '' : String(route.params.id ?? '')));

const loading = ref(true);
const failure = ref('');
const saving = ref(false);
const editingSelf = ref(false);

const form = reactive({
  name: '',
  email: '',
  password: '',
  role: 'member' as 'admin' | 'member',
});

const errors = reactive({
  name: '',
  email: '',
  password: '',
  role: '',
  form: '',
});

/** The page's fields in the order focus moves to the first invalid one. */
const FOCUS_ORDER = [
  ['name', 'user-name'],
  ['email', 'user-email'],
  ['password', 'user-password'],
] as const;

/** The role is a Select of the two roles, never a checkbox (ADR 0007 §7). */
const roleOptions = computed(() => [
  { value: 'admin', label: t('users.administrator') },
  { value: 'member', label: t('users.member') },
]);

const roleHelp = computed(() =>
  editingSelf.value ? t('users.roleSelfHelp') : t('users.roleHelp'),
);

const passwordHelp = computed(() =>
  isCreate.value ? t('users.temporaryPasswordHelp') : t('users.passwordKeep'),
);

async function load(): Promise<void> {
  loading.value = true;
  failure.value = '';
  errors.form = '';
  editingSelf.value = false;

  try {
    if (isCreate.value) {
      form.name = '';
      form.email = '';
      form.password = '';
      form.role = 'member';
    } else {
      const found = await findUser(editingID.value);
      if (found === undefined) {
        failure.value = t('errors.missing');
        return;
      }
      form.name = found.name;
      form.email = found.email;
      form.password = '';
      form.role = found.is_admin ? 'admin' : 'member';
      editingSelf.value = found.id === (session.user?.id ?? '');
    }
  } catch (error) {
    failure.value = t(errorMessageKey(error));
  } finally {
    loading.value = false;
  }
}

watch(() => route.fullPath, () => {
  void load();
}, { immediate: true });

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

function validateEmail(): void {
  const email = form.email.trim();

  if (email === '') {
    errors.email = t('errors.required');
  } else if (email.length > 255) {
    errors.email = t('errors.max');
  } else {
    // Each segment excludes the dot too, so no two quantifiers can split the
    // same characters and the match stays linear (S5852).
    errors.email = /^[^\s@.]+(?:\.[^\s@.]+)*@[^\s@.]+(?:\.[^\s@.]+)+$/.test(email)
      ? ''
      : t('errors.email');
  }
}

function validatePassword(): void {
  // Editing keeps the current password unless a new one is typed.
  if (form.password === '') {
    errors.password = isCreate.value ? t('errors.required') : '';
  } else if (form.password.length < 8) {
    errors.password = t('errors.min');
  } else {
    errors.password = form.password.length > 255 ? t('errors.max') : '';
  }
}

const VALIDATORS = {
  name: validateName,
  email: validateEmail,
  password: validatePassword,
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

/** The role rules are the API's; a refusal lands under the field it concerns. */
function applyRefusal(error: ApiError): void {
  if (isProblem(error, '/problems/cannot-demote-self')) {
    errors.role = t('errors.cannot_demote_self');
    return;
  }
  if (isProblem(error, '/problems/last-admin')) {
    errors.role = t('errors.last_admin');
    return;
  }

  for (const { field, rule } of error.violations) {
    const key = field === 'is_admin' ? 'role' : field;
    if (key in errors) {
      errors[key as keyof typeof errors] = t(fieldErrorKey(rule));
    }
  }
}

async function submit(): Promise<void> {
  if (saving.value) {
    return;
  }

  errors.form = '';
  errors.role = '';
  if (!validateAll()) {
    await focusFirstInvalid();
    return;
  }

  saving.value = true;
  try {
    if (isCreate.value) {
      const input: UserInput = {
        name: form.name.trim(),
        email: form.email.trim(),
        password: form.password,
        is_admin: form.role === 'admin',
      };
      await createUser(input);
      pushToast({ level: 'success', title: t('users.created') });
    } else {
      const updated = await updateUser(editingID.value, {
        name: form.name.trim(),
        email: form.email.trim(),
        is_admin: form.role === 'admin',
        ...(form.password === '' ? {} : { password: form.password }),
      });
      if (updated.id === (session.user?.id ?? '')) {
        session.user = updated;
      }
      pushToast({ level: 'success', title: t('users.updated') });
    }
  } catch (error) {
    if (error instanceof ApiError) {
      applyRefusal(error);
    }
    errors.form = t(errorMessageKey(error));
    return;
  } finally {
    saving.value = false;
  }

  await router.push({ name: 'users' });
}
</script>

<template>
  <section class="max-w-3xl pb-24">
    <RouterLink
      :to="{ name: 'users' }"
      class="inline-flex min-h-11 items-center gap-1 rounded-control text-sm font-medium text-ink-strong hover:underline"
      data-test="user-breadcrumb"
    >
      <ChevronLeft
        class="size-4"
        aria-hidden="true"
      />
      {{ t('users.backToMembers') }}
    </RouterLink>

    <h1 class="text-h1 font-[var(--weight-heading)] tracking-[var(--tracking-heading)]">
      {{ isCreate ? t('users.createTitle') : t('users.editTitle') }}
    </h1>

    <p
      v-if="loading"
      class="mt-6 text-sm text-ink-subtle"
      data-test="user-loading"
    >
      {{ t('common.loading') }}
    </p>

    <div
      v-else-if="failure"
      class="mt-6 rounded-container bg-danger-surface px-4 py-3 text-sm text-danger-ink-strong"
      role="alert"
      data-test="user-load-error"
    >
      <p>{{ failure }}</p>
      <button
        type="button"
        class="mt-2 min-h-11 font-semibold underline"
        data-test="user-load-retry"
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
            for="user-name"
            class="block text-sm font-medium text-ink-strong"
          >
            {{ t('common.name') }} <span class="text-danger">*</span>
          </label>
          <input
            id="user-name"
            v-model="form.name"
            type="text"
            maxlength="255"
            class="mt-1 min-h-11 w-full rounded-control border border-line-strong px-3 text-sm focus:border-accent-focus focus:outline-none"
            :aria-invalid="errors.name !== ''"
            aria-describedby="user-name-error"
            data-test="user-name"
            @input="errors.name = ''"
            @blur="validateName"
          >
          <p
            v-if="errors.name"
            id="user-name-error"
            class="mt-1 text-sm text-danger"
            data-test="user-name-error"
          >
            {{ errors.name }}
          </p>
        </div>

        <div class="mt-4">
          <label
            for="user-email"
            class="block text-sm font-medium text-ink-strong"
          >
            {{ t('common.email') }} <span class="text-danger">*</span>
          </label>
          <input
            id="user-email"
            v-model="form.email"
            type="email"
            maxlength="255"
            autocomplete="email"
            class="mt-1 min-h-11 w-full rounded-control border border-line-strong px-3 text-sm focus:border-accent-focus focus:outline-none"
            :aria-invalid="errors.email !== ''"
            aria-describedby="user-email-error"
            data-test="user-email"
            @input="errors.email = ''"
            @blur="validateEmail"
          >
          <p
            v-if="errors.email"
            id="user-email-error"
            class="mt-1 text-sm text-danger"
            data-test="user-email-error"
          >
            {{ errors.email }}
          </p>
        </div>

        <div class="mt-4">
          <label
            for="user-password"
            class="block text-sm font-medium text-ink-strong"
          >
            {{ t('users.password') }}
            <span
              v-if="isCreate"
              class="text-danger"
            >*</span>
          </label>
          <input
            id="user-password"
            v-model="form.password"
            type="password"
            maxlength="255"
            autocomplete="new-password"
            class="mt-1 min-h-11 w-full rounded-control border border-line-strong px-3 text-sm focus:border-accent-focus focus:outline-none"
            :aria-invalid="errors.password !== ''"
            aria-describedby="user-password-help user-password-error"
            data-test="user-password"
            @input="errors.password = ''"
            @blur="validatePassword"
          >
          <p
            id="user-password-help"
            class="mt-1 text-xs text-ink-subtle"
            data-test="user-password-help"
          >
            {{ passwordHelp }}
          </p>
          <p
            v-if="errors.password"
            id="user-password-error"
            class="mt-1 text-sm text-danger"
            data-test="user-password-error"
          >
            {{ errors.password }}
          </p>
        </div>

        <div class="mt-4">
          <span class="block text-sm font-medium text-ink-strong">
            {{ t('common.role') }}
          </span>
          <div class="mt-1">
            <AppSelect
              v-model="form.role"
              :label="t('common.role')"
              :options="roleOptions"
              trigger-id="user-role"
              trigger-test="user-role"
              :invalid="errors.role !== ''"
              described-by="user-role-help user-role-error"
              :disabled="editingSelf"
            />
          </div>
          <p
            id="user-role-help"
            class="mt-1 text-xs text-ink-subtle"
            data-test="user-role-help"
          >
            {{ roleHelp }}
          </p>
          <p
            v-if="errors.role"
            id="user-role-error"
            class="mt-1 text-sm text-danger"
            data-test="user-role-error"
          >
            {{ errors.role }}
          </p>
        </div>
      </div>

      <p
        v-if="errors.form"
        class="rounded-container bg-danger-surface px-4 py-3 text-sm text-danger-ink-strong"
        role="alert"
        data-test="user-error"
      >
        <span>{{ errors.form }}</span>
        <button
          type="button"
          class="ml-2 min-h-11 font-semibold underline"
          data-test="user-retry"
          @click="submit"
        >
          {{ t('common.retry') }}
        </button>
      </p>

      <div
        class="sticky bottom-0 z-10 -mx-4 flex items-center justify-end gap-3 border-t border-line bg-surface px-4 py-3"
        data-test="user-actions"
      >
        <RouterLink
          :to="{ name: 'users' }"
          class="inline-flex min-h-11 items-center rounded-control border border-line-strong px-4 text-sm font-medium text-ink-strong hover:bg-surface-sunken"
        >
          {{ t('common.cancel') }}
        </RouterLink>
        <button
          type="submit"
          class="min-h-11 rounded-control bg-accent px-4 text-sm font-semibold text-on-accent hover:bg-accent-strong disabled:opacity-60"
          :disabled="saving"
          data-test="user-save"
        >
          {{ saving ? t('common.saving') : t('common.save') }}
        </button>
      </div>
    </form>
  </section>
</template>
