---
title: Architecture
summary: "Packages, request flow, SQLite concurrency, auth, embedded assets, configuration, the dev loop and how the acceptance numbers are measured."
audience: developer
section: Internals
specs: []
screens: []
order: 20
---

# Architecture

One static Go binary serves a JSON API and an embedded Vue SPA. State is one SQLite file. There is no message queue, no background worker, no cache server and no second process.

```
┌──────────────── browser / Android WebView ────────────────┐
│  Vue 3 SPA (embedded)  ──fetch──►  /api/*                 │
└───────────────────────────────┬───────────────────────────┘
                                │  JSON over HTTP
┌───────────────────────────────▼───────────────────────────┐
│  freshguard (single static binary)                        │
│                                                           │
│  httpapi ── auth middleware ── handlers ── inventory      │
│      │                                       │            │
│      ├── barcode (Open Food Facts client)    │            │
│      └── web (go:embed all:dist)             │            │
│                                              ▼            │
│                                   store: writer (1 conn)  │
│                                          readers (4 conns)│
└───────────────────────────────┬───────────────────────────┘
                                │
                        data/freshguard.db (WAL)
```

## Packages

| Package | Responsibility | Depends on |
| --- | --- | --- |
| `cmd/freshguard` | Flag parsing, subcommand dispatch, signal handling, shutdown, `-ldflags` version. | everything below |
| `internal/config` | Environment to `Config`; every field has a default, nothing is required. | stdlib |
| `internal/store` | `Open(dataDir)`, embedded migrations, `PRAGMA user_version`, writer/reader pools, `Optimize`. | `modernc.org/sqlite` |
| `internal/ids` | UUIDv7 generation (`google/uuid` `NewV7`). | `google/uuid` |
| `internal/pagination` | Keyset paging for the three collections: `?limit=`/`?sort=`/`?cursor=` parsing, the opaque cursor, the null-aware predicate and `ORDER BY` SQL, and the page's own links. No state, no domain. | stdlib |
| `internal/inventory` | Items, batches, locations, tags; computed quantity; tiered search; consume; location deletion; cycle checks. Pure `database/sql`, no HTTP. | `store`, `ids`, `pagination` |
| `internal/auth` | Users, argon2id, session create/verify/revoke, must-reset, password reset tokens, admin rules. | `store`, `ids`, `pagination` |
| `internal/barcode` | Open Food Facts lookup: validation, cache, retries, timeouts, result classes. | stdlib |
| `internal/httpapi` | Routes, middleware (auth, origin, rate limit, content negotiation), RFC 9457 problems, absolute page links, SPA serving, and the drift test that holds `docs/openapi.yaml` to the mux. | all of the above |
| `internal/web` | `//go:embed all:dist`, static file handler, SPA fallback, cache headers. | stdlib |

Rules of thumb: `inventory` and `auth` never import `net/http`; handlers never write SQL; the store never formats JSON. `internal/web/dist/.gitkeep` is committed so `go build` works before the first `make web`.

The SPA has no packages, only directories, and three of them carry a rule:

| Directory | Holds | The rule |
| --- | --- | --- |
| `web/src/views/` | One SFC per route: the toolbar, the collection state and the row markup a screen owns. | A view calls one function per API read and never `fetch`. |
| `web/src/components/` | Shared controls and shells, including `DataTable` with `DataTableCell` and `SelectionCell` ([ADR 0009](adr/0009-semantic-tables.md)). | A shell owns structure and nothing else; the controls inside its cells keep their own wrappers. |
| `web/src/columns/` | Each screen's column table — keys, labels, fixed widths — as a plain declaration. | Columns are data, not logic: one file per screen, excluded from copy-paste detection because they are parallel by nature rather than shared. |

## Request flow

`GET /api/items/0190…` → `httpapi` mux (`"GET /api/items/{id}"`) → `auth` middleware resolves the session cookie into a `User` in the request context → handler validates and calls `inventory` → `inventory` reads through the reader pool and writes through the writer → handler writes JSON or a problem object.

Every write path is one transaction. There is no cross-request state, no cache to invalidate, and no event bus.

## SQLite

