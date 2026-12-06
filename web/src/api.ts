/**
 * The typed client for the JSON API in docs/api.md.
 *
 * Every request goes through `request`, so auth cookies, the error envelope
 * and the JSON headers stay in one place. Screens import one function each.
 */

/** The payload of `GET /api/health`. */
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

/** A location from `GET /api/locations`. */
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

/** One key of a `sort` list: a field name with an optional sign. */
export type SortKey<Sort extends string> = Sort | `+${Sort}` | `-${Sort}`;

/** A `sort` list as the API spells it: `name`, `-quantity`, `-rank,+name`. */
export type SortSpec<Sort extends string> = SortKey<Sort> | `${SortKey<Sort>},${string}`;

/** One collection query: the filter, the order, the page size and where to resume. */
export interface CollectionQuery<Sort extends string, Filter extends string = string> {
  q?: string;
  /** The exact filters the collection names, keyed by the query parameter that spells them. */
  filters?: Readonly<Partial<Record<Filter, string>>>;
  /** Keys in priority order; a "+" ascends (the default) and a "-" descends. */
  sort?: SortSpec<Sort>;
  /** Page size; the API defaults to 10 and caps at 100. */
  limit?: number;
  /** The opaque cursor from a page's `next` or `prev` link. */
  cursor?: string;
}

export type LocationFilters = CollectionQuery<LocationSort>;

/** A tag suggestion from `GET /api/tags`. */
export interface Tag {
  id: string;
  name: string;
  item_count: number;
}

/** The filter and order a page answers, echoed by the API. */
export interface PageQuery {
  q?: string;
  sort: string;
  /** The exact filters the page answered, keyed by the query parameter that spells them. */
  filters?: Readonly<Record<string, string>>;
}

/**
 * One page of a collection, as docs/api.md shapes it: the rows, and absolute
 * links to the neighbouring pages. A neighbour that does not exist is absent;
 * there is no total count and no page number.
 */
export interface Page<T> {
  items: T[];
  self: string;
  first: string;
  prev?: string;
  next?: string;
  last: string;
  query: PageQuery;
}

export type ItemSort =
  | 'name'
  | 'quantity'
  | 'earliest_expiration'
  | 'created_at'
  | 'updated_at';

/** The exact filters `GET /api/items` accepts, beside the search and the order. */
export type ItemFilterName = 'location' | 'tag';

export type ItemFilters = CollectionQuery<ItemSort, ItemFilterName>;

export interface ItemInput {
  /** A client-generated UUIDv7 makes a retried create return the original Item. */
  id?: string;
  name: string;
  barcode?: string;
  description?: string;
  tags: string[];
  /** The optional first batch, written with the Item in one transaction. */
  batch?: BatchInput;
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

export type UserFilters = CollectionQuery<UserSort>;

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

/** One field failure: the server's rule token, never prose (D18). */
export interface Violation {
  field: string;
  rule: string;
}

/**
 * The `type` of a failure whose body was not a problem object: RFC 9457 assumes
 * `about:blank` when a body names no type, and nothing localizes it.
 */
export const UNTYPED_PROBLEM = 'about:blank';

/**
 * A failed request, carrying the RFC 9457 problem the server answered. `type`
 * is the key the UI localizes and `violations` the rule tokens it writes under
 * the fields they name; there is no second code member.
 */
export class ApiError extends Error {
  readonly status: number;
  readonly type: string;
  readonly violations: Violation[];

