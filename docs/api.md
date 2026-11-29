---
title: HTTP API
summary: "The v1 REST surface: conventions, auth, every route with its payload, and the error envelope."
audience: developer
section: Reference
specs: []
screens: []
order: 40
---

# HTTP API

JSON over HTTP under `/api/v1`. The SPA is the only client in v1; the API is public and stable enough for `curl`, but there are no tokens until v2 — scripts use a session cookie.

## Conventions

- Requests and responses are `application/json; charset=utf-8`. Requests with a body must send `Content-Type: application/json`.
- Success bodies are either a resource object or `{"data": [...], "meta": {...}}` for collections.
- Errors are `{"error": {"code": "...", "message": "...", "fields": {...}}}`; `fields` is present only for `invalid_input` and holds **rule tokens**, not prose: `{"name": "required", "expires_at": "date"}`. The tokens v1 emits are `required`, `max`, `min`, `email`, `unique`, `mismatch`, `date`, `exists` and `cycle`.
- Collection queries: `?page=1&per_page=10` (max 100, default 10, matching the Filament table), `?sort=<field>&dir=asc|desc`, `?q=<term>`.
- Collection responses: `{"data": [...], "meta": {"page": 1, "per_page": 10, "total": 42, "pages": 5}}`.
- Timestamps are RFC3339 UTC; `expires_at` is `YYYY-MM-DD`.
- Deleting returns `204` with no body.
- `GET`/`HEAD` are safe; `POST` creates; `PATCH` updates a subset; `PUT` is not used.

## Auth

| Credential | Transport | Notes |
| --- | --- | --- |
| Session | `fg_session` cookie, `HttpOnly`, `SameSite=Lax`, `Secure` on HTTPS | 30-day sliding TTL. |
| Bearer token | `Authorization: Bearer fg_…` | **Not in v1.** The table and the middleware branch land with v2 reminders. |

Cookie-authenticated **non-GET** requests must carry an `Origin` header (or `Sec-Fetch-Site: same-origin`) whose host equals the request host. A request without it is `403 forbidden` / `bad_origin`.

`must_reset = 1` blocks everything except `GET /api/v1/me`, `PATCH /api/v1/me` and `DELETE /api/v1/session` with `403 must_reset`. Signing out stays reachable: a flagged account must not be trapped in the session it cannot use.

Rate limits: login is 10 per 15 min per IP+email; every other API route except health is 600 per minute per IP. The barcode route adds its own 60-per-minute per-user bucket. Exceeding one is `429 rate_limited`.

## Routes

| Method | Path | Auth | Purpose |
| --- | --- | --- | --- |
| GET | `/api/v1/health` | none | Liveness, version, `setup_required`. |
| POST | `/api/v1/setup` | none, only while zero users | Create the first admin. |
| POST | `/api/v1/migration` | none, only while zero users | One-shot import of the Laravel data. Deleted after cutover (step 10 of `REWRITE.md`). |
| POST | `/api/v1/session` | none | Log in. |
| DELETE | `/api/v1/session` | session | Log out. |
| GET | `/api/v1/me` | session | Current user. |
| PATCH | `/api/v1/me` | session | Profile, email, password. |
| GET | `/api/v1/password-resets/{token}` | none | Validate a reset link. |
| POST | `/api/v1/password-resets/{token}` | none | Set the new password. |
| GET | `/api/v1/items` | session | Paginated list, computed quantity. |
| POST | `/api/v1/items` | session | Create. |
| GET | `/api/v1/items/{id}` | session | Item with its batches. |
| PATCH | `/api/v1/items/{id}` | session | Update. |
| DELETE | `/api/v1/items/{id}` | session | Delete (batches cascade). |
| POST | `/api/v1/items/bulk-delete` | session | Delete many. |
| GET | `/api/v1/items/{id}/batches` | session | Batches of one item. |
| POST | `/api/v1/items/{id}/batches` | session | Add a batch. |
| PATCH | `/api/v1/batches/{id}` | session | Update a batch. |
| DELETE | `/api/v1/batches/{id}` | session | Delete a batch. |
| POST | `/api/v1/batches/{id}/consume` | session | Consume one unit. |
| GET | `/api/v1/locations` | session | Paginated list, parent name, batch count. |
| POST | `/api/v1/locations` | session | Create. |
| PATCH | `/api/v1/locations/{id}` | session | Update. |
| DELETE | `/api/v1/locations/{id}` | session | Delete, `409` when it holds batches. |
| POST | `/api/v1/locations/bulk-delete` | session | Atomic bulk delete. |
| GET | `/api/v1/tags` | session | Tag suggestions. |
| GET | `/api/v1/search` | session | Quick Consume tiered search. |
| GET | `/api/v1/dashboard/recently-expired` | session | Five most expired batches. |
| GET | `/api/v1/users` | admin | Paginated list. |
| POST | `/api/v1/users` | admin | Create a member. |
| PATCH | `/api/v1/users/{id}` | admin | Update. |
| DELETE | `/api/v1/users/{id}` | admin | Delete (not self, not the last admin). |
| POST | `/api/v1/users/{id}/password` | admin | Set a temporary password (`must_reset = 1`). |
| GET | `/api/v1/barcode/{code}` | session | Open Food Facts lookup for form prefill. |

