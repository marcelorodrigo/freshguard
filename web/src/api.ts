/**
 * The typed client for the JSON API in docs/api.md.
 *
 * Every request goes through `request`, so auth cookies, the error envelope
 * and the JSON headers stay in one place. Screens import one function each.
 */

/** The payload of `GET /api/v1/health`. */
export interface Health {
  status: string;
  version: string;
  setup_required: boolean;
  time: string;
}

/** The User resource from docs/api.md. */
export interface User {
  id: string;
  name: string;
  email: string;
  is_admin: boolean;
  must_reset: boolean;
  created_at: string;
  updated_at: string;
}

/** The Item resource from docs/api.md. */
export interface Item {
  id: string;
  name: string;
  barcode: string;
  description: string;
  tags: string[];
  quantity: number;
  earliest_expiration: string;
  batch_count: number;
  created_at: string;
  updated_at: string;
}

/** A batch inside an item detail response. */
export interface Batch {
  id: string;
  item_id: string;
  location: { id: string; name: string };
  expires_at: string;
  quantity: number;
  created_at: string;
  updated_at: string;
}

/** The Item detail resource: the list shape plus its batches. */
export interface ItemDetail extends Item {
  batches: Batch[];
}

/** The payload of batch creation. */
export interface BatchInput {
  location_id: string;
  expires_at: string;
  quantity: number;
}

/** A subset of batch fields; omitted fields are left alone. */
export type BatchPatch = Partial<BatchInput>;

/** A batch on the dashboard, with the item and location it belongs to. */
export interface ExpiredBatch extends Batch {
  item: { id: string; name: string };
}

/** A location from `GET /api/v1/locations`. */
export interface Location {
  id: string;
  name: string;
  description: string;
  expiration_notify_days: number;
  parent: { id: string; name: string } | null;
  batch_count: number;
  created_at: string;
  updated_at: string;
}

export type LocationSort = 'name' | 'created_at' | 'updated_at';

export interface LocationInput {
  name: string;
  description?: string;
  expiration_notify_days: number;
  parent_id?: string | null;
}

/** A subset of location fields; a null parent makes it a root location. */
export type LocationPatch = Partial<LocationInput>;

export interface LocationFilters {
  q?: string;
  sort?: LocationSort;
  dir?: 'asc' | 'desc';
  page?: number;
  per_page?: number;
}

/** A tag suggestion from `GET /api/v1/tags`. */
export interface Tag {
  id: string;
  name: string;
  item_count: number;
}

/** Collection metadata from docs/api.md. */
export interface PageMeta {
  page: number;
  per_page: number;
  total: number;
  pages: number;
}

export interface Page<T> {
  data: T[];
  meta: PageMeta;
}

export type ItemSort =
  | 'name'
  | 'quantity'
  | 'earliest_expiration'
  | 'created_at'
  | 'updated_at';

export interface ItemFilters {
  q?: string;
  sort?: ItemSort;
  dir?: 'asc' | 'desc';
  page?: number;
  per_page?: number;
}

export interface ItemInput {
  name: string;
  barcode?: string;
  description?: string;
  tags: string[];
}

export interface ItemPatch {
  name?: string;
  barcode?: string;
  description?: string;
  tags?: string[];
}

export interface SetupInput {
  name: string;
  email: string;
  password: string;
}

export interface LoginInput {
  email: string;
  password: string;
}

export interface ProfilePatch {
  name?: string;
  email?: string;
  password?: string;
  current_password?: string;
}

export type UserSort = 'name' | 'email' | 'is_admin' | 'created_at';

export interface UserFilters {
  q?: string;
  sort?: UserSort;
  dir?: 'asc' | 'desc';
  page?: number;
  per_page?: number;
}

export interface UserInput {
  name: string;
  email: string;
  password: string;
  is_admin: boolean;
}

export interface UserPatch {
  name?: string;
  email?: string;
  is_admin?: boolean;
  password?: string;
}

interface SessionResponse {
  user: User;
}

/** A failed request, carrying the server's error code for the UI to localize. */
export class ApiError extends Error {
  readonly status: number;
  readonly code: string;
  readonly fields: Record<string, string>;

  constructor(
    status: number,
    code: string,
    message: string,
    fields: Record<string, string> = {},
  ) {
    super(message);
    this.name = 'ApiError';
    this.status = status;
    this.code = code;
    this.fields = fields;
  }
}

interface ErrorEnvelope {
  error?: {
    code?: string;
    message?: string;
    fields?: Record<string, string>;
  };
}