  constructor(
    status: number,
    type: string,
    title: string,
    violations: Violation[] = [],
  ) {
    super(title);
    this.name = 'ApiError';
    this.status = status;
    this.type = type;
    this.violations = violations;
  }
}

/**
 * The media type every resource request and response uses. The version lives
 * here, not in the path (docs/adr/0001 §Media types), and the browser sends it in
 * both directions so the negotiation path carries real traffic.
 */
export const RESOURCE_MEDIA_TYPE = 'application/x.freshguard+json;version=1';

/** The members of an `application/problem+json` body this app reads. */
interface ProblemBody {
  type?: string;
  title?: string;
  violations?: Violation[];
}

async function request<T>(path: string, init: RequestInit = {}): Promise<T> {
  const response = await fetch(path, {
    ...init,
    credentials: 'same-origin',
    headers: { Accept: RESOURCE_MEDIA_TYPE, ...init.headers },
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
  let type = UNTYPED_PROBLEM;
  let title = `request failed with ${response.status}`;
  let violations: Violation[] = [];

  try {
    const body = (await response.json()) as ProblemBody;
    type = body.type ?? type;
    title = body.title ?? title;
    violations = body.violations ?? violations;
  } catch {
    // Not a problem body; the status-based title stands.
  }

  return new ApiError(response.status, type, title, violations);
}

function jsonInit(method: string, body: unknown): RequestInit {
  return {
    method,
    body: JSON.stringify(body),
    headers: { 'Content-Type': RESOURCE_MEDIA_TYPE },
  };
}

function itemPath(id: string): string {
  return `/api/items/${encodeURIComponent(id)}`;
}

function batchPath(id: string): string {
  return `/api/batches/${encodeURIComponent(id)}`;
}

function locationPath(id: string): string {
  return `/api/locations/${encodeURIComponent(id)}`;
}

/** Reads the server's liveness, build version, clock and setup state. */
export function getHealth(): Promise<Health> {
  return request<Health>('/api/health');
}

/** Creates the first administrator and signs them in. */
export function setup(input: SetupInput): Promise<SessionResponse> {
  return request<SessionResponse>('/api/setup', jsonInit('POST', input));
}

/** Signs in with an email and password. */
export function login(input: LoginInput): Promise<SessionResponse> {
  return request<SessionResponse>('/api/session', jsonInit('POST', input));
}

/** Deletes the server-side session and clears the cookie. */
export function logout(): Promise<void> {
  return request<void>('/api/session', { method: 'DELETE' });
}

/** Reads the signed-in account. */
export function getMe(): Promise<User> {
  return request<User>('/api/me');
}

/** Changes the signed-in account's profile or password. */
export function updateMe(patch: ProfilePatch): Promise<User> {
  return request<User>('/api/me', jsonInit('PATCH', patch));
}

/**
 * Renders one collection query. The API refuses `dir` and the page parameters
 * it replaced, so only the parameters docs/api.md names are sent.
 */
function collectionParams(filters: CollectionQuery<string>): URLSearchParams {
  const params = new URLSearchParams();

  if (filters.q !== undefined && filters.q !== '') {
    params.set('q', filters.q);
  }
  for (const [name, value] of Object.entries(filters.filters ?? {})) {
    if (value !== undefined && value !== '') {
      params.set(name, value);
    }
  }
  if (filters.sort !== undefined) {
    params.set('sort', filters.sort);
  }
  if (filters.limit !== undefined) {
    params.set('limit', String(filters.limit));
  }
  if (filters.cursor !== undefined && filters.cursor !== '') {
    params.set('cursor', filters.cursor);
  }

  return params;
}

/**
 * The cursor a collection link carries, which is what the next and previous
 * buttons navigate by: the app resumes at the cursor a link names instead of
 * following it, because a link built from FRESHGUARD_BASE_URL may name another
 * origin than the one this window is on.
 */
export function cursorOf(link: string | undefined): string | undefined {
  if (link === undefined) {
    return undefined;
  }

  return new URL(link, window.location.origin).searchParams.get('cursor') ?? undefined;
}


/**
 * Reads every page of a collection by following its links to the end. A caller
 * that needs the whole collection cannot compute how many pages there are: the
 * API answers no total, so `next` is the only thing that says whether to ask
 * again.
 */
export async function listEveryPage<T>(
  read: (cursor: string | undefined) => Promise<Page<T>>,
): Promise<T[]> {
  const found: T[] = [];

  const readPage = async (cursor: string | undefined): Promise<void> => {
    const page = await read(cursor);
    found.push(...page.items);

    const next = cursorOf(page.next);
    if (next !== undefined) {
      await readPage(next);
    }
  };

  await readPage(undefined);

  return found;
}

/** Lists accounts, the admin-only Users screen. */
export function listUsers(filters: UserFilters = {}): Promise<Page<User>> {
  const query = collectionParams(filters).toString();
  const path = query === '' ? '/api/users' : '/api/users?' + query;
  return request<Page<User>>(path);
}

/** Creates a member; the admin chooses the first password. */
export function createUser(input: UserInput): Promise<User> {
  return request<User>('/api/users', jsonInit('POST', input));
}

/** Changes a subset of an account; a password set on somebody else is temporary. */
export function updateUser(id: string, patch: UserPatch): Promise<User> {
  return request<User>(`/api/users/${encodeURIComponent(id)}`, jsonInit('PATCH', patch));
}

/** Deletes one account; the caller and the last admin are refused. */
export function deleteUser(id: string): Promise<void> {
  return request<void>(`/api/users/${encodeURIComponent(id)}`, { method: 'DELETE' });
}

/**
 * One member by id, for the edit page; the collection is read for the reason
 * `findLocation` reads one, and there is no single-member endpoint to call.
 */
export async function findUser(id: string): Promise<User | undefined> {
  const users = await listEveryPage((cursor) => listUsers({ limit: 100, cursor }));
  return users.find((user) => user.id === id);
}

/** Gives a member a temporary password and forces a change at the next sign-in. */
export function setUserPassword(id: string, password: string): Promise<void> {
  return request<void>(
    `/api/users/${encodeURIComponent(id)}/password`,
    jsonInit('POST', { password }),
  );
}

/** Reads the address a reset link belongs to, or 404 when it is used or expired. */
export function getPasswordReset(token: string): Promise<{ email: string }> {
  return request<{ email: string }>(
    `/api/password-resets/${encodeURIComponent(token)}`,
  );
}

/** Sets a new password from a reset link and consumes the link. */
export function completePasswordReset(token: string, password: string): Promise<void> {
  return request<void>(
    `/api/password-resets/${encodeURIComponent(token)}`,
    jsonInit('POST', { password }),
  );
}

/**
 * The payload of `GET /api/barcode/{code}`. A barcode no product answers is a
 * `404 /problems/not-found` rather than a body saying nothing was found, so
 * `status` is always the success the response proves.
 */
export interface BarcodeLookup {
  status: 'success';
  name?: string;
  description?: string;
  tags?: string[];
}

/** Looks a barcode up in Open Food Facts; an unknown code is a 404. */
export function lookupBarcode(code: string): Promise<BarcodeLookup> {
  return request<BarcodeLookup>(`/api/barcode/${encodeURIComponent(code)}`);
}

/** Lists items with search, sorting and pagination. */
export function listItems(filters: ItemFilters = {}): Promise<Page<Item>> {
  const query = collectionParams(filters).toString();
  const path = query === '' ? '/api/items' : '/api/items?' + query;
  return request<Page<Item>>(path);
}

/** Reads one item with its batches. */
export function getItem(id: string): Promise<ItemDetail> {
  return request<ItemDetail>(itemPath(id));
}

/** Creates an item with its tags. */
export function createItem(input: ItemInput): Promise<ItemDetail> {
  return request<ItemDetail>('/api/items', jsonInit('POST', input));
}

/** Changes a subset of an item; `tags` replaces the whole set. */
export function updateItem(id: string, patch: ItemPatch): Promise<ItemDetail> {
  return request<ItemDetail>(itemPath(id), jsonInit('PATCH', patch));
}

/** Deletes one item and its batches. */
export function deleteItem(id: string): Promise<void> {
  return request<void>(itemPath(id), { method: 'DELETE' });
}

/** A row a delete loop could not remove, named so the screen can say which. */
export interface DeleteFailure {
  id: string;
  name: string;
  error: unknown;
}

/** What deleting a selection came to: the rows that went and the rows that did not. */
export interface DeleteOutcome {
  deleted: number;
  failed: DeleteFailure[];
}

/**
 * Deletes a selection one `DELETE` per row. The API has no bulk endpoint
 * (docs/adr/0001 §Routes), so each row either goes or reports its own failure:
 * a refusal no longer undoes the rows that went.
 */
export async function deleteEach(
  rows: readonly { id: string; name: string }[],
  remove: (id: string) => Promise<void>,
): Promise<DeleteOutcome> {
  // One attempt per row, none of which can reject the whole loop: a row that
  // refuses becomes a named failure and the rest still go.
  const attempts = rows.map(async (row): Promise<DeleteFailure | undefined> => {
    try {
      await remove(row.id);
      return undefined;
    } catch (error) {
      return { id: row.id, name: row.name, error };
    }
  });

  const failed = (await Promise.all(attempts)).filter(
    (attempt): attempt is DeleteFailure => attempt !== undefined,
  );

  return { deleted: rows.length - failed.length, failed };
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

/** The payload of `POST /api/batches/{id}/consumptions`. */
export interface ConsumeResult {
  item: { id: string; name: string };
  batch: { id: string; quantity: number } | null;
  deleted: boolean;
}

/** Runs the Quick Consume tiered search; a short term answers an empty list. */
export async function searchItems(term: string): Promise<SearchResult[]> {
  const params = new URLSearchParams({ q: term });
  const body = await request<{ data: SearchResult[] }>(
    '/api/search?' + params.toString(),
  );
  return body.data;
}

/** Removes one unit from a batch, deleting the row when it reaches zero. */
export function consumeBatch(id: string): Promise<ConsumeResult> {
  return request<ConsumeResult>(`${batchPath(id)}/consumptions`, {
    method: 'POST',
  });
}

/** Lists locations, the choices a batch's location select offers. */
export function listLocations(filters: LocationFilters = {}): Promise<Page<Location>> {
  const query = collectionParams(filters).toString();
  const path = query === '' ? '/api/locations' : '/api/locations?' + query;
  return request<Page<Location>>(path);
}

/** Creates a location, optionally inside a parent. */
export function createLocation(input: LocationInput): Promise<Location> {
  return request<Location>('/api/locations', jsonInit('POST', input));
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

/**
 * One location by id, for the edit page. The API lists locations rather than
 * serving one at an id, so the page reads the collection and finds the row: a
 * household has a handful, and ADR 0007 §15 asks the server for nothing.
 */
export async function findLocation(id: string): Promise<Location | undefined> {
  const locations = await listEveryPage((cursor) => listLocations({ limit: 100, cursor }));
  return locations.find((location) => location.id === id);
}

/** Reads the 50 most used tags. */
export async function listTags(): Promise<Tag[]> {
  const body = await request<{ data: Tag[] }>('/api/tags');
  return body.data;
}

/** A batch that is about to expire, from `GET /api/reminders`. */
export interface Reminder {
  id: string;
  item: { id: string; name: string };
  location: { id: string; name: string };
  expires_at: string;
  quantity: number;
}

/** Reads the batches inside their location's notification window. */
export async function getReminders(): Promise<Reminder[]> {
  const body = await request<{ data: Reminder[] }>('/api/reminders');
  return body.data;
}

/** Reads the five most expired batches for the dashboard. */
export async function getRecentlyExpired(): Promise<ExpiredBatch[]> {
  const body = await request<{ data: ExpiredBatch[] }>(
    '/api/dashboard/recently-expired',
  );
  return body.data;
}
