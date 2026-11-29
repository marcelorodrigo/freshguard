<script setup lang="ts">
import { computed, reactive, ref } from 'vue';
import { useI18n } from 'vue-i18n';
import { useRouter } from 'vue-router';

import {
  runMigration,
  type MigrationAccount,
  type MigrationReport,
} from '../api';
import AuthLayout from '../components/AuthLayout.vue';
import ConfirmDialog from '../components/ConfirmDialog.vue';
import { errorMessageKey } from '../errorMessages';
import { session } from '../session';
import { pushToast } from '../toast';

/** Where the data comes from: the Laravel database, or files it exported. */
type Source = 'database' | 'files';

const MIGRATION_EXPORT_FILES = [
  'manifest.json',
  'users.json',
  'locations.json',
  'items.json',
  'batches.json',
];

const { t } = useI18n();
const router = useRouter();

const source = ref<Source>('database');
const database = reactive({
  host: '',
  port: 3306,
  database: '',
  username: '',
  password: '',
});
const files = ref<File[]>([]);
const report = ref<MigrationReport | null>(null);
const accounts = ref<MigrationAccount[]>([]);
const failure = ref('');
const running = ref(false);
const confirming = ref(false);
const copied = ref('');

/** The selection a clean dry run proved, so changing it disables Import. */
const provenSignature = ref('');

/** Bumped on every selection change, so a late answer cannot prove a new one. */
const generation = ref(0);

/** Identifies the current selection; a dry run proves exactly one of these. */
const signature = computed(() => {
  if (source.value === 'database') {
    return [
      'mysql',
      database.host.trim(),
      String(database.port),
      database.database.trim(),
      database.username.trim(),
      database.password,
    ].join('\u0000');
  }

  return files.value
    .map((file) => `${file.name}:${file.size}`)
    .join('\u0000');
});

const ready = computed(() => {
  if (source.value === 'database') {
    return database.host.trim() !== '' && database.database.trim() !== '';
  }

  const names = files.value.map((file) => file.name);
  const archive = names.length === 1 && (names[0] ?? '').endsWith('.zip');

  return archive || MIGRATION_EXPORT_FILES.every((name) => names.includes(name));
});

const dryRunClean = computed(
  () => report.value !== null && report.value.dry_run && report.value.ok,
);

const canImport = computed(
  () =>
    dryRunClean.value &&
    provenSignature.value === signature.value &&
    ready.value &&
    !running.value,
);

const finished = computed(
  () => report.value !== null && !report.value.dry_run && report.value.ok,
);

function resetReport(): void {
  generation.value += 1;
  report.value = null;
  accounts.value = [];
  failure.value = '';
  copied.value = '';
}

function chooseSource(next: Source): void {
  source.value = next;
  resetReport();
}

function pickFiles(event: Event): void {
  const input = event.target as HTMLInputElement;
  files.value = Array.from(input.files ?? []);
  resetReport();
}

async function run(dryRun: boolean): Promise<void> {
  if (running.value) {
    return;
  }

  const proven = signature.value;
  const started = generation.value;
  failure.value = '';
  running.value = true;

  try {
    const result = await runMigration(
      dryRun,
      source.value === 'database'
        ? {
            database: {
              kind: 'mysql',
              host: database.host.trim(),
              port: database.port,
              database: database.database.trim(),
              username: database.username.trim(),
              password: database.password,
            },
          }
        : { files: files.value },
    );

    if (started !== generation.value) {
      // The selection changed while the run was in flight; this report belongs
      // to a source nobody is looking at any more.
      return;
    }

    report.value = result;
    if (dryRun) {
      provenSignature.value = result.ok ? proven : '';
    } else {
      provenSignature.value = '';
      accounts.value = result.accounts ?? [];
      if (result.ok) {
        // The setup flag the router gated on is now stale: accounts exist. A
        // run whose checks failed rolled back, so it must stay true.
        session.setupRequired = false;
        pushToast({ level: 'success', title: t('migration.imported') });
      }
    }
  } catch (error) {
    if (started !== generation.value) {
      return;
    }

    report.value = null;
    provenSignature.value = '';
    failure.value = t(errorMessageKey(error));
  } finally {
    running.value = false;
  }
}