async function request<T>(path: string, init: RequestInit = {}): Promise<T> {
  const response = await fetch(path, {
    ...init,
    credentials: 'same-origin',
    headers: { Accept: 'application/json', ...init.headers },
  });

  if (!response.ok) {
    throw await toApiError(response);
  }

  if (response.status === 204) {
    return undefined as T;
  }

  return (await response.json()) as T;
}

async function toApiError(response: Response): Promise<ApiError> {
  let code = 'unexpected';
  let message = `request failed with ${response.status}`;
  let fields: Record<string, string> = {};

  try {
    const body = (await response.json()) as ErrorEnvelope;
    code = body.error?.code ?? code;
    message = body.error?.message ?? message;
    fields = body.error?.fields ?? fields;
  } catch {
    // Not the JSON envelope; the status-based message stands.
  }

  return new ApiError(response.status, code, message, fields);
}

function jsonInit(method: string, body: unknown): RequestInit {
  return {
    method,
    body: JSON.stringify(body),
    headers: { 'Content-Type': 'application/json' },
  };
}

function itemPath(id: string): string {
  return `/api/v1/items/${encodeURIComponent(id)}`;
}

function batchPath(id: string): string {
  return `/api/v1/batches/${encodeURIComponent(id)}`;
}

function locationPath(id: string): string {
  return `/api/v1/locations/${encodeURIComponent(id)}`;
}

/** Reads the server's liveness, build version, clock and setup state. */
export function getHealth(): Promise<Health> {
  return request<Health>('/api/v1/health');
}

/** Creates the first administrator and signs them in. */
export function setup(input: SetupInput): Promise<SessionResponse> {
  return request<SessionResponse>('/api/v1/setup', jsonInit('POST', input));
}

/** Signs in with an email and password. */
export function login(input: LoginInput): Promise<SessionResponse> {
  return request<SessionResponse>('/api/v1/session', jsonInit('POST', input));
}

/** Deletes the server-side session and clears the cookie. */
export function logout(): Promise<void> {
  return request<void>('/api/v1/session', { method: 'DELETE' });
}

/** Reads the signed-in account. */
export function getMe(): Promise<User> {
  return request<User>('/api/v1/me');
}

/** Changes the signed-in account's profile or password. */
export function updateMe(patch: ProfilePatch): Promise<User> {
  return request<User>('/api/v1/me', jsonInit('PATCH', patch));
}

/** Lists accounts, the admin-only Users screen. */
export function listUsers(filters: UserFilters = {}): Promise<Page<User>> {
  const params = new URLSearchParams();

  if (filters.q !== undefined && filters.q !== '') {
    params.set('q', filters.q);
  }
  if (filters.sort !== undefined) {
    params.set('sort', filters.sort);
  }
  if (filters.dir !== undefined) {
    params.set('dir', filters.dir);
  }
  if (filters.page !== undefined) {
    params.set('page', String(filters.page));
  }
  if (filters.per_page !== undefined) {
    params.set('per_page', String(filters.per_page));
  }

  const query = params.toString();
  const path = query === '' ? '/api/v1/users' : '/api/v1/users?' + query;
  return request<Page<User>>(path);
}

/** Creates a member; the admin chooses the first password. */
export function createUser(input: UserInput): Promise<User> {
  return request<User>('/api/v1/users', jsonInit('POST', input));
}

/** Changes a subset of an account; a password set on somebody else is temporary. */
export function updateUser(id: string, patch: UserPatch): Promise<User> {
  return request<User>(`/api/v1/users/${encodeURIComponent(id)}`, jsonInit('PATCH', patch));
}

/** Deletes one account; the caller and the last admin are refused. */
export function deleteUser(id: string): Promise<void> {
  return request<void>(`/api/v1/users/${encodeURIComponent(id)}`, { method: 'DELETE' });
}

/** Gives a member a temporary password and forces a change at the next sign-in. */
export function setUserPassword(id: string, password: string): Promise<void> {
  return request<void>(
    `/api/v1/users/${encodeURIComponent(id)}/password`,
    jsonInit('POST', { password }),
  );
}

/** Reads the address a reset link belongs to, or 404 when it is used or expired. */
export function getPasswordReset(token: string): Promise<{ email: string }> {
  return request<{ email: string }>(
    `/api/v1/password-resets/${encodeURIComponent(token)}`,
  );
}

/** Sets a new password from a reset link and consumes the link. */
export function completePasswordReset(token: string, password: string): Promise<void> {
  return request<void>(
    `/api/v1/password-resets/${encodeURIComponent(token)}`,
    jsonInit('POST', { password }),
  );
}

