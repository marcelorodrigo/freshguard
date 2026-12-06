<script setup lang="ts">
import { computed, onMounted, onUnmounted } from 'vue';
import { useI18n } from 'vue-i18n';
import { RouterLink, RouterView, useRoute, useRouter } from 'vue-router';

import { setLocale, type Locale } from '../i18n';
import { syncNotifications } from '../notifications';
import { session, signOut } from '../session';
import { pushToast } from '../toast';
import ThemeSwitch from './ThemeSwitch.vue';

const { t, locale } = useI18n();
const route = useRoute();
const router = useRouter();

const user = computed(() => session.user);

/** The three destinations, in one order at every width (ADR 0003 §3). */
const DESTINATIONS = [
  { name: 'today', to: '/', label: 'nav.today' },
  { name: 'items', to: '/items', label: 'nav.items' },
  { name: 'locations', to: '/locations', label: 'nav.locations' },
] as const;

function isCurrent(name: string): boolean {
  return route.name === name;
}

/** At the 320 px floor the account is an initials avatar; the name waits for room. */
const initials = computed(() =>
  (user.value?.name ?? '')
    .split(/\s+/)
    .filter(Boolean)
    .slice(0, 2)
    .map((part) => part[0]?.toUpperCase() ?? '')
    .join(''),
);

/** One warning per visit is enough: the answer is not going to change by itself. */
let warnedAboutNotifications = false;

/**
 * The phone computes nothing on its own: the SPA hands it the schedule on every
 * load and on resume, and the shell owns the alarms from there.
 */
function refreshReminders(): void {
  void syncNotifications().then((outcome) => {
    if (outcome === 'denied' && !warnedAboutNotifications) {
      warnedAboutNotifications = true;
      pushToast({ level: 'warning', title: t('notifications.off') });
    }
  });
}

function onVisibilityChange(): void {
  if (document.visibilityState === 'visible') {
    refreshReminders();
  }
}

onMounted(() => {
  refreshReminders();
  document.addEventListener('visibilitychange', onVisibilityChange);
});

onUnmounted(() => {
  document.removeEventListener('visibilitychange', onVisibilityChange);
});

function changeLocale(next: Locale): void {
  setLocale(next);
}

async function handleSignOut(): Promise<void> {
  try {
    await signOut();
  } catch {
    // Local state is already cleared; the redirect must still happen.
  }
  await router.replace('/login');
}
</script>

