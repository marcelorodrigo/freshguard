---
title: HTTP API
summary: "The v1 REST surface: conventions, auth, every route with its payload, and the RFC 9457 problems every failure returns."
audience: developer
section: Reference
specs: []
screens: []
order: 40
---

# HTTP API

JSON over HTTP under `/api`, versioned in the media type rather than the path (`docs/adr/0001`). The SPA is the only client, and the Android shell rides its session; the API is public and stable enough for `curl`, but there are no bearer tokens and none are planned (D20) — scripts use a session cookie.

`docs/openapi.yaml` is the machine-readable contract for the same 31 routes, and `internal/httpapi/openapi_test.go` fails when the document and the registered routes disagree in either direction. A route change is a document change in the same commit; this page is the manual the document links to.

## Conventions

- Resource requests and responses are `application/x.freshguard+json;version=1`. An absent `Accept`, a bare `application/json`, the versioned type, and the type without its parameter (`application/x.freshguard+json` — v1 is the latest version) all ask for v1, as does a wildcard, which is a client that did not care. `application/x.freshguard+json;version=2` is `406` `/problems/unsupported-version`. A write with a body accepts `Content-Type: application/json` or the versioned type and answers anything else as `415` `/problems/unsupported-media-type`; a body that declares no type at all is one of them, while a write with no body (a consumption) needs none. A media range weighted `q=0` excludes itself. No media type carries `charset`: JSON is UTF-8 by definition (RFC 8259 §8.1). Responses carry `Vary: Accept, Content-Type`.
- `GET /api/health` is the exception: it answers plain `application/json`, and it is exempt from negotiation and from the rate limit, because a probe negotiates nothing and must never be refused during a deploy.
- A request that creates a resource answers `201` with a `Location`: the address of what exists now, as the resource's rooted path (`Location: /api/me`) that a client resolves against the request URI. It gains an origin only when `FRESHGUARD_BASE_URL` names the deployment. The request's `Host` is never echoed into the header: it is caller-controlled, and a client that follows `Location` (`curl -L` does on a `201`) would be sent wherever the caller pointed it. A write that creates nothing keeps its own status — `200` for signing in and for `consumptions`, `204` for a password reset — and carries no `Location`. Not every `Location` answers `GET`: a batch and a user are read through their item detail and their collection, so their address supports `PATCH`/`DELETE` only.
- Every response carries `X-Flow-ID`: the caller's own when it is a UUID, a fresh UUIDv7 otherwise, echoed and logged as `flow_id`.
- A bucket that refuses a request answers `429` with `Retry-After` in seconds, not with a rate-limit header family (`#153`).
- Success bodies are either a resource object or a page object for collections, described under [Collections](#collections).
- Failures are `application/problem+json` (RFC 9457), never the success media type, and never carry a `charset` parameter: every 4xx and 5xx body is `{"type": "/problems/<kebab>", "title": "...", "status": <int>}`, plus `detail` or `instance` only where they say something the type does not, and `violations` for validation. `docs/adr/0001` is the table this vocabulary comes from; the section below is its runtime view.
- Field errors are **rule tokens**, not prose: `{"violations": [{"field": "name", "rule": "required"}]}`. The tokens v1 emits are `required`, `max`, `min`, `email`, `unique`, `mismatch`, `date`, `exists`, `cycle`, `invalid` and `format`.
- Collection queries: `?limit=10` (default 10, capped at 100), `?sort=<field>[,-<field>]`, `?cursor=<opaque>`, `?q=<term>` (at most 1000 characters, the longest field a term can match), plus the exact filters a collection names. `?page=`, `?per_page=` and `?dir=` are gone, and `dir` is refused rather than ignored.
- Timestamps are RFC3339 UTC; `expires_at` is `YYYY-MM-DD`.
- Deleting returns `204` with no body.
- `GET`/`HEAD` are safe; `POST` creates; `PATCH` updates a subset; `PUT` is not used.

## Collections

`items`, `locations` and `users` answer the same page object:

```json
{
  "items": [],
  "self": "https://pantry.example.org/api/items?limit=10&sort=name",
  "first": "https://pantry.example.org/api/items?limit=10&sort=name",
  "prev": "https://pantry.example.org/api/items?cursor=…&limit=10&sort=name",
  "next": "https://pantry.example.org/api/items?cursor=…&limit=10&sort=name",
  "last": "https://pantry.example.org/api/items?cursor=…&limit=10&sort=name",
  "query": { "q": "milk", "sort": "name", "filters": { "location": "0190…", "tag": "dairy" } }
}
```

- `limit` defaults to 10 and is capped at 100; `limit=0`, a negative or a non-numeric value is `422` `/problems/invalid-input` with `violations: [{"field":"limit","rule":"invalid"}]`.
- `sort` is a comma list, each key prefixed `+` (ascending, the default) or `-` (descending): `?sort=-quantity,name`. An unknown field, an empty key, or the removed `dir` parameter is `422` with `{"field":"sort","rule":"invalid"}`. The default is `name`.
- `cursor` is opaque: the base64url token a `prev`, `next`, `last` or `self` link carries. It names the sort, the search, the exact filters, the direction and the row it resumes at, so a request may send only the cursor; `limit` is the request's own, and every link repeats it. An unusable cursor is `422` with `{"field":"cursor","rule":"invalid"}`, never a silent first page; a cursor built for another sort, search or filter is refused the same way.
- `query` echoes the collection the page answered: `q` when there was a search, the resolved `sort`, and the exact `filters` under the parameter names the collection spells, omitted when it names none. Every link repeats them, so a filtered page resumes the filtered collection.
- Paging is keyset, not offset: a page is the rows after a boundary, ordered by the sort keys and then by row id. A row sharing a sort key therefore has one fixed place, and a page boundary whose row has since been deleted still resumes where that row was.
- `prev` and `next` are **absent** when there is no such page; `first` and `last` always exist. `last` lands on the page that ends the collection.
- Links are absolute, built from `FRESHGUARD_BASE_URL` when the deployment sets one and from the request's own host and scheme otherwise. `X-Forwarded-*` is never read: a reverse proxy in front must set the base URL.
- No response carries a total count or a page count (`#254`).

## Auth

| Credential | Transport | Notes |
| --- | --- | --- |
| Session | `fg_session` cookie, `HttpOnly`, `SameSite=Lax`, `Secure` on HTTPS | 30-day sliding TTL. |
| Bearer token | — | **Not built and not planned** (D20). Nothing consumes the API outside the SPA: the Android shell uses the WebView session and reads reminders over it, so a token would be a credential at rest protecting nothing. |

Cookie-authenticated **non-GET** requests must carry an `Origin` header (or `Sec-Fetch-Site: same-origin`) whose host equals the request host. A request without it is `403` `/problems/bad-origin`.

`must_reset = 1` blocks everything except `GET /api/me`, `PATCH /api/me` and `DELETE /api/session` with `403` `/problems/password-change-required`. Signing out stays reachable: a flagged account must not be trapped in the session it cannot use.

Rate limits: login is 10 per 15 min per IP+email; every other API route except health is 600 per minute per IP. The barcode route adds its own 60-per-minute per-user bucket. Exceeding one is `429` `/problems/rate-limited` with the seconds to wait in `Retry-After`.

## Routes

| Method | Path | Auth | Purpose |
| --- | --- | --- | --- |
| GET | `/api/health` | none | Liveness, version, `setup_required`. |
| POST | `/api/setup` | none, only while zero users | Create the first admin. |
| POST | `/api/session` | none | Log in. |
| DELETE | `/api/session` | session | Log out. |
| GET | `/api/me` | session | Current user. |
| PATCH | `/api/me` | session | Profile, email, password. |
| GET | `/api/password-resets/{token}` | none | Validate a reset link. |
| POST | `/api/password-resets/{token}` | none | Set the new password. |
| GET | `/api/items` | session | Paginated list, computed quantity. |
| POST | `/api/items` | session | Create. |
| GET | `/api/items/{id}` | session | Item with its batches. |
| PATCH | `/api/items/{id}` | session | Update. |
| DELETE | `/api/items/{id}` | session | Delete (batches cascade). |
| POST | `/api/items/{id}/batches` | session | Add a batch. |
| PATCH | `/api/batches/{id}` | session | Update a batch. |
| DELETE | `/api/batches/{id}` | session | Delete a batch. |
| POST | `/api/batches/{id}/consumptions` | session | Consume one unit. |
| GET | `/api/locations` | session | Paginated list, parent name, batch count. |
| POST | `/api/locations` | session | Create. |
| PATCH | `/api/locations/{id}` | session | Update. |
| DELETE | `/api/locations/{id}` | session | Delete, `409` when it holds batches. |
| GET | `/api/tags` | session | Tag suggestions. |
| GET | `/api/search` | session | Quick Consume tiered search. |
| GET | `/api/dashboard/recently-expired` | session | Every batch that expired before today, most recently expired first. |
| GET | `/api/reminders` | session | Up to 50 batches inside their location's notify window. |
| GET | `/api/users` | admin | Paginated list. |
| POST | `/api/users` | admin | Create a member. |
| PATCH | `/api/users/{id}` | admin | Update. |
| DELETE | `/api/users/{id}` | admin | Delete (not self, not the last admin). |
| POST | `/api/users/{id}/password` | admin | Set a temporary password (`must_reset = 1`). |
| GET | `/api/barcode/{code}` | session | Open Food Facts lookup for form prefill. |

Anything else under `/api/*` is `404` `/problems/not-found`, including every retired `/api/v1/…` path; anything else is the SPA. There is no bulk delete: a selection is one `DELETE` per row, and a row that refuses is reported on its own.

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

### `GET /api/health`

```json
{"status":"ok","version":"v0.0.1","setup_required":true,"time":"2026-01-24T08:27:26Z"}
```

Never authenticated, never rate-limited, and never negotiated: the body is plain `application/json` whatever `Accept` says. Reads only the user count. `setup_required` is true while there are no accounts.

### `POST /api/setup`

Only while `users` is empty; otherwise `409` `/problems/conflict`.

```json
{"name":"Marcelo","email":"m@example.com","password":"correct horse battery staple"}
```

`201` `{"user": {…}}` plus a `fg_session` cookie (the admin is logged in) and `Location: /api/me`. Validation tokens: `name: required|max`, `email: required|email|max|unique`, `password: min|max`; the password is 8–255 characters.

### `POST /api/session`

```json
{"email":"m@example.com","password":"…"}
```

`200` `{"user": {…}}` + `Set-Cookie`. `401` `/problems/unauthorized` for a wrong email or password (same body for both, no user enumeration). `403` `/problems/password-change-required` is not returned here — the user is logged in and the SPA shows the change-password screen.

### `DELETE /api/session`

`204`, clears the cookie and deletes the session row.

### `GET /api/me` · `PATCH /api/me`

`PATCH` accepts any subset of `name`, `email`, `password` (+ `current_password` when `password` is present). Setting a password clears `must_reset`.

```json
{"name":"Marcelo","email":"m@example.com","current_password":"…","password":"…"}
```

A missing `current_password` is `422` `/problems/invalid-input` with `violations: [{"field":"current_password","rule":"required"}]`; a wrong one is the same type with `mismatch`. Email collisions are `422` `/problems/invalid-input` with `[{"field":"email","rule":"unique"}]`.

### `GET|POST /api/password-resets/{token}`

`GET` → `200 {"email":"m@example.com"}` or `404` `/problems/not-found` (unknown, used or expired). `POST {"password":"…"}` → `204`, marks the token used, clears `must_reset`, and deletes every other reset token and session of that user.

### Items

`GET /api/items?q=milk&sort=-quantity&location=0190…&tag=dairy&limit=10`

- `q` matches `name`, `description`, `barcode` and tag names (substring, case-insensitive).
- `location` is exactly that location's id: the item has at least one batch there. `tag` is exactly that tag's name, case-insensitive. Both compose with `q` and with each other, and neither reshapes the numbers on the row: the item's `quantity` and `earliest_expiration` stay its own totals.
- An unknown `location` or `tag` answers `200` with an empty page, never `422`: the filter is a view, and a stale one still has to render what it asked for.
- `sort` ∈ `name`, `quantity`, `earliest_expiration`, `created_at`, `updated_at` (default `name`). `quantity` and `earliest_expiration` order the computed values; an item with no batch has no earliest expiration and sorts after the ones that have, in both directions.

`POST /api/items`

```json
{"id":"0190a1b2-7c3d-7e4f-8a5b-6c7d8e9f0a1b","name":"Whole milk","barcode":"7891000100103","description":"1 L","tags":["dairy"],
 "batch":{"location_id":"0190…","expires_at":"2026-02-01","quantity":2}}
```

`201` with the detail object, including the one batch when `batch` is sent. `name` required, ≤ 255; `barcode` ≤ 255; `description` ≤ 1000; tags are trimmed, emptied ones dropped, duplicates merged case-insensitively.

`batch` is optional and is the Item's first batch: it is validated with the same tokens as `POST /api/items/{id}/batches` (`location_id: required|exists`, `expires_at: required|date`, `quantity: min|max`) and written in the same transaction as the Item. A refused batch creates no Item. The response's `quantity`, `batch_count` and `earliest_expiration` include it. Omitting `batch` keeps the empty-`batches` behaviour.

`id` is an optional client-generated UUIDv7. It makes the create idempotent: a repeated `id` writes nothing and answers `200` with the original Item detail, its batches included, and no `Location` header; a value that is not that shape is `422` with `{"field":"id","rule":"format"}`. An absent `id` is generated server-side, and the first create keeps its `201` and `Location`.

`PATCH /api/items/{id}` accepts the same fields, `tags` replaces the whole set.

`DELETE /api/items/{id}` cascades to batches and `item_tags`. Deleting a selection is one `DELETE` per row: there is no bulk endpoint, so one row's failure does not undo the others.

### Batches

An item's batches travel inside its detail object (`GET /api/items/{id}`), ordered `expires_at asc`. They are one item's stock, not a collection: no `limit`, no cursor and no query.

`POST /api/items/{id}/batches`

```json
{"location_id":"0190…","expires_at":"2026-02-01","quantity":2}
```

`location_id` required and must exist; `expires_at` required, `YYYY-MM-DD`; `quantity` required, integer ≥ 1. `201` with the batch:

```json
{"id":"0190a1b2-…","item_id":"0190a1b2-…","location":{"id":"0190a1b2-…","name":"Fridge"},
 "expires_at":"2026-02-01","quantity":2,"created_at":"…","updated_at":"…"}
```

Rule tokens: `location_id: required|exists`, `expires_at: required|date`, `quantity: min|max`. An unknown item is `404` `/problems/not-found`. The item's computed total is bounded to the signed 64-bit range, so `quantity: max` rejects a write that would overflow `SUM`. The item's `quantity` and `earliest_expiration` are computed, so they change on the next read with no stored aggregate to drift.

`PATCH /api/batches/{id}` accepts `location_id`, `expires_at`, `quantity` (≥ 1) and returns the batch. A batch never exists with quantity zero: `quantity: 0` is `422` `/problems/invalid-input` with `violations: [{"field":"quantity","rule":"min"}]`, and the schema refuses a zero row.

`DELETE /api/batches/{id}` → `204`; an unknown id is `404` `/problems/not-found`.

`GET /api/locations` returns the collection the batch form's location select reads, a page at a time: `id`, `name`, `description`, `expiration_notify_days`, `parent` (`null` for a root location), `batch_count`, `created_at`, `updated_at`. `q` matches name, description and parent name; `sort` ∈ `name`, `created_at`, `updated_at`.

`POST /api/batches/{id}/consumptions`

```json
{"item":{"id":"0190…","name":"Whole milk"},"batch":{"id":"0190…","quantity":1},"deleted":false}
```

`batch` is `null` and `deleted` is `true` when the last unit was consumed. `409` `/problems/batch-unavailable` when the batch is gone or its quantity reached zero between the read and the write (the old "Item no longer available" toast). Not `201`: consumption history is on the freeze list, so there is no created resource to read back and no `Location` to point at.

### Locations

`GET /api/locations?q=fridge&sort=name` — `sort` ∈ `name`, `created_at`, `updated_at`; `q` matches name, description and parent name.

`POST /api/locations`

```json
{"name":"Fridge","description":"Top shelf","expiration_notify_days":3,"parent_id":"0190…"}
```

`name` required ≤ 255; `description` ≤ 255; `expiration_notify_days` integer ≥ 0, default 0; `parent_id` nullable, must exist, must not create a cycle (`violations: [{"field":"parent_id","rule":"cycle"}]`).

`PATCH /api/locations/{id}` accepts the same fields. An omitted field is left alone; `"parent_id": null` makes the location a root location.

`DELETE /api/locations/{id}` → `204`; `409` `/problems/location-has-batches` when any batch points at it, with `instance` naming the location. Children become root locations.

There is no bulk delete. A selection is one `DELETE` per row, so a location that still holds batches is refused on its own (`409` `/problems/location-has-batches` with `instance` naming it) while the others are deleted — the SPA reports which rows stayed.

### Tags

`GET /api/tags` → `{"data":[{"id":"0190…","name":"dairy","item_count":12}]}` — 50 most used, then by name.

### Search (Quick Consume)

`GET /api/search?q=mil`

- Terms shorter than 2 characters after trimming → `200 {"data":[]}` (the SPA does not even call it).
- Fixed limit 10; tiered ordering per `schema.md`.

```json
{"data":[{"id":"0190…","name":"Whole milk","description":"1 L",
  "batches":[{"id":"0190…","location":{"id":"0190…","name":"Fridge"},
              "expires_at":"2026-02-01","quantity":2}]}]}
```

Batches inside a result are only those with quantity > 0, ordered by `expires_at, id`.

### Dashboard

`GET /api/dashboard/recently-expired` → `{"data":[…]}`, the list Today opens with: every batch whose `expires_at` is before today, ordered `expires_at desc`, then `id`, so the most recently expired come first. Each row is the batch shape plus an `item`, both `location` and `item` carrying `id` and `name`. A batch expiring today is not expired yet.

```json
{"data":[{"id":"0190…","item_id":"0190…","item":{"id":"0190…","name":"Whole milk"},
  "location":{"id":"0190…","name":"Fridge"},"expires_at":"2026-01-20","quantity":2,
  "created_at":"…","updated_at":"…"}]}
```

### Reminders

`GET /api/reminders` → `{"data":[…]}` with up to 50 batches that are about to expire: `quantity > 0` and an `expires_at` between today and today plus **their own location's** `expiration_notify_days`, ordered `expires_at asc`, then `id`. No query parameters, no pagination metadata, no side effects — the client asks on every load and decides when to notify.

```json
{"data":[{"id":"0190…","item":{"id":"0190…","name":"Whole milk"},
  "location":{"id":"0190…","name":"Fridge"},"expires_at":"2026-02-01","quantity":2}]}
```

The window is per location, so the same date can appear for a location that notifies fourteen days ahead and be absent for one that notifies two. "Today" is the current date in `FRESHGUARD_TZ`. A batch expiring today counts; one that expired yesterday does not — that is Today's first list. A location with `expiration_notify_days = 0` notifies only on the day the batch expires: the window is `today..today + expiration_notify_days`.

### Users (admin)

`GET /api/users?q=&sort=-is_admin,name` — `sort` ∈ `name`, `email`, `is_admin`, `created_at`; default `name`. Rows sharing a key are separated by their id, so a tie has one fixed order.

`POST /api/users`

```json
{"name":"Ana","email":"ana@example.com","password":"…","is_admin":false}
```

`201`. The password is validated like setup. `is_admin` may only be set by an admin (which is the only caller).

`PATCH /api/users/{id}` accepts `name`, `email`, `is_admin`, `password`. Rules ported from `UserPolicy`: an admin cannot demote themselves (`409` `/problems/cannot-demote-self`, the old toggle was disabled on self), email stays unique, changing `is_admin` requires admin. A password set on another account is temporary: `must_reset = 1` and their sessions are revoked. A password set on your own account is an ordinary change and keeps you signed in.

`DELETE /api/users/{id}` → `204`; `409` `/problems/cannot-delete-self`; `409` `/problems/last-admin` when the target is the only admin. The last-admin check comes first, so a sole administrator deleting themselves sees `last-admin`.

`POST /api/users/{id}/password`

```json
{"password":"…"}
```

`204`, sets `must_reset = 1`, and deletes that user's sessions except the caller's own if they are the same user.

### Barcode

`GET /api/barcode/7891000100103`

| Case | Response |
| --- | --- |
| Found | `200 {"status":"success","name":"Whole milk","description":"…","tags":["dairy"]}` |
| Valid, unknown | `404` `/problems/not-found`, `detail` says no product is named by this barcode |
| Not 8–14 digits | `422` `/problems/invalid-barcode`, `detail` says 8 to 14 digits |
| OFF unreachable or 5xx | `502` `/problems/upstream-unavailable` |

The SPA maps a problem's `type` to a sentence in `web/src/errorMessages.ts`, whose text lives in the `errors` block of `web/src/locales/en.ts` and `pt-BR.ts`. `name`/`description`/`tags` are the same three fields the old form pre-filled, from `product_name`, `generic_name` and `categories_hierarchy` (with the `en:` prefix stripped); missing fields are omitted so the form only fills what is empty. Invalid input is rejected before any upstream call. Hits are cached for 24 hours and misses for one hour; the upstream gets at most three attempts on connection or server errors, with a 5 s budget per attempt.

## Problems

Every failure is `application/problem+json`, carrying `type`, `title` and `status`. `title` is fixed per type and never localized; the SPA owns the sentence. `detail` appears only where it says something the type cannot, and `instance` names the request target for the conflicts about one resource.

| Status | `type` | When | Extra members |
| --- | --- | --- | --- |
| 401 | `/problems/unauthorized` | No session, expired session, wrong credentials. | |
| 403 | `/problems/forbidden` | Admin-only route, non-admin caller. | |
| 403 | `/problems/bad-origin` | Cookie-authenticated non-GET without a matching `Origin`. | |
| 403 | `/problems/password-change-required` | `must_reset`. | |
| 404 | `/problems/not-found` | Unknown id or route, a retired `/api/v1/…` path, an unknown barcode, or a known API path with the wrong method (the API catch-all answers a problem). | |
| 406 | `/problems/unsupported-version` | The request named a version this server does not serve. | |
| 409 | `/problems/conflict` | Setup already complete. | |
| 409 | `/problems/location-has-batches` | Delete blocked. | `instance`, `detail` naming the offenders. |
| 409 | `/problems/batch-unavailable` | Consume lost the race. | `instance` |
| 409 | `/problems/last-admin` | Deleting the only admin. | `instance` |
| 409 | `/problems/cannot-delete-self` | Self-delete attempt. | `instance` |
| 409 | `/problems/cannot-demote-self` | An admin removing their own administrator rights. | `instance` |
| 415 | `/problems/unsupported-media-type` | A write carried a body in a type it cannot parse. | `detail` naming the accepted types |
| 422 | `/problems/invalid-input` | Validation. | `violations`; `detail` when the body was not JSON |
| 422 | `/problems/invalid-barcode` | Barcode is not 8–14 digits. | `detail` |
| 429 | `/problems/rate-limited` | A bucket is empty. | `Retry-After` header |
| 502 | `/problems/upstream-unavailable` | Open Food Facts failed after retries. | |
| 500 | `/problems/internal` | Anything unexpected. | fixed `title`, nothing else |

```json
{"type":"/problems/invalid-input","title":"Invalid Input","status":422,
 "violations":[{"field":"expires_at","rule":"date"}]}
```

`500` bodies never include the wrapped error: the title is a fixed string and the failure is logged server-side with the operation that raised it.

## Beyond v1

Nothing is pending here. Expiry reminders were the one addition after the port and they shipped in v1 as `GET /api/reminders` (D29); API tokens are a non-goal (D20), so there is no `api_tokens` CRUD and no `read` scope to describe. A new route, field or credential arrives with a decision row in `docs/REWRITE.md` first and a section here second — never the other way round.