/** The payload of `GET /api/v1/barcode/{code}`. */
export interface BarcodeLookup {
  status: 'success' | 'not_found';
  name?: string;
  description?: string;
  tags?: string[];
}

/** Looks a barcode up in Open Food Facts for the item form prefill. */
export function lookupBarcode(code: string): Promise<BarcodeLookup> {
  return request<BarcodeLookup>(`/api/v1/barcode/${encodeURIComponent(code)}`);
}

/** Lists items with search, sorting and pagination. */
export function listItems(filters: ItemFilters = {}): Promise<Page<Item>> {
  const params = new URLSearchParams();

  if (filters.q !== undefined && filters.q !== '') {
    params.set('q', filters.q);
  }
  if (filters.sort !== undefined) {
    params.set('sort', filters.sort);
  }
  if (filters.dir !== undefined) {
    params.set('dir', filters.dir);
  }
  if (filters.page !== undefined) {
    params.set('page', String(filters.page));
  }
  if (filters.per_page !== undefined) {
    params.set('per_page', String(filters.per_page));
  }

  const query = params.toString();
  const path = query === '' ? '/api/v1/items' : '/api/v1/items?' + query;
  return request<Page<Item>>(path);
}

/** Reads one item with its batches. */
export function getItem(id: string): Promise<ItemDetail> {
  return request<ItemDetail>(itemPath(id));
}

/** Creates an item with its tags. */
export function createItem(input: ItemInput): Promise<ItemDetail> {
  return request<ItemDetail>('/api/v1/items', jsonInit('POST', input));
}

/** Changes a subset of an item; `tags` replaces the whole set. */
export function updateItem(id: string, patch: ItemPatch): Promise<ItemDetail> {
  return request<ItemDetail>(itemPath(id), jsonInit('PATCH', patch));
}

/** Deletes one item and its batches. */
export function deleteItem(id: string): Promise<void> {
  return request<void>(itemPath(id), { method: 'DELETE' });
}

/** Deletes many items atomically. */
export function bulkDeleteItems(ids: string[]): Promise<{ deleted: number }> {
  return request<{ deleted: number }>(
    '/api/v1/items/bulk-delete',
    jsonInit('POST', { ids }),
  );
}

/** Adds a batch to an item; the item's quantity follows on the next read. */
export function createBatch(itemId: string, input: BatchInput): Promise<Batch> {
  return request<Batch>(
    `${itemPath(itemId)}/batches`,
    jsonInit('POST', input),
  );
}

/** Changes a subset of a batch. */
export function updateBatch(id: string, patch: BatchPatch): Promise<Batch> {
  return request<Batch>(batchPath(id), jsonInit('PATCH', patch));
}

/** Deletes one batch; the item's quantity follows on the next read. */
export function deleteBatch(id: string): Promise<void> {
  return request<void>(batchPath(id), { method: 'DELETE' });
}

/** A batch inside a Quick Consume result. */
export interface SearchBatch {
  id: string;
  location: { id: string; name: string };
  expires_at: string;
  quantity: number;
}

/** An item in the Quick Consume results, with the batches that have stock. */
export interface SearchResult {
  id: string;
  name: string;
  description: string;
  batches: SearchBatch[];
}

/** The payload of `POST /api/v1/batches/{id}/consume`. */
export interface ConsumeResult {
  item: { id: string; name: string };
  batch: { id: string; quantity: number } | null;
  deleted: boolean;
}

/** Runs the Quick Consume tiered search; a short term answers an empty list. */
export async function searchItems(term: string): Promise<SearchResult[]> {
  const params = new URLSearchParams({ q: term });
  const body = await request<{ data: SearchResult[] }>(
    '/api/v1/search?' + params.toString(),
  );
  return body.data;
}

/** Removes one unit from a batch, deleting the row when it reaches zero. */
export function consumeBatch(id: string): Promise<ConsumeResult> {
  return request<ConsumeResult>(`${batchPath(id)}/consume`, { method: 'POST' });
}

/** Lists locations, the choices a batch's location select offers. */
export function listLocations(
  filters: LocationFilters = {},
): Promise<Page<Location>> {
  const params = new URLSearchParams();

  if (filters.q !== undefined && filters.q !== '') {
    params.set('q', filters.q);
  }
  if (filters.sort !== undefined) {
    params.set('sort', filters.sort);
  }
  if (filters.dir !== undefined) {
    params.set('dir', filters.dir);
  }
  if (filters.page !== undefined) {
    params.set('page', String(filters.page));
  }
  if (filters.per_page !== undefined) {
    params.set('per_page', String(filters.per_page));
  }

  const query = params.toString();
  const path = query === '' ? '/api/v1/locations' : '/api/v1/locations?' + query;
  return request<Page<Location>>(path);
}

