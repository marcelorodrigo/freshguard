<script setup lang="ts">
import { reactive, ref } from 'vue';
import { useI18n } from 'vue-i18n';
import { useRouter } from 'vue-router';

import { ApiError, updateMe, type ProfilePatch } from '../api';
import Disclosure from '../components/Disclosure.vue';
import ThemeSwitch from '../components/ThemeSwitch.vue';
import { errorMessageKey, fieldErrorKey } from '../errorMessages';
import { setLocale, type Locale } from '../i18n';
import { session, signOut } from '../session';
import { pushToast } from '../toast';

const { t, locale } = useI18n();
const router = useRouter();

/*
  ADR 0007 §8: Profile is one page with one Save. Your details and the optional
  password change share the form and the sticky Save, and the password sits
  behind one disclosure, so the loaded page asks for two fields instead of five.
  Language and Appearance are not API fields: they apply on press and the page
  says they are stored on this device. Sign out is its own section, outside the
  form, because it is not something the Save commits.
*/

const form = reactive({
  name: session.user?.name ?? '',
  email: session.user?.email ?? '',
  current_password: '',
  password: '',
  password_confirmation: '',
});

const errors = reactive({
  name: '',
  email: '',
  current_password: '',
  password: '',
  password_confirmation: '',
  form: '',
});

const saving = ref(false);
const passwordOpen = ref(false);

function validateName(): string {
  const name = form.name.trim();
  if (name === '') {
    return t('errors.required');
  }
  return name.length > 255 ? t('errors.max') : '';
}

function validateEmail(): string {
  const email = form.email.trim();
  if (email === '') {
    return t('errors.required');
  }
  if (email.length > 255) {
    return t('errors.max');
  }
  return /^[^\s@]+@[^\s@]+$/.test(email) ? '' : t('errors.email');
}