function askImport(): void {
  if (!canImport.value) {
    return;
  }

  confirming.value = true;
}

async function confirmImport(): Promise<void> {
  confirming.value = false;
  await run(false);
}

async function continueToSignIn(): Promise<void> {
  session.user = null;
  session.setupRequired = false;
  session.loaded = true;
  await router.replace('/login');
}

async function copy(link: string): Promise<void> {
  try {
    await navigator.clipboard.writeText(link);
    copied.value = link;
  } catch {
    // A browser without clipboard access still shows the link itself.
    copied.value = '';
  }
}

function statusLabel(status: string): string {
  switch (status) {
    case 'ok':
      return t('migration.status.ok');
    case 'fail':
      return t('migration.status.fail');
    case 'inform':
      return t('migration.status.inform');
    default:
      return status;
  }
}

/** Names an orphan check; an unknown code is shown as the server sent it. */
function orphanLabel(kind: string): string {
  switch (kind) {
    case 'batches_without_item':
      return t('migration.orphans.batchesWithoutItem');
    case 'batches_without_location':
      return t('migration.orphans.batchesWithoutLocation');
    case 'items_without_batches':
      return t('migration.orphans.itemsWithoutBatches');
    default:
      return kind;
  }
}

/** Names a repair; an unknown code is shown as the server sent it. */
function repairLabel(kind: string): string {
  switch (kind) {
    case 'location_parents_cleared':
      return t('migration.repairs.locationParentsCleared');
    case 'batches_quantity_non_positive':
      return t('migration.repairs.batchesQuantityNonPositive');
    case 'batches_missing_item':
      return t('migration.repairs.batchesMissingItem');
    case 'batches_missing_location':
      return t('migration.repairs.batchesMissingLocation');
    case 'batches_unusable_date':
      return t('migration.repairs.batchesUnusableDate');
    default:
      return kind;
  }
}

function statusClass(status: string): string {
  switch (status) {
    case 'ok':
      return 'text-emerald-700';
    case 'fail':
      return 'text-red-700';
    default:
      return 'text-amber-700';
  }
}
</script>

