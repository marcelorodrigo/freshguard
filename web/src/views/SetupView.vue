<script setup lang="ts">
import { reactive, ref } from 'vue';
import { useI18n } from 'vue-i18n';
import { useRouter } from 'vue-router';

import { ApiError } from '../api';
import AuthLayout from '../components/AuthLayout.vue';
import { errorMessageKey, fieldErrorKey, isProblem } from '../errorMessages';
import { createFirstAdmin } from '../session';

const { t } = useI18n();
const router = useRouter();

const form = reactive({
  name: '',
  email: '',
  password: '',
  password_confirmation: '',
});

const errors = reactive({
  name: '',
  email: '',
  password: '',
  password_confirmation: '',
  form: '',
});

const submitting = ref(false);

function validate(): boolean {
  errors.name = form.name.trim() === '' ? t('errors.required') : '';
  errors.email = form.email.trim() === '' ? t('errors.required') : '';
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
    errors.name === '' &&
    errors.email === '' &&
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
    await createFirstAdmin({
      name: form.name.trim(),
      email: form.email.trim(),
      password: form.password,
    });
    await router.replace('/');
  } catch (error) {
    if (error instanceof ApiError) {
      if (isProblem(error, '/problems/conflict')) {
        await router.replace('/login');
        return;
      }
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
</script>

<template>
  <AuthLayout
    :title="t('setup.title')"
    :intro="t('setup.intro')"
  >
    <form
      class="space-y-4"
      @submit.prevent="submit"
    >
      <div>
        <label
          for="setup-name"
          class="block text-sm font-medium text-ink-strong"
        >
          {{ t('setup.name') }}
        </label>
        <input
          id="setup-name"
          v-model="form.name"
          type="text"
          required
          maxlength="255"
          autocomplete="name"
          class="mt-1 min-h-11 w-full rounded-control border border-line-strong bg-surface px-3 text-sm focus:border-accent-focus focus:outline-none"
        >
        <p
          v-if="errors.name"
          class="mt-1 text-sm text-danger"
          data-test="setup-name-error"
        >
          {{ errors.name }}
        </p>
      </div>

      <div>
        <label
          for="setup-email"
          class="block text-sm font-medium text-ink-strong"
        >
          {{ t('setup.email') }}
        </label>
        <input
          id="setup-email"
          v-model="form.email"
          type="email"
          required
          maxlength="255"
          autocomplete="email"
          class="mt-1 min-h-11 w-full rounded-control border border-line-strong bg-surface px-3 text-sm focus:border-accent-focus focus:outline-none"
        >
        <p
          v-if="errors.email"
          class="mt-1 text-sm text-danger"
          data-test="setup-email-error"
        >
          {{ errors.email }}
        </p>
      </div>

      <div>
        <label
          for="setup-password"
          class="block text-sm font-medium text-ink-strong"
        >
          {{ t('setup.password') }}
        </label>
        <input
          id="setup-password"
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
          data-test="setup-password-error"
        >
          {{ errors.password }}
        </p>
      </div>

      <div>
        <label
          for="setup-password-confirmation"
          class="block text-sm font-medium text-ink-strong"
        >
          {{ t('setup.passwordConfirmation') }}
        </label>
        <input
          id="setup-password-confirmation"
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
          data-test="setup-password-confirmation-error"
        >
          {{ errors.password_confirmation }}
        </p>
      </div>

      <p
        v-if="errors.form"
        class="rounded-lg bg-danger-surface px-3 py-2 text-sm text-danger-strong"
        role="alert"
        data-test="setup-error"
      >
        {{ errors.form }}
      </p>

      <button
        type="submit"
        class="min-h-11 w-full rounded-control bg-accent px-4 text-sm font-semibold text-on-accent hover:bg-accent-strong disabled:opacity-60"
        :disabled="submitting"
      >
        {{ submitting ? t('setup.creating') : t('setup.createAdmin') }}
      </button>
    </form>
  </AuthLayout>
</template>
