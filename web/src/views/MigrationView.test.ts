import { flushPromises, mount, type VueWrapper } from '@vue/test-utils';
import { reactive } from 'vue';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { createI18n } from 'vue-i18n';
import { createMemoryHistory, createRouter, type Router } from 'vue-router';

import { ApiError, runMigration, type MigrationReport } from '../api';
import { en } from '../locales/en';
import { session } from '../session';
import { pushToast } from '../toast';
import MigrationView from './MigrationView.vue';

vi.mock('../api', async () => {
  const actual = await vi.importActual<typeof import('../api')>('../api');

  return { ...actual, runMigration: vi.fn() };
});

vi.mock('../toast', () => ({ pushToast: vi.fn() }));

vi.mock('../session', () => ({
  session: reactive({ user: null, setupRequired: true, loaded: false }),
}));

function cleanReport(overrides: Partial<MigrationReport> = {}): MigrationReport {
  return {
    dry_run: true,
    ok: true,
    tables: [
      { table: 'users', exported: 2, imported: 2, dropped: 0, status: 'ok' },
      { table: 'items', exported: 3, imported: 3, dropped: 0, status: 'ok' },
    ],
    quantity: { checked: 3, mismatched: 0 },
    orphans: [{ kind: 'batches without item', count: 0, status: 'ok' }],
    locations: [{ name: 'Pantry', exported: 2, imported: 2, status: 'ok' }],
    repairs: [],
    accounts: null,
    ...overrides,
  };
}

let wrapper: VueWrapper;
let router: Router;

async function mountView(): Promise<void> {
  router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/setup/import', name: 'setup-import', component: MigrationView },
      { path: '/login', name: 'login', component: { template: '<div data-test="login" />' } },
    ],
  });
  await router.push('/setup/import');
  await router.isReady();

  const i18n = createI18n({ legacy: false, locale: 'en', messages: { en } });
  wrapper = mount(MigrationView, { global: { plugins: [router, i18n] } });
  await flushPromises();
}

async function fillDatabase(): Promise<void> {
  await wrapper.find('[data-test="migration-host"]').setValue('mysql-abc123');
  await wrapper.find('[data-test="migration-database"]').setValue('freshguard');
  await wrapper.find('[data-test="migration-username"]').setValue('freshguard');
  await wrapper.find('[data-test="migration-password"]').setValue('secret');
}

function importButton(): ReturnType<VueWrapper['find']> {
  return wrapper.find('[data-test="migration-import"]');
}

beforeEach(async () => {
  session.setupRequired = true;
  session.user = null;
  vi.mocked(runMigration).mockReset();
  vi.mocked(pushToast).mockClear();
  await mountView();
});

afterEach(() => {
  wrapper.unmount();
});