/** Creates a location, optionally inside a parent. */
export function createLocation(input: LocationInput): Promise<Location> {
  return request<Location>('/api/v1/locations', jsonInit('POST', input));
}

/** Changes a subset of a location; a null parent makes it a root location. */
export function updateLocation(
  id: string,
  patch: LocationPatch,
): Promise<Location> {
  return request<Location>(locationPath(id), jsonInit('PATCH', patch));
}

/** Deletes one location; its children become root locations. */
export function deleteLocation(id: string): Promise<void> {
  return request<void>(locationPath(id), { method: 'DELETE' });
}

/** Deletes many locations atomically. */
export function bulkDeleteLocations(
  ids: string[],
): Promise<{ deleted: number }> {
  return request<{ deleted: number }>(
    '/api/v1/locations/bulk-delete',
    jsonInit('POST', { ids }),
  );
}

/** Reads the 50 most used tags. */
export async function listTags(): Promise<Tag[]> {
  const body = await request<{ data: Tag[] }>('/api/v1/tags');
  return body.data;
}

/** Reads the five most expired batches for the dashboard. */
export async function getRecentlyExpired(): Promise<ExpiredBatch[]> {
  const body = await request<{ data: ExpiredBatch[] }>(
    '/api/v1/dashboard/recently-expired',
  );
  return body.data;
}

/** One table's line of the migration report. */
export interface MigrationTable {
  table: string;
  exported: number;
  imported: number;
  dropped: number;
  status: string;
}

/** One item whose stored quantity had drifted from the sum of its batches. */
export interface MigrationMismatch {
  item_id: string;
  item_name: string;
  exported: number;
  computed: number;
}

/** The quantity check of the migration report. */
export interface MigrationQuantity {
  checked: number;
  mismatched: number;
  mismatches?: MigrationMismatch[];
}

/** One referential check of the migration report. */
export interface MigrationOrphan {
  kind: string;
  count: number;
  status: string;
}

/** The batch count of one location on both sides. */
export interface MigrationLocation {
  name: string;
  exported: number;
  imported: number;
  status: string;
}

/** One repair the run had to make, listed only when it happened. */
export interface MigrationRepair {
  kind: string;
  count: number;
}

/** One imported account and its single-use way back in. */
export interface MigrationAccount {
  name: string;
  email: string;
  is_admin: boolean;
  reset_url: string;
}

/** The proof a migration run returns, and the only progress the screen shows. */
export interface MigrationReport {
  dry_run: boolean;
  ok: boolean;
  tables: MigrationTable[];
  quantity: MigrationQuantity;
  orphans: MigrationOrphan[];
  locations: MigrationLocation[];
  repairs: MigrationRepair[];
  accounts: MigrationAccount[] | null;
}

/** The Laravel database the migration screen reads. */
export interface MigrationDatabase {
  kind: 'mysql';
  host: string;
  port: number;
  database: string;
  username: string;
  password: string;
}

/** Either the database to read or the export files to upload. */
export type MigrationSource =
  | { database: MigrationDatabase }
  | { files: File[] };

const MIGRATION_EXPORT_FILES = [
  'manifest.json',
  'users.json',
  'locations.json',
  'items.json',
  'batches.json',
] as const;

/**
 * Runs the one-shot import, or its dry run. The report is returned whether or
 * not every check passed; a refused request throws an `ApiError`.
 */
export function runMigration(
  dryRun: boolean,
  source: MigrationSource,
): Promise<MigrationReport> {
  if ('database' in source) {
    return request<MigrationReport>(
      '/api/v1/migration',
      jsonInit('POST', { dry_run: dryRun, source: source.database }),
    );
  }

  const form = new FormData();
  form.set('dry_run', dryRun ? 'true' : 'false');

  const archive = source.files.length === 1 && source.files[0]?.name.endsWith('.zip');
  if (archive) {
    form.set('archive', source.files[0] as File);
  } else {
    for (const name of MIGRATION_EXPORT_FILES) {
      const file = source.files.find((candidate) => candidate.name === name);
      if (file !== undefined) {
        form.set(name.replace('.json', ''), file);
      }
    }
  }

  // No Content-Type: the browser writes the multipart boundary.
  return request<MigrationReport>('/api/v1/migration', { method: 'POST', body: form });
}