Anything else under `/api/*` is `404 not_found` as JSON; anything else is the SPA.

## Resources

**User**

```json
{"id":"0190a1b2-…","name":"Marcelo","email":"m@example.com","is_admin":true,
 "must_reset":false,"created_at":"2026-01-24T08:27:26Z","updated_at":"2026-01-24T08:27:26Z"}
```

**Item (list)**

```json
{"id":"0190a1b2-…","name":"Whole milk","barcode":"7891000100103","description":"1 L",
 "tags":["dairy","fridge"],"quantity":3,"earliest_expiration":"2026-02-01",
 "batch_count":2,"created_at":"…","updated_at":"…"}
```

**Item (detail)** — the same object plus `batches`.

**Batch**

```json
{"id":"0190a1b2-…","item_id":"0190a1b2-…","location":{"id":"0190a1b2-…","name":"Fridge"},
 "expires_at":"2026-02-01","quantity":2,"created_at":"…","updated_at":"…"}
```

**Location**

```json
{"id":"0190a1b2-…","name":"Fridge","description":"Top shelf",
 "expiration_notify_days":3,"parent":{"id":"0190a1b2-…","name":"Kitchen"},
 "batch_count":4,"created_at":"…","updated_at":"…"}
```

## Endpoints

### `GET /api/v1/health`

```json
{"status":"ok","version":"1.0.0","setup_required":true,"time":"2026-01-24T08:27:26Z"}
```

Never authenticated and never rate-limited. Reads only the user count. `setup_required` is true while there are no accounts.

### `POST /api/v1/setup`

Only while `users` is empty; otherwise `409 conflict`.

```json
{"name":"Marcelo","email":"m@example.com","password":"correct horse battery staple"}
```

`201` `{"user": {…}}` plus a `fg_session` cookie (the admin is logged in). Validation tokens: `name: required|max`, `email: required|email|max|unique`, `password: min|max`; the password is 8–255 characters.

### `POST /api/v1/migration`

The one-shot cutover import. It exists because the production image is distroless and the host offers no shell, so the CLI's `freshguard import` cannot be reached; it is deleted with that subcommand after cutover. Only while `users` is empty; otherwise `409 conflict`. No session and no `force`: a database with accounts is one you wipe, not one you merge into.

Two sources, one shape.

**Laravel database** (`application/json`) — a read-only transaction, never a write:

```json
{"dry_run": true, "source": {"kind": "mysql", "host": "mysql-abc123", "port": 3306,
 "database": "freshguard", "username": "freshguard", "password": "…"}}
```

**Exported files** (`multipart/form-data`) — either `archive`, a zip holding the five files at its root, or the five parts `manifest`, `users`, `locations`, `items`, `batches` (the field names carry no `.json`; the file is written under it). `dry_run` is a form field. The body is capped at 32 MB, and so is the total an archive may unpack to.

A run that read its source answers `200` with the report, whether or not every check passed; `ok` says which, and a failed check has already rolled the transaction back:

