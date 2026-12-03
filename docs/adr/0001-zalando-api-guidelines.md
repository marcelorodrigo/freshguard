# ADR 0001 — Adopt the Zalando RESTful API Guidelines

- **Status:** accepted (the first of the four pull requests below, #584, is its acceptance)
- **Date:** 2026-12-02
- **Baseline:** the current revision of [zalando/restful-api-guidelines](https://github.com/zalando/restful-api-guidelines), cited by rule number. Deliberately not pinned to a tag: the rules below are named so a future reader can diff them when the revision moves.

## Context

FreshGuard serves a JSON API and an embedded SPA from one Go binary backed by one SQLite file. `docs/api.md` is the only contract; there is no OpenAPI document. Thirty-three routes grew one at a time, each one reasonable on its own: a custom error envelope, offset pagination with a total count, two atomic bulk-delete endpoints, a verb in a consume path, a URL version segment that nothing ever incremented.

The household is the only consumer, which is exactly why the API drifted — nothing outside the repo ever complained. Adopting an external standard makes the drift visible to someone other than the author.

## Decision

1. The API **conforms** to the guidelines, with the deviations in the register below. Every rule is either satisfied or has a row naming the decision that protects the break; there is no third state.
2. **Versioning** is media-type based (`#114`, `#115`), not path based. Version 1 is advertised from day one as `application/x.freshguard+json;version=1`, so the negotiation path carries real traffic before it has to keep an old shape alive.
3. At most **two versions** are served: `N` current and `N−1` frozen for fixes. `N−1` is deleted in the release that ships `N+1`; a third version never runs.
4. **This revamp redefines `v1` in place.** It is the last in-place break: there is no second client to protect today, and spending the two-slot policy on a change nobody consumes would leave the policy unexercised when it matters.
5. The API is **HTTP/REST at maturity level 2** (`#106`) — resources, methods and absolute self/page links, no HATEOAS beyond pagination.

## Deviation register

| # | Rule | Zalando requires | FreshGuard does | Protected by |
| --- | --- | --- | --- | --- |
| 1 | `#104` `#105` MUST | An `http bearer` or `oauth2` security scheme, one permission per endpoint | `fg_session` cookie (`HttpOnly`, `SameSite=Lax`, `Secure` on HTTPS) plus an `Origin` check on every non-GET; admin routes gated by role, no scopes. The spec declares `securitySchemes.fgSession` as `apiKey in: cookie` with this deviation in its description | D5, D19, D20 |
| 2 | `#135` SHOULD | Base path `/`, declared in `servers:` | Base path `/api`. The SPA owns `/`, and a root-path `items` collection collides with the client route `/items` | D4, D24 |
| 3 | `#107` MUST | Never break backward compatibility | One-time transition only: this revamp replaces the v1 shape in place. From the next incompatible change the two-version policy satisfies `#107` | D4, D12 |
| 4 | `#113` SHOULD | Avoid versioning | Up to two versions are served at once, as decided in §3 | this ADR |
| 5 | `#102` SHOULD | API user manual published online and linked from `externalDocs` | `docs/api.md` in the repository is the manual; a self-hosted binary has no docs host that outlives a deployment. `externalDocs` points at the repo path | D1 |

Not deviations, recorded because a reader will look for them:

- `x-audience: component-internal` — the only consumers are this app's own SPA and Android shell, which is the case that value describes (`#219`).
- `x-api-id` — a UUIDv7, immutable for the life of the API (`#215`).
- `#152` is satisfied vacuously: no bulk endpoints survive (§Routes).
- `#240` is satisfied vacuously: the only declared enum left is `sort`, which the rule excepts.

## Target contract

### Media types

| Purpose | Value |
| --- | --- |
| Resource requests and responses | `application/x.freshguard+json;version=1` |
| Everything that means v1 | absent `Accept`, `application/json`, or the versioned type above |
| Unsupported version | `406` with a problem body |
| Unsupported request `Content-Type` | `415` with a problem body |
| Failures | `application/problem+json`, unversioned |
| Probes (`GET /api/health`) | `application/json`, unversioned — the container probe, the distroless `freshguard healthcheck` and the Android `ServerProbe` stay simple |

Responses carry `Vary: Accept, Content-Type` (`#114`). `charset=utf-8` is dropped from JSON media types (RFC 8259 §8.1).

### Routes (31)

`/api/health` · `/api/setup` · `/api/session` · `/api/me` · `/api/password-resets/{token}` · `/api/items[/{id}]` · `/api/items/{id}/batches` · `/api/batches/{id}` · `/api/batches/{id}/consumptions` · `/api/locations[/{id}]` · `/api/users[/{id}]` · `/api/users/{id}/password` · `/api/tags` · `/api/search` · `/api/reminders` · `/api/dashboard/recently-expired` · `/api/barcode/{code}`

Gone: `POST /api/items/bulk-delete`, `POST /api/locations/bulk-delete` (`#152` avoided by having no bulk surface; the SPA loops `DELETE`), `POST /api/batches/{id}/consume` (verb, `#141`), and the `/v1` segment (`#115`).

`POST /api/batches/{id}/consumptions` answers `200` with the affected batch state — `null` plus `deleted: true` when the last unit goes. Not `201`: consumption history is on the freeze list, so there is no created resource to `GET` and no `Location` to point at.

### Collections

`?limit=` (default 10, max 100), `?cursor=` (opaque, base64url of the sort key, id, direction and applied filters), `?sort=` (comma-separated, `+`/`-` prefixed; `dir` is gone — `#137`). Defaults unchanged: `items` and `locations` and `users` sort by `name asc`.

The cursor's semantics are the part a reader gets wrong, so they are pinned where the manual keeps them, in `docs/api.md` §Collections: a cursor **resumes after** the row it names, `self` is the cursor the request resumed from, `prev`/`next` are the exact neighbours, and `last` lands on the page that **ends** the collection. An implementation that resumes *at* the row builds a page that repeats it.

```json
{
  "items": [],
  "self": "https://host/api/items?limit=10&sort=name",
  "first": "…",
  "prev": "…",
  "next": "…",
  "last": "…",
  "query": { "q": "milk", "sort": "name" }
}
```

Links are absolute, built from `FRESHGUARD_BASE_URL` when set and from the request host and TLS state otherwise — never from `X-Forwarded-*`; a reverse-proxied deployment must set the setting (`#217`). No total count (`#254`), so the three list screens lose their "Page 3 of 5" and item-count labels.

### Failures

`application/problem+json` with `type`, `title`, `status`, `detail` when it adds something, `instance` for per-resource conflicts, and field errors in `violations: [{"field": "name", "rule": "required"}]` (`#176`, D18).

| `type` | Status | When |
| --- | --- | --- |
| `/problems/unauthorized` | 401 | No session, expired session, wrong credentials |
| `/problems/forbidden` | 403 | Admin-only route, non-admin caller |
| `/problems/bad-origin` | 403 | Cookie-authenticated non-GET without a matching `Origin` |
| `/problems/password-change-required` | 403 | `must_reset` |
| `/problems/not-found` | 404 | Unknown id or route |
| `/problems/conflict` | 409 | Setup already complete |
| `/problems/location-has-batches` | 409 | Delete blocked; `instance` is the location |
| `/problems/batch-unavailable` | 409 | Consume lost the race |
| `/problems/last-admin` | 409 | Deleting the only administrator |
| `/problems/cannot-delete-self` | 409 | Self-delete |
| `/problems/cannot-demote-self` | 409 | Admin removing their own rights |
| `/problems/invalid-input` | 422 | Validation; `violations` carries the rule tokens |
| `/problems/invalid-barcode` | 422 | Not 8–14 digits |
| `/problems/rate-limited` | 429 | A bucket is empty; `Retry-After` in seconds |
| `/problems/upstream-unavailable` | 502 | Open Food Facts failed after retries |
| `/problems/internal` | 500 | Anything unexpected; fixed `title`, `X-Flow-ID` for log lookup |
| `/problems/unsupported-version` | 406 | Transport level, not documented per operation |
| `/problems/unsupported-media-type` | 415 | Transport level, not documented per operation |

Rule tokens keep the D18 vocabulary and gain one: `invalid`, for a cursor, `limit` or `sort` value the request cannot use. The SDK maps `type` → sentence (`errorMessages.ts`); there is no second `code` member.

### Headers

`Location` on every `201` (`#180`), carrying the resource's rooted path — a URI-reference the client resolves against the request URI — and absolute only when `FRESHGUARD_BASE_URL` names the origin. The request's `Host` is caller-controlled and never reaches a redirect header: `curl -L` follows `Location` on a `201`, so echoing it would be an open redirect (`gosecurity:S5146`). Collection links stay absolute, built from the setting or the request, because they are body content a client reads rather than a redirect it follows. `X-Flow-ID` accepted, generated as a UUIDv7 when absent, echoed, logged as `flow_id` (`#233`, `#184`); it replaces `X-Request-Id`, which is deleted. `Retry-After` on `429` rather than `X-RateLimit-*`: the buckets are per-IP sliding windows, and `#153` accepts either.

## Execution

Four pull requests, each green on `make check` and each revertable.

1. **Problem JSON** — route table (`routes()` returns `[]route` and registers from it), the envelope in `internal/httpapi/httpapi.go`, every handler's failure path, the 218 Go tests that assert the old shape, `web/src/api.ts`, `errorMessages.ts` and the locales. Tests: one table over every failure type asserting media type, `type`, `status`, no wrapped error; `violations` per rule token; no `charset` in any `Content-Type`.
2. **Collections** — keyset pagination in `internal/inventory` (items, locations) and `internal/auth` (users), cursor encode/decode, the page object and link builder, `web/src/api.ts`'s page types, the three list views and the fetch-all loop in `ItemFormView.vue`. Tests: cursor round-trip, stable paging across ties on the sort key, a cursor whose row was deleted, unusable `cursor`/`limit`/`sort` → `422` with `{"field":"cursor","rule":"invalid"}`, links absolute.
3. **URLs and headers** — media-type negotiation middleware, `/v1` removal, bulk endpoints deleted (list views loop `DELETE`), `consumptions`, barcode miss → `404`, `Location`, `X-Flow-ID`, `Retry-After`, plus the probe paths in `Makefile`, `.github/workflows/docker.yml`, `cmd/freshguard`'s healthcheck and `mobile/android`'s `ServerProbe`. Tests: `Accept` matrix (v1, plain JSON, absent, unsupported → 406), write `Content-Type` matrix (415), `Vary` present, flow id echoed and generated, `Location` on each create, old paths → `404 not-found`.
4. **OpenAPI document** — `docs/openapi.yaml` (single self-contained file, 3.1) plus `internal/httpapi/openapi_test.go` that parses it (`gopkg.in/yaml.v3`, test-only) and asserts both directions against the route table, and the style rules we adopted: snake_case properties, kebab path segments, no verbs, `problem+json` on every 4xx/5xx, security on everything but health, page-object shape. Then the docs: `api.md` rewritten, `architecture.md`'s package table and its stale "cookie or bearer token" line, `REWRITE.md`'s `D32` row and deviation rows, `android.md`'s probe path.

## Consequences

- `make size`, `make rss` and `make cold` are untouched: no runtime dependency, no new binary path. `make cold`'s target path moved from `/api/v1/health` to `/api/health` in the same commit as the Makefile.
- The Android app must ship in lockstep with the server once: `ServerProbe.HEALTH_PATH` moves. Old APKs are not supported — no user is running one.
- A route change is now a spec change in the same pull request, enforced by the drift test. That is the `#100` API-first requirement, and it is the part that keeps the rest from rotting.
- No OpenAPI **UI** is added: the spec is a document, not a served screen, so the freeze list is untouched.
