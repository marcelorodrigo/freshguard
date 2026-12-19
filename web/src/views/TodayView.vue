<script setup lang="ts">
import { computed, onMounted, ref } from 'vue';
import { useI18n } from 'vue-i18n';
import { RouterLink } from 'vue-router';

import TodayLocationPanel from '../components/TodayLocationPanel.vue';
import TodayUrgencyFilter from '../components/TodayUrgencyFilter.vue';

import {
  consumeBatch,
  getRecentlyExpired,
  getReminders,
  type ExpiredBatch,
  type Reminder,
} from '../api';
import { errorMessageKey } from '../errorMessages';
import { addDays, DIGEST_DAYS, localDate } from '../notifications';
import { pushToast } from '../toast';
import { groupByLocation, type TodayRow, type UrgencyCounts } from '../today';

const { t } = useI18n();

const expired = ref<ExpiredBatch[]>([]);
const reminders = ref<Reminder[]>([]);
const loading = ref(false);
const failure = ref('');
/**
 * Batches with a consume in flight, one entry per row. A single id would let a
 * second row's request re-enable the first row while its request still runs.
 */
const consuming = ref(new Set<string>());

function isConsuming(id: string): boolean {
  return consuming.value.has(id);
}

const expiredRows = computed<TodayRow[]>(() =>
  expired.value.map((batch) => ({
    id: batch.id,
    item: batch.item,
    location: batch.location,
    expiresAt: batch.expires_at,
    quantity: batch.quantity,
    kind: 'expired',
  })),
);

/**
 * The same seven-day horizon the reminder digest writes (`DIGEST_DAYS`), so the
 * screen and the notification agree on what "soon" means. A location may notify
 * a month ahead; a row four weeks out is not today's attention.
 */
const soonRows = computed<TodayRow[]>(() => {
  const today = localDate();
  const last = addDays(today, DIGEST_DAYS - 1);

  return reminders.value
    .filter((reminder) => reminder.expires_at >= today && reminder.expires_at <= last)
    .sort((left, right) => left.expires_at.localeCompare(right.expires_at))
    .map((reminder) => ({
      id: reminder.id,
      item: reminder.item,
      location: reminder.location,
      expiresAt: reminder.expires_at,
      quantity: reminder.quantity,
      kind: reminder.expires_at === today ? 'today' : 'soon',
    }));
});

/** Expired first, then expiring soon by date; the tile filter narrows this. */
const allRows = computed<TodayRow[]>(() => [...expiredRows.value, ...soonRows.value]);

const urgencyFilter = ref<TodayRow['kind'] | null>(null);

function toggleUrgency(filter: TodayRow['kind']): void {
  urgencyFilter.value = urgencyFilter.value === filter ? null : filter;
}

/** API read caps: a count at the cap is a lower bound, so the tile says `5+`. */
const RECENTLY_EXPIRED_CAP = 5;
const REMINDERS_CAP = 50;

const counts = computed<UrgencyCounts>(() => {
  const remindersCapped = reminders.value.length >= REMINDERS_CAP;
  return {
    expired: {
      count: expiredRows.value.length,
      capped: expired.value.length >= RECENTLY_EXPIRED_CAP,
    },
    today: {
      count: soonRows.value.filter((row) => row.kind === 'today').length,
      capped: remindersCapped,
    },
    soon: {
      count: soonRows.value.filter((row) => row.kind === 'soon').length,
      capped: remindersCapped,
    },
  };
});

/** Filtering is screen state only: the home keeps no query parameters. */
const visibleLocations = computed(() => {
  const rows =
    urgencyFilter.value === null
      ? allRows.value
      : allRows.value.filter((row) => row.kind === urgencyFilter.value);
  return groupByLocation(rows);
});

/** Counts loads, so a response for an older reload cannot repaint the screen. */
let loadGeneration = 0;

async function load(): Promise<void> {
  const generation = ++loadGeneration;

  loading.value = true;
  failure.value = '';

  try {
    const [newlyExpired, aboutToExpire] = await Promise.all([
      getRecentlyExpired(),
      getReminders(),
    ]);
    if (generation !== loadGeneration) {
      return;
    }
    expired.value = newlyExpired;
    reminders.value = aboutToExpire;
  } catch (error) {
    if (generation !== loadGeneration) {
      return;
    }
    expired.value = [];
    reminders.value = [];
    urgencyFilter.value = null;
    failure.value = t(errorMessageKey(error));
  } finally {
    if (generation === loadGeneration) {
      loading.value = false;
    }
  }
}