```json
{"dry_run": true, "ok": true,
 "tables": [{"table": "items", "exported": 41, "imported": 41, "dropped": 0, "status": "ok"}],
 "quantity": {"checked": 41, "mismatched": 0},
 "orphans": [{"kind": "batches without item", "count": 0, "status": "ok"}],
 "locations": [{"name": "Fridge", "exported": 12, "imported": 12, "status": "ok"}],
 "repairs": [{"kind": "location_parents_cleared", "count": 3}],
 "accounts": null}
```

`status` is `ok`, `fail` or `inform`, the same three the CLI prints. A `fail` answers `ok: false` and has already rolled back; the report is still returned, because the failing line is the answer. `kind` is a stable code, never prose — `location_parents_cleared`, `batches_quantity_non_positive`, `batches_missing_item`, `batches_missing_location`, `batches_unusable_date`, `batches_without_item`, `batches_without_location`, `items_without_batches` — and the screen translates it. `repairs` lists only non-zero counts.

`accounts` is `null` on a dry run. On a committed run it holds one single-use reset link per imported account, and those tokens are minted **inside the import transaction**: if one cannot be created the whole import rolls back, so a committed database is never one nobody can sign in to. The importer drops the old password hashes, so a link is the only way in; `FRESHGUARD_BASE_URL` (or the request's origin) supplies the host.

`maintenance_error` appears only when the data committed but housekeeping (`PRAGMA optimize`, the WAL checkpoint) failed afterwards; the import itself is complete and `ok` is unaffected. The report is also logged once at `info`.

### `POST /api/v1/session`

```json
{"email":"m@example.com","password":"…"}
```

`200` `{"user": {…}}` + `Set-Cookie`. `401 unauthorized` for a wrong email or password (same body for both, no user enumeration). `403 must_reset` is not returned here — the user is logged in and the SPA shows the change-password screen.

### `DELETE /api/v1/session`

`204`, clears the cookie and deletes the session row.

### `GET /api/v1/me` · `PATCH /api/v1/me`

`PATCH` accepts any subset of `name`, `email`, `password` (+ `current_password` when `password` is present). Setting a password clears `must_reset`.

```json
{"name":"Marcelo","email":"m@example.com","current_password":"…","password":"…"}
```

A missing `current_password` is `422 invalid_input` with `{"current_password":"required"}`; a wrong one is `{"current_password":"mismatch"}`. Email collisions are `422 invalid_input` with `{"email":"unique"}`.

### `GET|POST /api/v1/password-resets/{token}`

`GET` → `200 {"email":"m@example.com"}` or `404 not_found` (unknown, used or expired). `POST {"password":"…"}` → `204`, marks the token used, clears `must_reset`, and deletes every other reset token and session of that user.

### Items

`GET /api/v1/items?q=milk&sort=quantity&dir=desc&page=1&per_page=10`

- `q` matches `name`, `description`, `barcode` and tag names (substring, case-insensitive).
- `sort` ∈ `name`, `quantity`, `earliest_expiration`, `created_at`, `updated_at` (default `name asc`).

`POST /api/v1/items`

```json
{"name":"Whole milk","barcode":"7891000100103","description":"1 L","tags":["dairy"]}
```

`201` with the detail object (empty `batches`). `name` required, ≤ 255; `barcode` ≤ 255; `description` ≤ 1000; tags are trimmed, emptied ones dropped, duplicates merged case-insensitively.

`PATCH /api/v1/items/{id}` accepts the same fields, `tags` replaces the whole set.

`DELETE /api/v1/items/{id}` cascades to batches and `item_tags`.

`POST /api/v1/items/bulk-delete`

```json
{"ids":["0190…","0191…"]}
```

`200 {"deleted": 2}`; missing ids are ignored. Always atomic.

### Batches

`GET /api/v1/items/{id}/batches?sort=expires_at&dir=asc` — default `expires_at asc`, matching the relation manager.

`POST /api/v1/items/{id}/batches`

```json
{"location_id":"0190…","expires_at":"2026-02-01","quantity":2}
```

`location_id` required and must exist; `expires_at` required, `YYYY-MM-DD`; `quantity` required, integer ≥ 1. `201` with the batch:

```json
{"id":"0190a1b2-…","item_id":"0190a1b2-…","location":{"id":"0190a1b2-…","name":"Fridge"},
 "expires_at":"2026-02-01","quantity":2,"created_at":"…","updated_at":"…"}
```

Rule tokens: `location_id: required|exists`, `expires_at: required|date`, `quantity: min|max`. An unknown item is `404 not_found`. The item's computed total is bounded to the signed 64-bit range, so `quantity: max` rejects a write that would overflow `SUM`. The item's `quantity` and `earliest_expiration` are computed, so they change on the next read with no stored aggregate to drift.

`PATCH /api/v1/batches/{id}` accepts `location_id`, `expires_at`, `quantity` (≥ 1) and returns the batch. A batch never exists with quantity zero: `quantity: 0` is `422` with `{"quantity":"min"}` and the schema refuses a zero row.

`DELETE /api/v1/batches/{id}` → `204`; an unknown id is `404 not_found`.

`GET /api/v1/locations` returns the paginated collection the batch form's location select reads: `id`, `name`, `description`, `expiration_notify_days`, `parent` (`null` for a root location), `batch_count`, `created_at`, `updated_at`. `q` matches name, description and parent name; `sort` ∈ `name`, `created_at`, `updated_at`.

`POST /api/v1/batches/{id}/consume`

```json
{"item":{"id":"0190…","name":"Whole milk"},"batch":{"id":"0190…","quantity":1},"deleted":false}
```

`batch` is `null` and `deleted` is `true` when the last unit was consumed. `409 batch_unavailable` when the batch is gone or its quantity reached zero between the read and the write (the old "Item no longer available" toast).

### Locations

`GET /api/v1/locations?q=fridge&sort=name&dir=asc` — `sort` ∈ `name`, `created_at`, `updated_at`; `q` matches name, description and parent name.

`POST /api/v1/locations`

```json
{"name":"Fridge","description":"Top shelf","expiration_notify_days":3,"parent_id":"0190…"}
```

`name` required ≤ 255; `description` ≤ 255; `expiration_notify_days` integer ≥ 0, default 0; `parent_id` nullable, must exist, must not create a cycle (`{"parent_id":"cycle"}`).

`PATCH /api/v1/locations/{id}` accepts the same fields. An omitted field is left alone; `"parent_id": null` makes the location a root location.

`DELETE /api/v1/locations/{id}` → `204`; `409 location_has_batches` when any batch points at it. Children become root locations.

`POST /api/v1/locations/bulk-delete`

```json
{"ids":["0190…","0191…"]}
```

Atomic, matching the old bulk action: if **any** selected location holds batches, none is deleted and the whole request is `409 location_has_batches` with `{"error":{"code":"location_has_batches","message":"…","fields":{"ids":"0190…"}}}`. Several offenders are comma-separated in `fields.ids`. Otherwise `200 {"deleted": 3}`; missing and duplicate ids are ignored, so `deleted` counts rows that existed.

### Tags

`GET /api/v1/tags` → `{"data":[{"id":"0190…","name":"dairy","item_count":12}]}` — 50 most used, then by name.

### Search (Quick Consume)

`GET /api/v1/search?q=mil`

- Terms shorter than 2 characters after trimming → `200 {"data":[]}` (the SPA does not even call it).
- Fixed limit 10; tiered ordering per `schema.md`.

```json
{"data":[{"id":"0190…","name":"Whole milk","description":"1 L",
  "batches":[{"id":"0190…","location":{"id":"0190…","name":"Fridge"},
              "expires_at":"2026-02-01","quantity":2}]}]}
```

Batches inside a result are only those with quantity > 0, ordered by `expires_at, id`.

### Dashboard

`GET /api/v1/dashboard/recently-expired` → `{"data":[…]}` with up to five batches whose `expires_at` is before today, ordered `expires_at asc`, then `id`. Each row is the batch shape plus an `item`, both `location` and `item` carrying `id` and `name`. A batch expiring today is not expired yet.

```json
{"data":[{"id":"0190…","item_id":"0190…","item":{"id":"0190…","name":"Whole milk"},
  "location":{"id":"0190…","name":"Fridge"},"expires_at":"2026-01-20","quantity":2,
  "created_at":"…","updated_at":"…"}]}
```

### Users (admin)

`GET /api/v1/users?q=&sort=name&dir=asc` — `sort` ∈ `name`, `email`, `is_admin`, `created_at`; default `name asc`.

`POST /api/v1/users`

```json
{"name":"Ana","email":"ana@example.com","password":"…","is_admin":false}
```

`201`. The password is validated like setup. `is_admin` may only be set by an admin (which is the only caller).

`PATCH /api/v1/users/{id}` accepts `name`, `email`, `is_admin`, `password`. Rules ported from `UserPolicy`: an admin cannot demote themselves (`409 cannot_demote_self`, the old toggle was disabled on self), email stays unique, changing `is_admin` requires admin. A password set on another account is temporary: `must_reset = 1` and their sessions are revoked. A password set on your own account is an ordinary change and keeps you signed in.

`DELETE /api/v1/users/{id}` → `204`; `409 cannot_delete_self`; `409 last_admin` when the target is the only admin. The last-admin check comes first, so a sole administrator deleting themselves sees `last_admin`.

`POST /api/v1/users/{id}/password`

```json
{"password":"…"}
```

`204`, sets `must_reset = 1`, and deletes that user's sessions except the caller's own if they are the same user.

### Barcode

`GET /api/v1/barcode/7891000100103`

| Case | Response |
| --- | --- |
| Found | `200 {"status":"success","name":"Whole milk","description":"…","tags":["dairy"]}` |
| Valid, unknown | `200 {"status":"not_found"}` |
| Not 8–14 digits | `422 {"error":{"code":"invalid_barcode","message":"…"}}` |
| OFF unreachable or 5xx | `502 {"error":{"code":"upstream_unavailable","message":"…"}}` |

The mapping to UI toasts is in `PARITY.md`. `name`/`description`/`tags` are the same three fields the old form pre-filled, from `product_name`, `generic_name` and `categories_hierarchy` (with the `en:` prefix stripped); missing fields are omitted so the form only fills what is empty. Invalid input is rejected before any upstream call. Hits are cached for 24 hours and misses for one hour; the upstream gets at most three attempts on connection or server errors, with a 5 s budget per attempt.

## Error codes

| Status | Code | When |
| --- | --- | --- |
| 401 | `unauthorized` | No session, expired session, wrong credentials. |
| 403 | `forbidden` | Admin-only route, non-admin caller. |
| 403 | `bad_origin` | Cookie-authenticated non-GET without a matching `Origin`. |
| 403 | `must_reset` | Password change required. |
| 404 | `not_found` | Unknown id or route, including a known API path with the wrong method (the API catch-all answers JSON). |
| 409 | `conflict` | Setup already complete, or the migration database already has accounts. |
| 409 | `location_has_batches` | Delete blocked; `fields.ids` names the offenders. |
| 409 | `batch_unavailable` | Consume lost the race. |
| 409 | `last_admin` | Deleting the only admin. |
| 409 | `cannot_delete_self` | Self-delete attempt. |
| 409 | `cannot_demote_self` | An admin removing their own administrator rights. |
| 422 | `invalid_input` | Validation; `fields` holds rule tokens. |
| 422 | `invalid_barcode` | Barcode is not 8–14 digits. |
| 422 | `invalid_export` | The migration source holds no readable format 1 export. |
| 422 | `database_unreachable` | The Laravel database refused the connection or lacks a table; the message names the reason, never the credentials. |
| 413 | `too_large` | The migration upload is above 32 MB. |
| 429 | `rate_limited` | A bucket is empty. |
| 502 | `upstream_unavailable` | Open Food Facts failed after retries. |
| 500 | `internal` | Anything unexpected; logged with a request id, never detailed to the client. |

`500` bodies never include the wrapped error; the message is a fixed string and the request id is returned in `X-Request-Id` for log lookup.

## v2 additions (not implemented now)

`GET /api/v1/reminders` (next 8 days, grouped by location), `api_tokens` CRUD, and a `read` scope on bearer tokens. The envelope, pagination and error codes do not change.