- Two `*sql.DB` handles: **writer** (`SetMaxOpenConns(1)`) and **readers** (`mode=ro`, `SetMaxOpenConns(4)`).
- Connection pragmas: `journal_mode=WAL`, `busy_timeout=5000`, `foreign_keys=ON`, `synchronous=NORMAL`, `temp_store=MEMORY`.
- `PRAGMA optimize` on start; `analysis_limit=1000`.
- Migrations: `internal/store/migrations/NNNN_name.sql`, applied in numeric order inside a transaction, each bumping `PRAGMA user_version`. An applied file is never edited.
- Backups: stop the server so no writes can continue, run `PRAGMA wal_checkpoint(TRUNCATE)`, then copy `freshguard.db`. The checkpoint moves committed WAL data into the database file; copying while writes continue is not a consistent backup.

## Auth

- **Passwords**: argon2id, `time=2`, `memory=64 MiB`, `threads=4`, `keyLen=32`, 16-byte salt, PHC string in `users.password_hash`.
- **Sessions**: `fg_session` cookie, 32 random bytes base64url, `HttpOnly`, `SameSite=Lax`, `Secure` when the request is HTTPS. Only `sha256(secret)` is stored. TTL 30 days, sliding, refreshed at most once per hour to avoid a write per request.
- **Origin check**: `sessionFrom` makes it, so it covers exactly the cookie-authenticated routes. There, a request that is neither `GET` nor `HEAD` carries `Origin` (or `Sec-Fetch-Site: same-origin`) whose host equals the request host; `GET` and `HEAD` are exempt. The public operations — `POST /api/setup`, `POST /api/session` and the two `/api/password-resets/{token}` — never reach `sessionFrom`: their body carries the credential, and a cookie that happens to ride along is ignored (D20).
- **Must reset**: an admin-set temporary password sets `must_reset = 1`. Until the user chooses a new one, every endpoint except `GET /me`, `PATCH /me` and `DELETE /session` answers `403 must_reset`; signing out stays reachable so a flagged account is never trapped. A CLI reset link lets the user choose the password and clears the flag.
- **Rate limits**: in-memory fixed-window counters — 10 login attempts per 15 minutes per IP+email, 600 requests per minute per IP for every other API route except health. The barcode route adds its own 60-per-minute per-user bucket.
- **Setup**: `POST /api/setup` succeeds only while `users` is empty; `GET /api/health` reports `setup_required`.

## Embedded assets

`internal/web` embeds `dist/` with `//go:embed all:dist`. Serving rules:

- `/assets/*` → `Cache-Control: public, max-age=31536000, immutable` (Vite hashes names).
- `index.html` → `Cache-Control: no-cache`.
- Any `GET`/`HEAD` that is not `/api/*` and does not name a file → `index.html` (SPA history fallback).
- Unknown `/api/*` → `404` `/problems/not-found`, never `index.html`.

Compression is left to the reverse proxy; if a deployment has none, add gzip in a later change (not v1).

## Android shell

`mobile/android` is a one-module Kotlin app (`app.freshguard.shell`): a capability host around the household's own server. It bundles no web assets — it loads the server's own origin, which is the only origin the cookie and origin check will accept — and it grows only where a browser cannot go: the capability bridge (D28), client-computed expiry digests (D29) and an updater that reads its own release manifest. `docs/android.md` is the appendix.

- **Address, once.** `ServerAddress.parse` is pure Kotlin and unit-tested: it trims, infers `http` for LAN hosts and `https` for everything else, keeps the path, drops the query and fragment, rejects any other scheme and out-of-range ports, and returns a base URL that always ends in `/`. `ServerAddressStore` remembers the result in `SharedPreferences`.
- **Session.** Sign-in happens inside the `WebView`, so the `fg_session` cookie lives in the WebView's cookie jar. `onPause` flushes it, and `android:configChanges` keeps rotation from reloading the page into a signed-out state.
- **Back** walks the WebView history and only then leaves the app.
- **Changing the address later** is a launcher shortcut (long-press the icon), because the shell deliberately has no native chrome to hang a menu on; backing out of the address screen returns to the app instead of closing it.
- **Failures** replace the page with a retry/change-address panel; a failed subresource is ignored, because a missing font is not a missing server.
- **Camera**: the page's `getUserMedia` is answered in `WebChromeClient.onPermissionRequest` — a WebView denies every request without it — and the runtime `CAMERA` grant is requested on first use. `getUserMedia` also needs a secure context, so scanning works when the server is served over https (or through `localhost`); over plain http the SPA falls back to typing the barcode, which is why `CAMERA` is declared optional with no `<uses-feature required>`.
- **Cleartext is expected**: a household server is usually plain http on a LAN, so `usesCleartextTraffic` is on, and setup asks the user to confirm a cleartext address before anything is loaded.
- **Proving the address first.** Every launch — and every "Connect" — probes `GET /api/health` before the WebView loads a page, and turns the answer into one of four screens instead of a blank one. `docs/android.md` has the outcome table.
- **The bridge and the digest.** `window.freshguardShell` is frozen at document start on the saved origin only, and the `notifications` capability schedules one inexact alarm per day of expiring stock. Both are described in `docs/android.md`; the update train is in `docs/releases.md`.
- **Permissions**: `INTERNET`, `ACCESS_NETWORK_STATE`, `RECEIVE_BOOT_COMPLETED`, `POST_NOTIFICATIONS` (lazily), `ACCESS_LOCAL_NETWORK` (on setup, API 37+) and `CAMERA` (on first use, optional). Nothing else is declared.

