<script setup lang="ts">
import { computed, onMounted, ref } from 'vue';
import { useI18n } from 'vue-i18n';
import { RouterLink } from 'vue-router';

import {
  consumeBatch,
  getRecentlyExpired,
  getReminders,
  type ExpiredBatch,
  type Reminder,
} from '../api';
import { errorMessageKey } from '../errorMessages';
import { formatDate } from '../format';
import { addDays, DIGEST_DAYS, localDate } from '../notifications';
import { pushToast } from '../toast';

const { t, locale } = useI18n();

const expired = ref<ExpiredBatch[]>([]);
const reminders = ref<Reminder[]>([]);
const loading = ref(false);
const failure = ref('');
const consuming = ref<string | null>(null);

/** A row on Today, whichever read it came from. Both are Batches. */
interface TodayRow {
  id: string;
  item: { id: string; name: string };
  location: { id: string; name: string };
  expiresAt: string;
  quantity: number;
  kind: 'expired' | 'today' | 'soon';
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

/** Expiring soon, grouped Today, Tomorrow, then weekday and date. */
const soonGroups = computed(() => {
  const groups: { date: string; label: string; rows: TodayRow[] }[] = [];

  for (const row of soonRows.value) {
    const group = groups.find((candidate) => candidate.date === row.expiresAt);
    if (group === undefined) {
      groups.push({ date: row.expiresAt, label: groupLabel(row.expiresAt), rows: [row] });
    } else {
      group.rows.push(row);
    }
  }

  return groups;
});

function groupLabel(date: string): string {
  const today = localDate();
  if (date === today) {
    return t('today.today');
  }
  if (date === addDays(today, 1)) {
    return t('today.tomorrow');
  }

  const weekday = new Intl.DateTimeFormat(locale.value, {
    weekday: 'long',
    day: 'numeric',
    month: 'short',
    timeZone: 'UTC',
  });
  return weekday.format(new Date(`${date}T00:00:00Z`));
}

function statusWord(row: TodayRow): string {
  if (row.kind === 'expired') {
    return t('today.statusExpired');
  }
  return row.kind === 'today' ? t('today.statusToday') : t('today.statusSoon');
}

/** ADR 0002: "soon" is today's mark as a ring, so the legend stays three colours. */
function markClass(row: TodayRow): string {
  if (row.kind === 'expired') {
    return 'bg-mark-expired';
  }
  if (row.kind === 'today') {
    return 'bg-mark-today';
  }
  return 'border-[1.5px] border-mark-today';
}

async function load(): Promise<void> {
  loading.value = true;
  failure.value = '';

  try {
    const [newlyExpired, aboutToExpire] = await Promise.all([
      getRecentlyExpired(),
      getReminders(),
    ]);
    expired.value = newlyExpired;
    reminders.value = aboutToExpire;
  } catch (error) {
    expired.value = [];
    reminders.value = [];
    failure.value = t(errorMessageKey(error));
  } finally {
    loading.value = false;
  }
}

onMounted(load);

async function consume(row: TodayRow): Promise<void> {
  consuming.value = row.id;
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
    consuming.value = null;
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
          class="inline-flex min-h-11 items-center rounded-control border border-line-strong bg-surface-raised px-4 py-2 text-sm font-semibold text-ink-strong hover:bg-surface-muted"
          data-test="today-add-item"
        >
          {{ t('today.addItem') }}
        </RouterLink>
      </div>
    </div>

    <p
      v-if="loading"
      class="mt-4 text-sm text-ink-subtle"
      role="status"
      data-test="today-loading"
    >
      {{ t('today.loading') }}
    </p>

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

    <div
      v-if="!loading && !failure && expiredRows.length === 0 && soonRows.length === 0"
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

    <section
      v-if="!loading && expiredRows.length > 0"
      class="mt-6"
      data-test="today-expired"
    >
      <h2 class="text-h2 font-[var(--weight-heading)]">
        {{ t('today.expired') }}
      </h2>
      <ul class="mt-2 divide-y divide-line rounded-container border border-line bg-surface-raised">
        <li
          v-for="row in expiredRows"
          :key="row.id"
          class="flex flex-wrap items-center gap-x-3 gap-y-1 px-4 py-3 min-h-14"
          data-test="today-row"
        >
          <span
            class="size-2.5 shrink-0 rounded-full"
            :class="markClass(row)"
            aria-hidden="true"
          />
          <RouterLink
            :to="{ name: 'item-edit', params: { id: row.item.id } }"
            class="font-medium text-accent hover:underline"
            data-test="today-item"
          >
            {{ row.item.name }}
          </RouterLink>
          <span class="text-sm text-ink-muted">{{ row.location.name }}</span>
          <span class="text-sm text-ink-muted">{{ t('common.quantity') }} {{ row.quantity }}</span>
          <span
            class="text-xs font-semibold tracking-[var(--tracking-label)] uppercase text-danger-ink"
            data-test="today-status"
          >{{ statusWord(row) }}</span>
          <time
            :datetime="row.expiresAt"
            class="text-sm text-ink-muted"
          >{{ formatDate(row.expiresAt) }}</time>
          <button
            type="button"
            class="ml-auto min-h-11 rounded-control border border-line-strong px-3 py-1 text-sm font-medium text-ink-strong hover:bg-surface-muted disabled:opacity-60"
            :disabled="consuming === row.id"
            :aria-label="`${t('today.consume')}: ${row.item.name}, ${row.location.name}, ${formatDate(row.expiresAt)}`"
            data-test="today-consume"
            @click="consume(row)"
          >
            {{ t('today.consume') }}
          </button>
        </li>
      </ul>
    </section>

    <section
      v-if="!loading && soonGroups.length > 0"
      class="mt-6"
      data-test="today-soon"
    >
      <h2 class="text-h2 font-[var(--weight-heading)]">
        {{ t('today.expiringSoon') }}
      </h2>

      <div
        v-for="group in soonGroups"
        :key="group.date"
        class="mt-3"
      >
        <h3 class="text-sm font-semibold text-ink-strong">
          {{ group.label }}
        </h3>
        <ul class="mt-1 divide-y divide-line rounded-container border border-line bg-surface-raised">
          <li
            v-for="row in group.rows"
            :key="row.id"
            class="flex flex-wrap items-center gap-x-3 gap-y-1 px-4 py-3 min-h-14"
            data-test="today-row"
          >
            <span
              class="size-2.5 shrink-0 rounded-full"
              :class="markClass(row)"
              aria-hidden="true"
            />
            <RouterLink
              :to="{ name: 'item-edit', params: { id: row.item.id } }"
              class="font-medium text-accent hover:underline"
              data-test="today-item"
            >
              {{ row.item.name }}
            </RouterLink>
            <span class="text-sm text-ink-muted">{{ row.location.name }}</span>
            <span class="text-sm text-ink-muted">{{ t('common.quantity') }} {{ row.quantity }}</span>
            <span
              class="text-xs font-semibold tracking-[var(--tracking-label)] uppercase text-warn-ink"
              data-test="today-status"
            >{{ statusWord(row) }}</span>
            <time
              :datetime="row.expiresAt"
              class="text-sm text-ink-muted"
            >{{ formatDate(row.expiresAt) }}</time>
            <button
              type="button"
              class="ml-auto min-h-11 rounded-control border border-line-strong px-3 py-1 text-sm font-medium text-ink-strong hover:bg-surface-muted disabled:opacity-60"
              :disabled="consuming === row.id"
              :aria-label="`${t('today.consume')}: ${row.item.name}, ${row.location.name}, ${formatDate(row.expiresAt)}`"
              data-test="today-consume"
              @click="consume(row)"
            >
              {{ t('today.consume') }}
            </button>
          </li>
        </ul>
      </div>
    </section>
  </section>
</template>