<template>
  <AuthLayout
    :title="t('migration.title')"
    :intro="t('migration.intro')"
  >
    <div data-test="migration">
      <fieldset
        v-if="!finished"
        class="mb-5"
      >
        <legend class="text-sm font-medium text-slate-700">
          {{ t('migration.source') }}
        </legend>
        <div class="mt-2 flex gap-2">
          <button
            type="button"
            class="rounded-lg border px-3 py-2 text-sm font-medium"
            :class="source === 'database'
              ? 'border-emerald-600 bg-emerald-50 text-emerald-800'
              : 'border-slate-300 text-slate-700 hover:bg-slate-50'"
            :aria-pressed="source === 'database'"
            :disabled="running"
            data-test="source-database"
            @click="chooseSource('database')"
          >
            {{ t('migration.sourceDatabase') }}
          </button>
          <button
            type="button"
            class="rounded-lg border px-3 py-2 text-sm font-medium"
            :class="source === 'files'
              ? 'border-emerald-600 bg-emerald-50 text-emerald-800'
              : 'border-slate-300 text-slate-700 hover:bg-slate-50'"
            :aria-pressed="source === 'files'"
            :disabled="running"
            data-test="source-files"
            @click="chooseSource('files')"
          >
            {{ t('migration.sourceFiles') }}
          </button>
        </div>
      </fieldset>

      <form
        v-if="!finished && source === 'database'"
        class="space-y-4"
        @submit.prevent="run(true)"
      >
        <div>
          <label
            for="migration-host"
            class="block text-sm font-medium text-slate-700"
          >
            {{ t('migration.host') }}
          </label>
          <input
            id="migration-host"
            v-model="database.host"
            type="text"
            required
            autocomplete="off"
            class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-emerald-500 focus:outline-none"
            data-test="migration-host"
            @input="resetReport()"
          >
          <p class="mt-1 text-xs text-slate-500">
            {{ t('migration.hostHelp') }}
          </p>
        </div>

        <div class="grid gap-4 sm:grid-cols-2">
          <div>
            <label
              for="migration-port"
              class="block text-sm font-medium text-slate-700"
            >
              {{ t('migration.port') }}
            </label>
            <input
              id="migration-port"
              v-model.number="database.port"
              type="number"
              min="1"
              max="65535"
              class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-emerald-500 focus:outline-none"
              data-test="migration-port"
              @input="resetReport()"
            >
          </div>
          <div>
            <label
              for="migration-database"
              class="block text-sm font-medium text-slate-700"
            >
              {{ t('migration.databaseName') }}
            </label>
            <input
              id="migration-database"
              v-model="database.database"
              type="text"
              required
              autocomplete="off"
              class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-emerald-500 focus:outline-none"
              data-test="migration-database"
              @input="resetReport()"
            >
          </div>
        </div>

        <div class="grid gap-4 sm:grid-cols-2">
          <div>
            <label
              for="migration-username"
              class="block text-sm font-medium text-slate-700"
            >
              {{ t('migration.username') }}
            </label>
            <input
              id="migration-username"
              v-model="database.username"
              type="text"
              autocomplete="off"
              class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-emerald-500 focus:outline-none"
              data-test="migration-username"
              @input="resetReport()"
            >
          </div>
          <div>
            <label
              for="migration-password"
              class="block text-sm font-medium text-slate-700"
            >
              {{ t('migration.password') }}
            </label>
            <input
              id="migration-password"
              v-model="database.password"
              type="password"
              autocomplete="new-password"
              class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-emerald-500 focus:outline-none"
              data-test="migration-password"
              @input="resetReport()"
            >
          </div>
        </div>

        <p class="text-xs text-slate-500">
          {{ t('migration.credentialsHelp') }}
        </p>

        <div class="flex items-center justify-end gap-3">
          <button
            type="submit"
            class="rounded-lg border border-slate-300 px-4 py-2 text-sm font-medium text-slate-700 hover:bg-slate-50 disabled:opacity-60"
            :disabled="running"
            data-test="migration-dry-run"
          >
            {{ running ? t('migration.running') : t('migration.dryRun') }}
          </button>
          <button
            type="button"
            class="rounded-lg bg-emerald-700 px-4 py-2 text-sm font-semibold text-white hover:bg-emerald-800 disabled:opacity-60"
            :disabled="!canImport"
            data-test="migration-import"
            @click="askImport"
          >
            {{ t('migration.import') }}
          </button>
        </div>
      </form>

      <form
        v-else-if="!finished"
        class="space-y-4"
        @submit.prevent="run(true)"
      >
        <div>
          <label
            for="migration-files"
            class="block text-sm font-medium text-slate-700"
          >
            {{ t('migration.fileLabel') }}
          </label>
          <input
            id="migration-files"
            type="file"
            multiple
            accept=".json,.zip"
            :disabled="running"
            class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-sm file:mr-3 file:rounded file:border-0 file:bg-slate-100 file:px-2 file:py-1 file:text-sm"
            data-test="migration-files"
            @change="pickFiles"
          >
          <p class="mt-1 text-xs text-slate-500">
            {{ t('migration.fileHelp') }}
          </p>
          <p
            v-if="files.length > 0"
            class="mt-1 text-xs text-slate-600"
            data-test="migration-files-chosen"
          >
            {{ t('migration.filesChosen', { count: files.length }) }}
          </p>
        </div>

        <div class="flex items-center justify-end gap-3">
          <button
            type="submit"
            class="rounded-lg border border-slate-300 px-4 py-2 text-sm font-medium text-slate-700 hover:bg-slate-50 disabled:opacity-60"
            :disabled="running || !ready"
            data-test="migration-dry-run"
          >
            {{ running ? t('migration.running') : t('migration.dryRun') }}
          </button>
          <button
            type="button"
            class="rounded-lg bg-emerald-700 px-4 py-2 text-sm font-semibold text-white hover:bg-emerald-800 disabled:opacity-60"
            :disabled="!canImport"
            data-test="migration-import"
            @click="askImport"
          >
            {{ t('migration.import') }}
          </button>
        </div>
      </form>

      <p
        v-if="!dryRunClean && !finished"
        class="mt-3 text-xs text-slate-500"
        data-test="migration-dry-run-hint"
      >
        {{ t('migration.dryRunFirst') }}
      </p>

      <p
        v-if="failure"
        class="mt-4 rounded-lg bg-red-50 px-3 py-2 text-sm text-red-700"
        role="alert"
        data-test="migration-error"
      >
        {{ failure }}
      </p>

      <section
        v-if="report"
        class="mt-6 space-y-6"
        data-test="migration-report"
      >
        <header>
          <h2 class="text-lg font-semibold">
            {{ t('migration.report') }}
          </h2>
          <p
            class="mt-1 inline-block rounded-full px-3 py-1 text-xs font-semibold"
            :class="!report.ok
              ? 'bg-red-50 text-red-700'
              : report.dry_run
                ? 'bg-slate-100 text-slate-700'
                : 'bg-emerald-50 text-emerald-800'"
            data-test="migration-badge"
          >
            {{ !report.ok
              ? t('migration.failBadge')
              : report.dry_run
                ? t('migration.dryRunBadge')
                : t('migration.okBadge') }}
          </p>
        </header>

        <div class="overflow-x-auto rounded-xl border border-slate-200">
          <table class="min-w-full divide-y divide-slate-200 text-sm">
            <thead class="bg-slate-50">
              <tr>
                <th class="px-3 py-2 text-left font-semibold text-slate-600">
                  {{ t('migration.tables.name') }}
                </th>
                <th class="px-3 py-2 text-left font-semibold text-slate-600">
                  {{ t('migration.tables.exported') }}
                </th>
                <th class="px-3 py-2 text-left font-semibold text-slate-600">
                  {{ t('migration.tables.imported') }}
                </th>
                <th class="px-3 py-2 text-left font-semibold text-slate-600">
                  {{ t('migration.tables.dropped') }}
                </th>
                <th class="px-3 py-2 text-left font-semibold text-slate-600">
                  {{ t('migration.tables.status') }}
                </th>
              </tr>
            </thead>
            <tbody class="divide-y divide-slate-100">
              <tr
                v-for="row in report.tables"
                :key="row.table"
                data-test="migration-table-row"
              >
                <td class="px-3 py-2 font-medium">
                  {{ row.table }}
                </td>
                <td class="px-3 py-2 tabular-nums">
                  {{ row.exported }}
                </td>
                <td class="px-3 py-2 tabular-nums">
                  {{ row.imported }}
                </td>
                <td class="px-3 py-2 tabular-nums">
                  {{ row.dropped }}
                </td>
                <td
                  class="px-3 py-2 font-medium"
                  :class="statusClass(row.status)"
                >
                  {{ statusLabel(row.status) }}
                </td>
              </tr>
            </tbody>
          </table>
        </div>

        <div data-test="migration-quantity">
          <h3 class="text-sm font-semibold">
            {{ t('migration.quantity.title') }}
          </h3>
          <p class="mt-1 text-sm text-slate-700">
            {{ t('migration.quantity.checked') }}: {{ report.quantity.checked }} ·
            {{ t('migration.quantity.mismatched') }}: {{ report.quantity.mismatched }}
          </p>
          <ul
            v-if="report.quantity.mismatches && report.quantity.mismatches.length > 0"
            class="mt-2 space-y-1 text-sm text-amber-800"
          >
            <li
              v-for="mismatch in report.quantity.mismatches"
              :key="mismatch.item_id"
            >
              {{ mismatch.item_name }}: {{ t('migration.quantity.exported') }}
              {{ mismatch.exported }}, {{ t('migration.quantity.computed') }}
              {{ mismatch.computed }}
            </li>
          </ul>
        </div>

        <div data-test="migration-orphans">
          <h3 class="text-sm font-semibold">
            {{ t('migration.orphans.title') }}
          </h3>
          <ul class="mt-1 space-y-1 text-sm">
            <li
              v-for="orphan in report.orphans"
              :key="orphan.kind"
              :class="statusClass(orphan.status)"
            >
              {{ orphanLabel(orphan.kind) }}: {{ orphan.count }} ({{ statusLabel(orphan.status) }})
            </li>
          </ul>
        </div>

        <div
          v-if="report.locations.length > 0"
          data-test="migration-locations"
        >
          <h3 class="text-sm font-semibold">
            {{ t('migration.locations.title') }}
          </h3>
          <ul class="mt-1 space-y-1 text-sm">
            <li
              v-for="location in report.locations"
              :key="location.name"
              :class="statusClass(location.status)"
            >
              {{ location.name }}: {{ location.imported }}/{{ location.exported }}
            </li>
          </ul>
        </div>

        <div
          v-if="report.repairs.length > 0"
          data-test="migration-repairs"
        >
          <h3 class="text-sm font-semibold">
            {{ t('migration.repairs.title') }}
          </h3>
          <ul class="mt-1 space-y-1 text-sm text-amber-800">
            <li
              v-for="repair in report.repairs"
              :key="repair.kind"
            >
              {{ repairLabel(repair.kind) }}: {{ repair.count }}
            </li>
          </ul>
        </div>

        <div
          v-if="accounts.length > 0"
          data-test="migration-accounts"
        >
          <h3 class="text-sm font-semibold">
            {{ t('migration.accounts.title') }}
          </h3>
          <p class="mt-1 rounded-lg bg-amber-50 px-3 py-2 text-xs text-amber-900">
            {{ t('migration.accounts.warning') }}
          </p>
          <ul class="mt-2 space-y-2">
            <li
              v-for="account in accounts"
              :key="account.email"
              class="rounded-lg border border-slate-200 p-3 text-sm"
              data-test="migration-account"
            >
              <p class="font-medium">
                {{ account.name }} · {{ account.email }}
              </p>
              <p
                class="mt-1 break-all text-xs text-slate-600"
                data-test="migration-reset-link"
              >
                {{ account.reset_url }}
              </p>
              <button
                v-if="account.reset_url"
                type="button"
                class="mt-2 rounded border border-slate-300 px-2 py-1 text-xs font-medium text-slate-700 hover:bg-slate-50"
                data-test="migration-copy"
                @click="copy(account.reset_url)"
              >
                {{ copied === account.reset_url ? t('migration.accounts.copied') : t('migration.accounts.copy') }}
              </button>
            </li>
          </ul>
        </div>

        <div
          v-if="finished"
          class="flex justify-end"
        >
          <button
            type="button"
            class="rounded-lg bg-emerald-700 px-4 py-2 text-sm font-semibold text-white hover:bg-emerald-800"
            data-test="migration-continue"
            @click="continueToSignIn"
          >
            {{ t('migration.continue') }}
          </button>
        </div>
      </section>

      <ConfirmDialog
        :open="confirming"
        :title="t('migration.confirmTitle')"
        :body="t('migration.confirmBody')"
        :confirm-label="t('migration.confirmLabel')"
        :cancel-label="t('migration.cancel')"
        @confirm="confirmImport"
        @cancel="confirming = false"
      />
    </div>
  </AuthLayout>
</template>