`make android` (lint, unit tests, debug APK) and `make android-release` (the same, signed) need the Android SDK — platform 37 and build-tools 37 — reachable through `ANDROID_HOME` or `mobile/android/local.properties`, plus a JDK 17 or newer (CI pins 21). It is outside `make check` for that reason; `.github/workflows/android.yml` runs the same command and uploads `app-debug.apk` as an artifact. The Gradle wrapper is committed, so no Gradle install is required, and Dependabot keeps `gradle/libs.versions.toml` current.

## Packaging

`Dockerfile` is three stages and no more: `node:26-alpine` builds the SPA, `golang:1.27-alpine` builds the binary with the SPA copied in, and `gcr.io/distroless/static-debian13:nonroot` runs it. The result has no shell, no package manager and no OS packages — only the binary, `ca-certificates` from the base, and a `/data` directory created at build time and owned by `65532:65532` so a fresh named volume is writable without a start-up `chown`.

- Base images are pinned by tag **and** digest: the tag stays readable and bot-bumpable, the digest is what runs.
- The build stage pins `GOTOOLCHAIN=local`, so an image digest older than `go.mod` fails the build loudly instead of downloading a second compiler and voiding the pin.
- `VERSION` is a build argument, because a Docker build has no git to describe; it lands in `-X main.version` and in the `org.opencontainers.image.version` label. A published release passes its tag verbatim (`v0.0.1`) and a branch build the short commit SHA, so the binary, `/api/health` and the image label all name the same thing; `docs/releases.md` owns which build gets which.
- The probe is `/freshguard healthcheck`, not `curl`: there is no curl in a distroless image.
- `docker-compose.yml` is one service with the named volume `freshguard-data` at `/data`. It carries `build:` so a checkout starts without a registry, and takes `FRESHGUARD_IMAGE` to run the published image instead.
- `make image-size` measures the image against the same 30 MB budget as the binary; `govulncheck` and `pnpm audit --prod` run beside it, so an advisory fails CI.

The operator-facing version of all this — install, first run, backup, upgrade, proxy — is `docs/DEPLOYMENT.md`.

## Configuration

| Variable | Default | Purpose |
| --- | --- | --- |
| `FRESHGUARD_ADDR` | `:8080` | Listen address. |
| `FRESHGUARD_DATA_DIR` | `./data` | Directory holding `freshguard.db` (and WAL files). Created with `0750`. |
| `FRESHGUARD_BASE_URL` | unset | Absolute origin for the collection page links and for reset links printed by the CLI. Set it behind a reverse proxy: proxy headers are never read. |
| `FRESHGUARD_LOG_LEVEL` | `info` | `debug`, `info`, `warn`, `error`. |
| `FRESHGUARD_SESSION_TTL` | `720h` | Sliding session lifetime. |
| `FRESHGUARD_OFF_BASE_URL` | `https://world.openfoodfacts.org` | Open Food Facts endpoint; tests point this at a fake. |
| `FRESHGUARD_TZ` | `UTC` | Zone used by date-only logic and log timestamps. |

Nothing is required: `./freshguard` in an empty directory starts a working server and prints the setup URL.

## Subcommands