describe('MigrationView', () => {
  it('keeps Import disabled until a clean dry run', async () => {
    await fillDatabase();

    expect(importButton().attributes('disabled')).toBeDefined();

    vi.mocked(runMigration).mockResolvedValueOnce(cleanReport());
    await wrapper.find('[data-test="migration-dry-run"]').trigger('submit');
    await flushPromises();

    expect(importButton().attributes('disabled')).toBeUndefined();
    expect(runMigration).toHaveBeenCalledWith(true, {
      database: {
        kind: 'mysql',
        host: 'mysql-abc123',
        port: 3306,
        database: 'freshguard',
        username: 'freshguard',
        password: 'secret',
      },
    });
  });

  it('renders the report the dry run returned', async () => {
    await fillDatabase();
    vi.mocked(runMigration).mockResolvedValueOnce(
      cleanReport({
        repairs: [{ kind: 'location_parents_cleared', count: 3 }],
        quantity: { checked: 3, mismatched: 1, mismatches: [
          { item_id: 'item-1', item_name: 'Whole milk', exported: 5, computed: 3 },
        ] },
      }),
    );

    await wrapper.find('[data-test="migration-dry-run"]').trigger('submit');
    await flushPromises();

    expect(wrapper.findAll('[data-test="migration-table-row"]')).toHaveLength(2);
    expect(wrapper.find('[data-test="migration-badge"]').text()).toContain('nothing was written');
    expect(wrapper.find('[data-test="migration-quantity"]').text()).toContain('Mismatched: 1');
    expect(wrapper.find('[data-test="migration-quantity"]').text()).toContain('Whole milk');
    expect(wrapper.find('[data-test="migration-repairs"]').text()).toContain(
      'Location parents cleared: 3',
    );
  });

  it('disables Import again when the source changes after a dry run', async () => {
    await fillDatabase();
    vi.mocked(runMigration).mockResolvedValueOnce(cleanReport());

    await wrapper.find('[data-test="migration-dry-run"]').trigger('submit');
    await flushPromises();
    expect(importButton().attributes('disabled')).toBeUndefined();

    await wrapper.find('[data-test="migration-host"]').setValue('other-host');

    expect(importButton().attributes('disabled')).toBeDefined();
    expect(wrapper.find('[data-test="migration-report"]').exists()).toBe(false);
  });

  it('keeps Import disabled when a check failed', async () => {
    await fillDatabase();
    vi.mocked(runMigration).mockResolvedValueOnce(
      cleanReport({ ok: false, tables: [
        { table: 'items', exported: 3, imported: 2, dropped: 0, status: 'fail' },
      ] }),
    );

    await wrapper.find('[data-test="migration-dry-run"]').trigger('submit');
    await flushPromises();

    expect(importButton().attributes('disabled')).toBeDefined();
    expect(wrapper.find('[data-test="migration-badge"]').text()).toContain('A check failed');
  });

  it('shows the reset links once the import commits and then signs out', async () => {
    await fillDatabase();
    vi.mocked(runMigration).mockResolvedValueOnce(cleanReport());
    await wrapper.find('[data-test="migration-dry-run"]').trigger('submit');
    await flushPromises();

    vi.mocked(runMigration).mockResolvedValueOnce(
      cleanReport({
        dry_run: false,
        accounts: [
          { name: 'Marcelo', email: 'm@example.com', is_admin: true, reset_url: 'https://fg.test/password-reset/aa' },
          { name: 'Ana', email: 'a@example.com', is_admin: false, reset_url: 'https://fg.test/password-reset/bb' },
        ],
      }),
    );

    await importButton().trigger('click');
    await wrapper.find('[data-test="confirm-dialog-confirm"]').trigger('click');
    await flushPromises();

    expect(runMigration).toHaveBeenLastCalledWith(false, expect.anything());
    expect(wrapper.findAll('[data-test="migration-account"]')).toHaveLength(2);
    expect(wrapper.find('[data-test="migration-reset-link"]').text()).toBe(
      'https://fg.test/password-reset/aa',
    );
    expect(pushToast).toHaveBeenCalledWith({ level: 'success', title: 'Import finished' });
    expect(session.setupRequired).toBe(false);

    await wrapper.find('[data-test="migration-continue"]').trigger('click');
    await flushPromises();

    expect(router.currentRoute.value.name).toBe('login');
  });

  it('keeps setup open when a real run rolled back', async () => {
    await fillDatabase();
    vi.mocked(runMigration).mockResolvedValueOnce(cleanReport());
    await wrapper.find('[data-test="migration-dry-run"]').trigger('submit');
    await flushPromises();

    vi.mocked(runMigration).mockResolvedValueOnce(cleanReport({ dry_run: false, ok: false }));
    await importButton().trigger('click');
    await wrapper.find('[data-test="confirm-dialog-confirm"]').trigger('click');
    await flushPromises();

    expect(wrapper.find('[data-test="migration-continue"]').exists()).toBe(false);
    expect(wrapper.findAll('[data-test="migration-account"]')).toHaveLength(0);
    expect(pushToast).not.toHaveBeenCalled();
    // The router gate still says "no accounts", because the transaction rolled back.
    expect(session.setupRequired).toBe(true);
  });

  it('stops Import when the selection changed while the dry run ran', async () => {
    await fillDatabase();

    let release: (report: MigrationReport) => void = () => {};
    vi.mocked(runMigration).mockImplementationOnce(
      () => new Promise<MigrationReport>((resolve) => { release = resolve; }),
    );

    await wrapper.find('[data-test="migration-dry-run"]').trigger('submit');
    await wrapper.find('[data-test="migration-host"]').setValue('other-host');
    release(cleanReport());
    await flushPromises();

    expect(wrapper.find('[data-test="migration-report"]').exists()).toBe(false);
    expect(importButton().attributes('disabled')).toBeDefined();
  });

  it('accepts a zip of the export files', async () => {
    await wrapper.find('[data-test="source-files"]').trigger('click');

    const input = wrapper.find('[data-test="migration-files"]');
    const archive = new File(['zip'], 'export.zip', { type: 'application/zip' });
    Object.defineProperty(input.element, 'files', { value: [archive] });
    await input.trigger('change');

    expect(wrapper.find('[data-test="migration-files-chosen"]').text()).toContain('1 file');

    vi.mocked(runMigration).mockResolvedValueOnce(cleanReport());
    await wrapper.find('[data-test="migration-dry-run"]').trigger('submit');
    await flushPromises();

    expect(runMigration).toHaveBeenCalledWith(true, { files: [archive] });
    expect(importButton().attributes('disabled')).toBeUndefined();
  });

  it('explains an unreachable database instead of showing a report', async () => {
    await fillDatabase();
    vi.mocked(runMigration).mockRejectedValueOnce(
      new ApiError(422, 'database_unreachable', 'dial tcp: connection refused'),
    );

    await wrapper.find('[data-test="migration-dry-run"]').trigger('submit');
    await flushPromises();

    expect(wrapper.find('[data-test="migration-error"]').text()).toContain(
      'The Laravel database could not be read',
    );
    expect(wrapper.find('[data-test="migration-report"]').exists()).toBe(false);
  });
});