<template>
  <div class="min-h-screen bg-surface-sunken text-ink">
    <a
      href="#main"
      class="sr-only focus:not-sr-only focus:absolute focus:top-2 focus:left-2 focus:z-50 focus:rounded-control focus:bg-surface-raised focus:px-3 focus:py-2 focus:text-ink-strong"
      data-test="skip-link"
    >
      {{ t('app.skipToContent') }}
    </a>

    <header class="flex h-14 items-center gap-2 border-b border-line bg-surface px-3 sm:h-16 sm:gap-3 sm:px-6">
      <RouterLink
        to="/"
        class="truncate text-base font-semibold tracking-tight text-accent sm:text-lg"
        data-test="brand"
      >
        {{ t('app.title') }}
      </RouterLink>

      <div class="ml-auto flex items-center gap-1 sm:gap-2">
        <ThemeSwitch />

        <details class="relative">
          <summary
            class="flex min-w-0 cursor-pointer list-none items-center gap-2 rounded-control px-2 py-1.5 text-sm font-medium text-ink-strong hover:bg-surface-muted sm:px-3"
          >
            <span
              class="grid size-8 place-items-center rounded-full bg-accent-surface text-xs font-semibold text-accent-ink"
              aria-hidden="true"
            >{{ initials }}</span>
            <span class="hidden max-w-40 truncate min-[480px]:inline">{{ user?.name }}</span>
            <svg
              class="hidden size-4 text-ink-faint sm:block"
              viewBox="0 0 20 20"
              fill="currentColor"
              aria-hidden="true"
            >
              <path
                fill-rule="evenodd"
                d="M5.22 8.22a.75.75 0 0 1 1.06 0L10 11.94l3.72-3.72a.75.75 0 1 1 1.06 1.06l-4.25 4.25a.75.75 0 0 1-1.06 0L5.22 9.28a.75.75 0 0 1 0-1.06Z"
                clip-rule="evenodd"
              />
            </svg>
            <span class="sr-only">{{ t('app.menu') }}</span>
          </summary>

          <div class="absolute right-0 z-50 mt-2 w-64 rounded-container border border-line bg-surface-raised py-2 shadow-raised">
            <div class="border-b border-line-muted px-4 pb-3">
              <p class="truncate text-sm font-semibold">
                {{ user?.name }}
              </p>
              <p class="truncate text-xs text-ink-subtle">
                {{ user?.email }}
              </p>
            </div>

            <div class="space-y-1 border-b border-line-muted px-2 py-2">
              <RouterLink
                v-if="user?.is_admin"
                to="/users"
                class="block rounded px-2 py-2 text-sm font-medium text-ink-strong hover:bg-surface-muted"
                data-test="members-link"
              >
                {{ t('nav.members') }}
              </RouterLink>
              <RouterLink
                to="/profile"
                class="block rounded px-2 py-2 text-sm font-medium text-ink-strong hover:bg-surface-muted"
                data-test="profile-link"
              >
                {{ t('profile.title') }}
              </RouterLink>
            </div>

            <div class="border-b border-line-muted px-4 py-3">
              <p class="text-xs font-semibold tracking-wide text-ink-faint uppercase">
                {{ t('profile.language') }}
              </p>
              <button
                type="button"
                class="mt-2 block w-full rounded px-2 py-1 text-left text-sm hover:bg-surface-muted"
                :class="locale === 'en' ? 'font-semibold text-accent' : 'text-ink-strong'"
                @click="changeLocale('en')"
              >
                {{ t('language.en') }}
              </button>
              <button
                type="button"
                class="block w-full rounded px-2 py-1 text-left text-sm hover:bg-surface-muted"
                :class="locale === 'pt-BR' ? 'font-semibold text-accent' : 'text-ink-strong'"
                @click="changeLocale('pt-BR')"
              >
                {{ t('language.ptBR') }}
              </button>
            </div>

            <div class="px-2 pt-2">
              <button
                type="button"
                class="block w-full rounded px-2 py-2 text-left text-sm font-medium text-danger-strong hover:bg-danger-surface"
                data-test="shell-sign-out"
                @click="handleSignOut"
              >
                {{ t('auth.signOut') }}
              </button>
            </div>
          </div>
        </details>
      </div>
    </header>

    <!--
      Destinations precede `main` in the DOM while the compact bar sits at the
      bottom of the screen: focus reaches them before the content, and the skip
      link is what makes content first for anyone who wants it (ADR 0003 §7).
    -->
    <div class="md:flex">
      <nav
        :aria-label="t('nav.primary')"
        class="fixed inset-x-0 bottom-0 z-40 flex border-t border-line bg-surface-raised md:sticky md:top-0 md:inset-x-auto md:bottom-auto md:h-screen md:w-[232px] md:shrink-0 md:flex-col md:border-t-0 md:border-r"
        data-test="destinations"
      >
        <RouterLink
          v-for="destination in DESTINATIONS"
          :key="destination.name"
          :to="destination.to"
          class="flex min-h-14 flex-1 flex-col items-center justify-center gap-0.5 px-2 py-2 text-xs sm:text-sm md:min-h-0 md:flex-none md:flex-row md:justify-start md:gap-3 md:px-5 md:py-3"
          :class="isCurrent(destination.name) ? 'bg-accent-surface font-semibold text-accent-ink' : 'font-medium text-ink hover:bg-surface-muted'"
          :aria-current="isCurrent(destination.name) ? 'page' : undefined"
          :data-test="`destination-${destination.name}`"
        >
          {{ t(destination.label) }}
        </RouterLink>
      </nav>

      <main
        id="main"
        tabindex="-1"
        class="min-w-0 flex-1 p-4 pb-24 sm:p-6 md:pb-6"
      >
        <RouterView />
      </main>
    </div>
  </div>
</template>