| Command | Purpose |
| --- | --- |
| `freshguard` / `freshguard serve` | Run the server. |
| `freshguard healthcheck` | Exit 0 when `GET /api/health` answers; the container probe. |
| `freshguard version` | Print the build version from `-ldflags`. |
| `freshguard user create --name --email [--admin]` | Create an account when the setup page is not an option; the first account is always an administrator. |
| `freshguard user password <email>` | Print a single-use reset link (uses `FRESHGUARD_BASE_URL`). |

## Dev loop

Prerequisites: Go 1.27+, Node 26+, pnpm 12+. Go alone builds and runs the server; Node and pnpm are needed for the SPA and for `make check`.

| Target | What it does |
| --- | --- |
| `make dev` | `vite` on :5174 proxying `/api` to `go run ./cmd/freshguard` on :8080 (`FRESHGUARD_DATA_DIR=./data-dev`). |
| `make web` | `cd web && pnpm install --frozen-lockfile && pnpm run build` → `internal/web/dist`. |
| `make server` | `make web`, then `CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X main.version=$(git describe …)" -o bin/freshguard ./cmd/freshguard`. The SPA is embedded, so the binary is only built after the frontend is. That `git describe` is a local build's version: CI stamps a release from its tag and a branch build from its short SHA. |
| `make test` | `go test ./...` and `cd web && pnpm run test`. |
| `make check` | `gofmt -l`, `go vet`, `staticcheck`, `gocognit`, `vue-tsc`, ESLint, `vite build`, then one `go test`/Vitest pass with coverage. The correctness gate; CI runs it beside the budgets and the audit, and the coverage reports Sonar reads fall out of it. |
| `make cover` | The test pass inside `make check`: `go test -count=1 -covermode=atomic -coverprofile=coverage.out` and `pnpm run test:coverage`. |
| `make size` | Strip and report binary size; fails above 30 MB. |
| `make rss` | Start the binary on a temp data dir, `curl /api/health`, report `ps -o rss=`. Fails above 50 MB. |
| `make cold` | Time the first response on a fresh data dir. Fails above 200 ms. |
| `make budgets` | `size`, `rss` and `cold`: the numbers CI enforces. |
| `make audit` | `govulncheck` over the Go module graph and `pnpm audit --prod --audit-level moderate`; an advisory fails the build. |
| `make image` | `docker build` the multi-stage, distroless, non-root image tagged `freshguard:$(git describe)` — the local tag; CI replaces both through `--build-arg VERSION` and the release tag. |
| `make image-size` | Build the image and fail above 30 MB — the acceptance artefact is the image, not the bare binary. |

No dev container, no second toolchain, no shell scripts: `go` and `pnpm` are the whole dev loop, and Docker is packaging only.

## Testing

| Layer | Tool | Covers |
| --- | --- | --- |
| `internal/store` | `go test` with `t.TempDir()` | Migration idempotency, pragmas, `user_version`. |
| `internal/pagination` | table-driven `go test`, no database | Cursor round-trip, every unusable `limit`/`sort`/`cursor`, the keyset predicate, the page's links in both directions. |
| `internal/inventory` | table-driven `go test` | Search tiers and determinism, consume, computed quantity, cycle rejection, tag upsert, keyset pages over ties and absent sort keys. |
| `internal/auth` | table-driven `go test` | argon2 verify, session expiry, reset token single use, last-admin rules, keyset paging over ties. |
| `internal/barcode` | `httptest` fake OFF | Success, not found, invalid, upstream failure, timeout, retry, cache TTLs. |
| `internal/httpapi` | `httptest` + temp data dir | Auth, origin rejection, `must_reset`, validation rule tokens, the page object and its links, the problem table, SPA fallback. |
| `web/` | Vitest + Vue Test Utils | API client, error-to-message mapping, locale detection, screen states. Locale key parity is a `vue-tsc` failure, not a test. |

No browser E2E in v1. The port's screen-by-screen walkthrough ran once, at `v0.0.1`; what guards a release now is the smoke test in `docker.yml` — the image boots, the probe answers, the SPA is served, the binary reports its tag, state survives a restart.

## Measuring the acceptance numbers

```sh
make size       # wc -c on bin/freshguard after strip
make rss        # ps -o rss= after GET /api/health on a fresh data dir
make cold       # time to the first health response on a fresh data dir
make image-size # docker image inspect --format '{{.Size}}' on the built image
```

All four fail the build when they exceed their budget, so the numbers cannot rot silently. CI runs them beside `make check`.
