<script setup lang="ts">
import { reactive, ref } from 'vue';
import { useI18n } from 'vue-i18n';
import { useRouter } from 'vue-router';

import { ApiError } from '../api';
import AuthLayout from '../components/AuthLayout.vue';
import { errorMessageKey, fieldErrorKey } from '../errorMessages';
import { changePassword, signOut } from '../session';
import { pushToast } from '../toast';

const { t } = useI18n();
const router = useRouter();

const form = reactive({
  current_password: '',
  password: '',
  password_confirmation: '',
});

const errors = reactive({
  current_password: '',
  password: '',
  password_confirmation: '',
  form: '',
});

const submitting = ref(false);

function validate(): boolean {
  errors.current_password =
    form.current_password === '' ? t('errors.required') : '';
  if (form.password.length < 8) {
    errors.password = t('errors.min');
  } else if (form.password.length > 255) {
    errors.password = t('errors.max');
  } else {
    errors.password = '';
  }
  errors.password_confirmation =
    form.password === form.password_confirmation ? '' : t('auth.passwordMismatch');

  return (
    errors.current_password === '' &&
    errors.password === '' &&
    errors.password_confirmation === ''
  );
}

async function submit(): Promise<void> {
  errors.form = '';
  if (!validate()) {
    return;
  }

  submitting.value = true;
  try {
    await changePassword(form.current_password, form.password);
    pushToast({ level: 'success', title: t('auth.passwordChanged') });
    await router.replace('/');
  } catch (error) {
    if (error instanceof ApiError) {
      for (const { field, rule } of error.violations) {
        if (field in errors) {
          errors[field as keyof typeof errors] = t(fieldErrorKey(rule));
        }
      }
      errors.form = t(errorMessageKey(error));
    } else {
      errors.form = t(errorMessageKey(error));
    }
  } finally {
    submitting.value = false;
  }
}

async function handleSignOut(): Promise<void> {
  try {
    await signOut();
  } catch {
    // Local state is already cleared; signing out must still leave the form.
  }
  await router.replace('/login');
}
</script>

<template>
  <AuthLayout
    :title="t('auth.changePassword')"
    :intro="t('auth.mustReset')"
  >
    <form
      class="space-y-4"
      @submit.prevent="submit"
    >
      <div>
        <label
          for="reset-current-password"
          class="block text-sm font-medium text-ink-strong"
        >
          {{ t('auth.currentPassword') }}
        </label>
        <input
          id="reset-current-password"
          v-model="form.current_password"
          type="password"
          required
          autocomplete="current-password"
          class="mt-1 min-h-11 w-full rounded-control border border-line-strong bg-surface px-3 text-sm focus:border-accent-focus focus:outline-none"
        >
        <p
          v-if="errors.current_password"
          class="mt-1 text-sm text-danger"
          data-test="reset-current-password-error"
        >
          {{ errors.current_password }}
        </p>
      </div>

      <div>
        <label
          for="reset-new-password"
          class="block text-sm font-medium text-ink-strong"
        >
          {{ t('auth.newPassword') }}
        </label>
        <input
          id="reset-new-password"
          v-model="form.password"
          type="password"
          required
          minlength="8"
          maxlength="255"
          autocomplete="new-password"
          class="mt-1 min-h-11 w-full rounded-control border border-line-strong bg-surface px-3 text-sm focus:border-accent-focus focus:outline-none"
        >
        <p
          v-if="errors.password"
          class="mt-1 text-sm text-danger"
          data-test="reset-new-password-error"
        >
          {{ errors.password }}
        </p>
      </div>

      <div>
        <label
          for="reset-password-confirmation"
          class="block text-sm font-medium text-ink-strong"
        >
          {{ t('auth.confirmPassword') }}
        </label>
        <input
          id="reset-password-confirmation"
          v-model="form.password_confirmation"
          type="password"
          required
          minlength="8"
          maxlength="255"
          autocomplete="new-password"
          class="mt-1 min-h-11 w-full rounded-control border border-line-strong bg-surface px-3 text-sm focus:border-accent-focus focus:outline-none"
        >
        <p
          v-if="errors.password_confirmation"
          class="mt-1 text-sm text-danger"
          data-test="reset-password-confirmation-error"
        >
          {{ errors.password_confirmation }}
        </p>
      </div>

      <p
        v-if="errors.form"
        class="rounded-lg bg-danger-surface px-3 py-2 text-sm text-danger-strong"
        role="alert"
        data-test="change-password-error"
      >
        {{ errors.form }}
      </p>

      <button
        type="submit"
        class="min-h-11 w-full rounded-control bg-accent px-4 text-sm font-semibold text-on-accent hover:bg-accent-strong disabled:opacity-60"
        :disabled="submitting"
      >
        {{ submitting ? t('common.saving') : t('auth.changePassword') }}
      </button>
    </form>

    <template #secondary>
      <p>{{ t('auth.signOutHelp') }}</p>
      <button
        type="button"
        class="mt-2 min-h-11 rounded-control border border-line-strong px-4 text-sm font-medium text-ink-strong hover:bg-surface-sunken"
        data-test="change-password-sign-out"
        @click="handleSignOut"
      >
        {{ t('auth.signOut') }}
      </button>
    </template>
  </AuthLayout>
</template>