function validatePassword(): boolean {
  if (
    form.password === '' &&
    form.password_confirmation === '' &&
    form.current_password === ''
  ) {
    errors.current_password = '';
    errors.password = '';
    errors.password_confirmation = '';
    return true;
  }

  errors.current_password =
    form.current_password === '' ? t('errors.required') : '';
  if (form.password === '') {
    errors.password = t('errors.required');
  } else if (form.password.length < 8) {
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

function validate(): boolean {
  errors.name = validateName();
  errors.email = validateEmail();
  errors.form = '';

  const passwordValid = validatePassword();
  if (!passwordValid) {
    // The fields were asked for and are wrong: keep them in sight.
    passwordOpen.value = true;
  }

  return passwordValid && errors.name === '' && errors.email === '';
}

function applyFieldErrors(error: ApiError): void {
  for (const { field, rule } of error.violations) {
    if (field in errors) {
      errors[field as keyof typeof errors] = t(fieldErrorKey(rule));
    }
  }
}

async function submit(): Promise<void> {
  if (saving.value || !validate()) {
    return;
  }

  const patch: ProfilePatch = {
    name: form.name.trim(),
    email: form.email.trim(),
  };
  if (form.password !== '') {
    patch.current_password = form.current_password;
    patch.password = form.password;
  }

  saving.value = true;
  try {
    session.user = await updateMe(patch);
    form.current_password = '';
    form.password = '';
    form.password_confirmation = '';
    pushToast({ level: 'success', title: t('profile.updated') });
  } catch (error) {
    if (error instanceof ApiError) {
      applyFieldErrors(error);
      if (
        errors.current_password !== '' ||
        errors.password !== '' ||
        errors.password_confirmation !== ''
      ) {
        passwordOpen.value = true;
      }
    }
    errors.form = t(errorMessageKey(error));
  } finally {
    saving.value = false;
  }
}

function changeLocale(next: Locale): void {
  setLocale(next);
}

async function handleSignOut(): Promise<void> {
  try {
    await signOut();
  } catch {
    // Local state is already cleared; signing out must still leave the screen.
  }
  await router.replace('/login');
}
</script>

<template>
  <section class="max-w-2xl pb-24">
    <h1 class="text-h1 font-[var(--weight-heading)] tracking-[var(--tracking-heading)]">
      {{ t('profile.title') }}
    </h1>

    <form
      class="mt-6 space-y-6"
      data-test="profile-form"
      @submit.prevent="submit"
    >
      <div class="rounded-container border border-line bg-surface-raised p-4 sm:p-6">
        <h2 class="text-h2 font-[var(--weight-heading)]">
          {{ t('profile.details') }}
        </h2>

        <div class="mt-4 space-y-4">
          <div>
            <label
              for="profile-name"
              class="block text-sm font-medium text-ink-strong"
            >
              {{ t('common.name') }}
            </label>
            <input
              id="profile-name"
              v-model="form.name"
              type="text"
              required
              maxlength="255"
              autocomplete="name"
              class="mt-1 min-h-11 w-full rounded-control border border-line-strong bg-surface px-3 text-sm focus:border-accent-focus focus:outline-none"
              data-test="profile-name"
            >
            <p
              v-if="errors.name"
              class="mt-1 text-sm text-danger"
            >
              {{ errors.name }}
            </p>
          </div>

          <div>
            <label
              for="profile-email"
              class="block text-sm font-medium text-ink-strong"
            >
              {{ t('common.email') }}
            </label>
            <input
              id="profile-email"
              v-model="form.email"
              type="email"
              required
              maxlength="255"
              autocomplete="email"
              class="mt-1 min-h-11 w-full rounded-control border border-line-strong bg-surface px-3 text-sm focus:border-accent-focus focus:outline-none"
              data-test="profile-email"
            >
            <p
              v-if="errors.email"
              class="mt-1 text-sm text-danger"
            >
              {{ errors.email }}
            </p>
          </div>
        </div>

        <div class="mt-5 border-t border-line-muted pt-4">
          <Disclosure
            :label="t('profile.passwordSection')"
            :open="passwordOpen"
            trigger-class="min-h-11 rounded-control border border-line-strong px-3 text-sm font-medium text-ink-strong hover:bg-surface-sunken"
            trigger-test="profile-password-toggle"
            panel-class="mt-3 space-y-4"
            @update:open="passwordOpen = $event"
          >
            <p class="text-small text-ink-subtle">
              {{ t('profile.passwordHelp') }}
            </p>

            <div>
              <label
                for="profile-current-password"
                class="block text-sm font-medium text-ink-strong"
              >
                {{ t('profile.currentPassword') }}
              </label>
              <input
                id="profile-current-password"
                v-model="form.current_password"
                type="password"
                autocomplete="current-password"
                class="mt-1 min-h-11 w-full rounded-control border border-line-strong bg-surface px-3 text-sm focus:border-accent-focus focus:outline-none"
                data-test="profile-current-password"
              >
              <p
                v-if="errors.current_password"
                class="mt-1 text-sm text-danger"
              >
                {{ errors.current_password }}
              </p>
            </div>

            <div>
              <label
                for="profile-new-password"
                class="block text-sm font-medium text-ink-strong"
              >
                {{ t('auth.newPassword') }}
              </label>
              <input
                id="profile-new-password"
                v-model="form.password"
                type="password"
                minlength="8"
                maxlength="255"
                autocomplete="new-password"
                class="mt-1 min-h-11 w-full rounded-control border border-line-strong bg-surface px-3 text-sm focus:border-accent-focus focus:outline-none"
                data-test="profile-new-password"
              >
              <p
                v-if="errors.password"
                class="mt-1 text-sm text-danger"
              >
                {{ errors.password }}
              </p>
            </div>

            <div>
              <label
                for="profile-password-confirmation"
                class="block text-sm font-medium text-ink-strong"
              >
                {{ t('auth.confirmPassword') }}
              </label>
              <input
                id="profile-password-confirmation"
                v-model="form.password_confirmation"
                type="password"
                minlength="8"
                maxlength="255"
                autocomplete="new-password"
                class="mt-1 min-h-11 w-full rounded-control border border-line-strong bg-surface px-3 text-sm focus:border-accent-focus focus:outline-none"
                data-test="profile-password-confirmation"
              >
              <p
                v-if="errors.password_confirmation"
                class="mt-1 text-sm text-danger"
              >
                {{ errors.password_confirmation }}
              </p>
            </div>
          </Disclosure>
        </div>
      </div>

      <p
        v-if="errors.form"
        class="rounded-container bg-danger-surface px-4 py-3 text-sm text-danger-ink-strong"
        role="alert"
        data-test="profile-error"
      >
        {{ errors.form }}
      </p>

      <div
        class="sticky bottom-0 z-10 -mx-4 flex items-center justify-end gap-3 border-t border-line bg-surface px-4 py-3"
        data-test="profile-actions"
      >
        <button
          type="submit"
          class="min-h-11 rounded-control bg-accent px-4 text-sm font-semibold text-on-accent hover:bg-accent-strong disabled:opacity-60"
          :disabled="saving"
          data-test="profile-save"
        >
          {{ saving ? t('common.saving') : t('common.save') }}
        </button>
      </div>
    </form>

    <section
      class="mt-6 rounded-container border border-line bg-surface-raised p-4 sm:p-6"
      data-test="profile-preferences"
    >
      <h2 class="text-h2 font-[var(--weight-heading)]">
        {{ t('profile.preferences') }}
      </h2>
      <p
        class="mt-1 text-small text-ink-subtle"
        data-test="profile-device-scope"
      >
        {{ t('profile.storedOnDevice') }}
      </p>

      <h3 class="mt-5 text-sm font-medium text-ink-strong">
        {{ t('profile.language') }}
      </h3>
      <div class="mt-2 flex flex-wrap gap-2">
        <button
          type="button"
          class="min-h-11 rounded-control border px-3 text-sm font-medium"
          :class="locale === 'en' ? 'border-accent-line bg-accent-surface text-accent-ink-strong' : 'border-line-strong text-ink-strong hover:bg-surface-sunken'"
          data-test="profile-language-en"
          @click="changeLocale('en')"
        >
          {{ t('language.en') }}
        </button>
        <button
          type="button"
          class="min-h-11 rounded-control border px-3 text-sm font-medium"
          :class="locale === 'pt-BR' ? 'border-accent-line bg-accent-surface text-accent-ink-strong' : 'border-line-strong text-ink-strong hover:bg-surface-sunken'"
          data-test="profile-language-pt"
          @click="changeLocale('pt-BR')"
        >
          {{ t('language.ptBR') }}
        </button>
      </div>

      <h3 class="mt-5 text-sm font-medium text-ink-strong">
        {{ t('profile.appearance') }}
      </h3>
      <div class="mt-2">
        <ThemeSwitch
          labels
          test-prefix="profile-theme"
        />
      </div>
    </section>

    <section
      class="mt-6 rounded-container border border-line bg-surface-raised p-4 sm:p-6"
      data-test="profile-sign-out-section"
    >
      <h2 class="text-h2 font-[var(--weight-heading)]">
        {{ t('profile.signOutSection') }}
      </h2>
      <p class="mt-1 text-small text-ink-subtle">
        {{ t('profile.signOutHelp') }}
      </p>
      <button
        type="button"
        class="mt-4 min-h-11 rounded-control border border-danger-line px-4 text-sm font-medium text-danger-strong hover:bg-danger-surface"
        data-test="profile-sign-out"
        @click="handleSignOut"
      >
        {{ t('auth.signOut') }}
      </button>
    </section>
  </section>
</template>
