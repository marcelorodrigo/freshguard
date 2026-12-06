<script setup lang="ts">
defineProps<{
  title: string;
  intro?: string;
}>();

/*
  ADR 0007 §9: one frame for `/setup`, `/login`, `/password-reset/:token` and
  `/change-password` — brand, `h1`, an optional intro, the fields, one primary
  action and one secondary sentence. No card: a page that happens to be signed
  out is not a dialog, so there is no raised sheet and no shadow, only a column
  of at most 384 px that is top-aligned below 768 px and centred above it.
*/
</script>

<template>
  <main class="min-h-screen bg-surface px-6 pt-10 pb-16 md:flex md:items-center md:justify-center md:py-16">
    <section
      class="w-full max-w-sm"
      data-test="auth-frame"
    >
      <p class="text-sm font-medium text-accent">
        {{ $t('app.title') }}
      </p>
      <h1 class="mt-2 text-h1 font-[var(--weight-heading)] tracking-[var(--tracking-heading)] text-ink">
        {{ title }}
      </h1>
      <p
        v-if="intro"
        class="mt-2 text-small text-ink-subtle"
      >
        {{ intro }}
      </p>

      <div class="mt-6">
        <slot />
      </div>

      <div
        v-if="$slots.secondary"
        class="mt-6 text-small text-ink-subtle"
        data-test="auth-secondary"
      >
        <slot name="secondary" />
      </div>
    </section>
  </main>
</template>
