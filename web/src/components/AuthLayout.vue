<script setup lang="ts">
defineProps<{
  title: string;
  intro?: string;
}>();
</script>

<template>
  <main class="flex min-h-screen items-center justify-center bg-surface-sunken p-6">
    <section
      class="w-full max-w-md rounded-2xl bg-surface-raised p-8 shadow-sm ring-1 ring-line"
      data-test="auth-card"
    >
      <p class="text-sm font-medium text-accent">
        {{ $t('app.title') }}
      </p>
      <h1 class="mt-2 text-2xl font-semibold tracking-tight text-ink">
        {{ title }}
      </h1>
      <p
        v-if="intro"
        class="mt-2 text-sm text-ink-subtle"
      >
        {{ intro }}
      </p>

      <div class="mt-6">
        <slot />
      </div>
    </section>
  </main>
</template>