onMounted(load);

async function consume(row: TodayRow): Promise<void> {
  // A second request for the same Batch would consume two portions, not one.
  if (isConsuming(row.id)) {
    return;
  }
  consuming.value.add(row.id);

  try {
    await consumeBatch(row.id);
    pushToast({
      level: 'success',
      title: t('quickConsume.consumedTitle'),
      body: t('quickConsume.consumedBody', { item: row.item.name }),
    });
    await load();
  } catch (error) {
    pushToast({
      level: 'error',
      title: t('quickConsume.unavailableTitle'),
      body: t(errorMessageKey(error)),
    });
  } finally {
    consuming.value.delete(row.id);
  }
}
</script>

<template>
  <section>
    <div class="flex flex-wrap items-end justify-between gap-3">
      <div>
        <h1 class="text-h1 font-[var(--weight-heading)] tracking-[var(--tracking-heading)]">
          {{ t('today.title') }}
        </h1>
        <p class="mt-1 text-small text-ink-subtle">
          {{ t('today.caption') }}
        </p>
      </div>

      <div class="flex flex-wrap items-center gap-2">
        <RouterLink
          to="/quick-consume"
          class="inline-flex min-h-11 items-center rounded-control bg-accent px-4 py-2 text-sm font-semibold text-on-accent hover:bg-accent-strong"
          data-test="today-find-consume"
        >
          {{ t('today.findConsume') }}
        </RouterLink>
        <RouterLink
          to="/items/new"
          class="inline-flex min-h-11 items-center rounded-control border border-line-strong bg-surface-raised px-4 py-2 text-sm font-semibold text-ink hover:bg-surface-muted"
          data-test="today-add-item"
        >
          {{ t('today.addItem') }}
        </RouterLink>
      </div>
    </div>

    <output
      v-if="loading"
      id="today-loading"
      class="mt-4 block text-sm text-ink-subtle"
      data-test="today-loading"
    >
      {{ t('today.loading') }}
    </output>

    <div
      v-if="loading"
      class="mt-3 space-y-2"
      aria-hidden="true"
    >
      <div
        v-for="row in 3"
        :key="row"
        class="h-14 rounded-container bg-surface-muted motion-safe:animate-pulse"
      />
    </div>

    <div
      v-if="failure"
      class="mt-4 flex flex-wrap items-center gap-3 rounded-container bg-danger-surface px-4 py-3 text-sm text-danger-ink-strong"
      role="alert"
      data-test="today-error"
    >
      <span>{{ failure }}</span>
      <button
        type="button"
        class="min-h-11 rounded-control border border-danger-line-strong px-3 py-1 font-medium hover:bg-danger-surface-strong"
        data-test="today-retry"
        @click="load"
      >
        {{ t('common.retry') }}
      </button>
    </div>

    <template v-if="!loading && !failure">
      <div
        v-if="allRows.length === 0"
        class="mt-4 rounded-container border border-line bg-surface-raised px-6 py-12 text-center"
        data-test="today-empty"
      >
        <p class="text-base font-semibold">
          {{ t('today.nothing') }}
        </p>
        <p class="mt-1 text-sm text-ink-subtle">
          {{ t('today.horizon') }}
        </p>
      </div>

      <template v-else>
        <TodayUrgencyFilter
          :counts="counts"
          :active="urgencyFilter"
          @toggle="toggleUrgency"
        />

        <p
          v-if="visibleLocations.length === 0"
          class="mt-4 rounded-container border border-line bg-surface px-6 py-10 text-center text-small text-ink-subtle"
          data-test="today-filter-empty"
        >
          {{ t('today.filterEmpty') }}
        </p>

        <div
          v-else
          class="mt-4 grid gap-3 sm:grid-cols-2"
          data-test="today-locations"
        >
          <TodayLocationPanel
            v-for="location in visibleLocations"
            :key="location.id"
            :location="location"
            :consuming="isConsuming"
            @consume="consume"
          />
        </div>
      </template>
    </template>
  </section>
</template>
