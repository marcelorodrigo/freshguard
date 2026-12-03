---
title: Decisions and scope
summary: "What is in scope and frozen out of it, why the app differs from the panel it replaced, the full decision log with its rationale, and the budgets CI enforces."
audience: developer
section: Rewrite
specs: []
screens: []
order: 10
---

# Decisions and scope

FreshGuard is one Go binary with SQLite and a Vue SPA embedded in it, moved off Laravel 13 + Filament 5 + MariaDB + DDEV. The model is [OpenTodo](https://github.com/OpenTodoApp/OpenTodo) — the same architecture at roughly one fortieth of the size. The port is finished; `import.md` records the data move and `releases.md` records how it ships from here.

This file is the contract for what the code is allowed to be: what is frozen out, why a user-visible behaviour differs from the panel it replaced, every decision with its rationale, and the budgets the build enforces. `architecture.md`, `schema.md`, `api.md`, `import.md`, `DEPLOYMENT.md` and `releases.md` are its appendices.

## Budgets

| Goal | Target | Measured by |
| --- | --- | --- |
| Smaller server process | one static binary ≤ 30 MB stripped, `CGO_ENABLED=0` | `make size` |
| Small memory footprint | ≤ 50 MB RSS idle with the SPA served | `make rss` |
| One container | no MariaDB, no Redis, no queue worker | `docker compose up` starts the app only |
| Fast start | ≤ 200 ms to first byte on `GET /api/health` | `make cold` |
| One-file backup | with the server stopped, `PRAGMA wal_checkpoint(TRUNCATE)` then copying `data/freshguard.db` is a complete backup | documented, no extra tooling |
| Android app | a capability host that loads your own server and updates itself | signed APK on the `android-v*` train, `latest.json` manifest |
| Agent-friendly stack | Go + TypeScript + Kotlin, conventions written down | `make check` is the only gate |

## Freeze list

Not in v1, and not in scope by accident:

- Reports, statistics, charts, history of consumed items.
- Import/export in the UI.
- Shopping lists, recipes, meal plans, photos of items, expiry prediction.
- A batch search page; batches are only visible inside their item.
- Push, a server-side reminder job and any delivery channel: expiry reminders are computed by the client and scheduled on the phone (D29).
- API tokens: the Android shell uses the WebView session and reads reminders over it, so nothing needs a bearer token.
- Widgets, biometric unlock, share-sheet receivers, geofences, microphone, haptics (OpenTodo has them; FreshGuard has no feature that needs them).
- Theming beyond the two schemes: per-origin themes, an accent-colour picker, high-contrast or custom palettes, `prefers-contrast`, and time-of-day or battery-driven themes. System/Light/Dark is the whole feature (D31).
- GraphQL, gRPC, MCP, an OpenAPI **UI** (the contract ships as `docs/openapi.yaml`, a file with no screen), backups UI, multi-tenancy.

Anything in neither the appendix documents nor the deviation table below is out of scope until it is written down as a decision.

## Deviations

Deliberate differences a user can see, relative to the Laravel + Filament panel this replaced. They are not bugs: where one is a detail nobody built rather than a choice, it says so.

| Change | Reason |
| --- | --- |
| No open registration after setup, no email verification, no email-change verification, no password-reset mail, and no **Verified** column or field. | There is no SMTP in the system, and setup works only while there are zero users; that removes `FRESHGUARD_REGISTRATIONS_ENABLED` and its failure modes. |
| No "remember me"; every session slides for `FRESHGUARD_SESSION_TTL`, which defaults to 30 days. | One behaviour, no flag nobody understands — and the lifetime stays a deployment setting rather than a per-login one. |
| No "forgot password" link; recovery is `freshguard user password <email>` (single-use link printed to stdout) or an admin-set temporary password. | Replaces mail without adding a mail server. |
| Tag suggestions are ordered by usage, not by the recency of the 50 most recently updated items. | Falls out of normalized tags; keeps the same 50-entry cap. |
| Choosing a location's parent rejects cycles: self, child, deeper descendant. | The old form let a location become its own grandchild. |
| The barcode camera is `vue-qrcode-reader`, not `html5-qrcode`; the modal, the button and the prefill rules are unchanged. | `html5-qrcode` has had no release since April 2023. |
| The profile screen carries a locale switcher (English, Português do Brasil), and a `must_reset` user sees the change-password form before any screen except the profile. | The app now ships two locales. |
| The profile screen carries an Appearance switcher (System, Light, Dark) and the app follows the operating system while it is on System, including the native setup screen and the frame around the web content. | The palette carries both schemes already; leaving the dark branch unreachable behind a device setting the browser may not honour would ship half a theme (D31). |
| Filament's generic modal wording ("Are you sure you want to delete…") is reproduced in spirit, not verbatim. | Per-screen copy beats one string serving ten screens. |
| The three list screens show Previous and Next only: no "Page 3 of 5", no item count, no last-page jump. A page is reached by the links the API hands out, and the bar is absent when the collection fits in one page. | The API answers no total (`#254`), so a counter would be a second request or a lie; a keyset cursor names a row rather than a position, so there is no page number to show. |
| The collection query is `?limit=`, `?sort=` and `?cursor=`: `dir` is refused, while the old `page`/`per_page` are simply ignored. | `?sort=name,-created_at` carries the direction per key, and an offset page skips or repeats rows when one is inserted or deleted between requests. `dir` is a parameter that now means nothing, so a stale client gets a 422 instead of the wrong order; a page number can be ignored without changing which rows come back. |
| No bulk delete anywhere, users or stock: a selection is one `DELETE` per row, so each self, last-admin and location-holds-batches rule is evaluated against a single row. A selection that loses a row keeps the rows that went and names the ones that stayed. | One delete path per invariant beats a batch form the rules have to special-case, and a household list is ten rows. |
| Sign-in and setup land on `/items`, not the dashboard; a deep link still wins, and the 404 fallback also points at `/items`. | The items list is the screen the household opens, and the dashboard is empty most days. |
| The batches table inside the item edit screen has no search box and no sortable headers; rows stay ordered by expiration ascending. | Filament's relation manager had both; one item's batches is a short table by construction. |
| Batch row actions are labelled buttons, not icon buttons; the test hooks and the confirmation dialog are unaffected. | No icon set is installed, and a label needs no tooltip. |
| The batch **Location** field is a native `<select>`, not a searchable one; every location is offered and there is no type-to-filter. | No combobox exists in the tree, and a household's location tree is small. |
| `prefers-reduced-motion` is ignored: the drawer transition, the modal and the toast fade keep animating. | Not a choice — an unbuilt detail. The media query is a small job when someone asks. |
| A session that expires mid-use surfaces the failed request's error instead of redirecting to `/login`; the copy exists as `errors.unauthorized`, and signing in again recovers. | Every 401 surfaces the same toast; the redirect is not built. |

## Decision log

| # | Decision | Why | Rejected |
| --- | --- | --- | --- |
| D1 | Rewrite in place on `rewrite/go-sqlite`, merged once; Laravel deleted in a follow-up PR after a week in production. | Keeps git history, the 200 tests that encode rules, and the issue log; a rollback window costs one tag. | New repository; sidecar Go service next to Laravel. |
| D2 | Go 1.27, stdlib `net/http` with method-pattern `ServeMux`, `modernc.org/sqlite`, embedded SQL migrations, `slog`. | The OpenTodo pattern; no router, no ORM, no cgo. | chi/echo, GORM/sqlc, mattn/go-sqlite3 (cgo). |
| D3 | Server-authoritative REST; no op log, no LWW, no offline writes. | Conflicts are "did I already eat the yogurt"; row-level last write wins. | OpenTodo's full local-first sync. |
| D4 | Vue 3.5 + Vite 8 + Tailwind 4 SPA built to `web/dist` and embedded with `go:embed`. | Matches the `canastra` recipe; Nuxt's server half is dead weight when Go serves the files; no React anywhere in the author's repos. | Nuxt SPA, React, Go templates + htmx, keeping Filament. |
| D5 | Single household: setup-while-empty, admin-created members, `fg_session` cookie, argon2id, no SMTP. | Self-hosted by definition; email adds a config surface for zero value. | Open registration, OIDC, passkeys, TOTP. |
| D6 | UUIDv7 text primary keys. | Sortable, no sequence clashes, works as a URL id. | Auto-increment integers, UUIDv4. |
| D7 | Tags normalized into `tags` + `item_tags`. | Tag filters, counts and suggestions become SQL; the `Cache::forget('item_tag_suggestions')` observer disappears. | JSON column (today's shape). |
| D8 | No `items.quantity` column; quantity is computed from batches. | Hundreds of rows make an aggregate free; deletes the observer, the double-write bug class and the item-then-batch lock ordering. | Stored column maintained in the same transaction; SQLite triggers. |
| D9 | `batches.location_id` is `ON DELETE RESTRICT`; location parents are cycle-checked; `parent_id` is `ON DELETE SET NULL`. | Makes "location contains inventory" and "child locations become root locations" true in the database, not just in a handler. | Handler-only checks. |
| D10 | The cutover moved the household with a one-shot JSON export from Laravel and a Go importer; both are deleted, and `password_hash` was exported but never imported. | The export ran where the model layer knew the quirks; carrying the old hash format forward would have been a compatibility burden for one household, so every account was reset instead. | `mysqldump` transforms, manual re-entry, keeping bcrypt, an unauthenticated command endpoint. |
| D11 | Expiry reminders shipped after the port, and then not as a job: `GET /api/reminders` plus a schedule the phone owns (D29). | The only background job the system ever needed; a read-only endpoint fed to a local alarm is smaller than a cron, a delivery channel and a token. | Shipping v1 with a job runner; a server-side scheduler. |
| D12 | The Android app is a capability host, not a second frontend: it proves a server address, loads that server's own origin in a `WebView`, and grows only where a browser cannot go (D28) — a bridge, expiry digests, an updater. It ships a signed APK on its own `android-vX.Y.Z` train and updates itself from its own release page. | The API authenticates with a `SameSite=Lax` cookie plus an origin check on every write, so the only origin that can write is the server's own; a bundled or wrapped app would be `403 bad_origin` everywhere. The number of native screens is zero, so nothing has to be kept in step with the SPA. | Bundling web assets or a TWA (needs `assetlinks.json` on each user's domain); native Compose screens; Play Store distribution; silent installs (impossible without device owner). |
| D13 | UI components are shadcn-vue-style, copied into `web/src/components/ui`, on `reka-ui` primitives. | Accessible dialog/combobox/popover behaviour is the hard part and the part agents get wrong; the markup stays ours and Tailwind-native. | All hand-rolled; PrimeVue; Vuetify. |
| D14 | `vue-qrcode-reader` behind one `<BarcodeScanner>` wrapper. | Vue-native component over zxing, supports EAN-13/CODE-128, owns camera lifecycle, permissions and torch. | `html5-qrcode` (unmaintained), `barcode-detector` (newer, but the whole camera component becomes ours), native ML Kit. |
| D15 | `vue-i18n` 11 with `en` and `pt-BR`; `pt-BR` typed against the `en` schema. | Two locales ship now; a missing key must fail `tsc`, not fall back to English in production. | `en` only; a hand-rolled `t()`; hardcoded strings. |
| D16 | AGPL-3.0. | Self-hosted software with a network clause, and it makes inheriting OpenTodo's patterns legally clean. | MIT. |
| D17 | Mirror OpenTodo's package shape, not its size: `config`, `store`, `inventory`, `auth`, `httpapi`, `barcode`, `web`, `ids`. No tenancy, OTel, MCP, backup, OpenSpec, codesize guards. | Same mental model for anyone who knows OpenTodo, without 80 packages. | One flat `internal/app` package. |
| D18 | Failures are RFC 9457 problem objects (`docs/adr/0001`): a fixed `type`/`title`/`status`, and field errors as rule tokens in `"violations":[{"field":"name","rule":"required"}]`, never prose. | The UI localizes; the API stays locale-free. | Translated server messages, a bespoke error envelope. |
| D19 | Cookie auth with `SameSite=Lax` + origin check on non-GET; no CSRF token. | Matches OpenTodo; an SPA with an explicit origin check needs no double-submit dance. | Laravel's CSRF token, token-only auth. |
| D20 | No `api_tokens` table. | Nothing consumes the API outside the SPA: the Android shell uses the WebView session, and reminders are read over it. A token would be a credential at rest protecting nothing. | Shipping tokens ahead of a client. |
| D21 | No background work in the server: no `jobs` package, no scheduler, no `notify`. | Reminders were the only job, and the phone now owns them (D29). | Scaffolding a runner for a workload that does not exist. |
| D22 | These documents are the first commit on `rewrite/go-sqlite`; `master` stays untouched until the rewrite merges. | The plan changes as the port reveals things; it belongs with the code it describes, and `master` keeps a working Laravel app until cutover is proven. | Landing the docs on `master` first. |
| D23 | pnpm 12 with a committed `web/pnpm-lock.yaml`. | A strict, content-addressed store: no phantom dependencies, lifecycle scripts blocked by default, one lockfile per app. | npm (hoisted, permissive resolution), yarn, Bun. |
| D24 | `vue-router` 5 with HTML5 history and navigation guards. | Client routes, deep links, setup/login redirects and the `must_reset` gate need one owner; the server already falls back to `index.html`, so hash routing or a hand-rolled matcher would only add bugs. | Hand-rolled history handling; TanStack Router; no client router. |
| D25 | The runtime image is `distroless/static-debian13:nonroot`, pinned by tag **and** digest; the probe is `freshguard healthcheck`; `make server` builds the SPA first; the audit gate is `govulncheck` plus `pnpm audit --prod --audit-level moderate`. | The binary is the whole app, so the image needs no shell, no package manager and no curl; a digest makes the base immutable while the tag keeps it bot-bumpable; auditing only production dependencies keeps a dev-only advisory from blocking a release while still failing on what ships. | An alpine image with a shell for the probe; `latest` tags; auditing every dependency including the test harness. |
| D26 | The `go` directive is the security floor: `make audit` runs on exactly the toolchain it names. A standard-library advisory is answered by raising that patch and refreshing the `GO_IMAGE` digest — never by muting the gate. | The server is `net/http`, so stdlib findings are real attack surface; pinning the patch makes local, CI and the release image agree on the compiler that produced the binary. | CI tracking `stable` (drifting, non-reproducible); ignoring stdlib advisories. |
| D27 | release-please owns the version, the changelog and the tag: Conventional Commit types on `master` decide the bump, the bot opens `chore(release): X.Y.Z`, a human merges it, and the release event builds the image from that tag. | The number, the notes and the artefact have to come from one decision; hand-tagging drifts from what shipped, and a `GITHUB_TOKEN` pull request triggers no checks, so on a protected branch it could never merge. | Hand-tagged releases; `semantic-release`; a hand-written `CHANGELOG.md`; tagging from CI on every merge. |
| D28 | The capability bridge is one contract, frozen before any capability existed: document-start `window.freshguardShell` (`bridge`, `app`, `platform`, `capabilities`, `call`), envelope `{id, method, args}` → `{id, result}` or `{id, error}`, installed on the saved origin and the main frame only, and absent — not stubbed — everywhere else. | A page that cannot tell "no device" from "no answer" hangs on a promise that never settles; a contract written after the first capability is a contract two features already disagree about. Absence is the degradation path: the SPA reads it as a plain web app. | A `@JavascriptInterface` object (no origin control, no reply channel); a capability-shaped API from day one; bundling the SPA so the bridge is always present. |
| D29 | Expiry reminders are computed by the client: `GET /api/reminders` returns the batches inside their own location's window, the SPA groups them into one digest per day for the next seven days, and Android schedules one inexact `AlarmManager` alarm at 09:00 local per day. | One read-only endpoint plus a local alarm replaces a cron, a delivery channel and a token, and the notification names the date instead of claiming current stock. Inexact alarms avoid a permission that is frequently denied for no gain. The price — the horizon is only as fresh as the last app open — is the right amount of correctness for a household expiry list. | A server-side scheduler with push, web push, or a Play/FCM channel; exact alarms. |
| D30 | `targetSdk` is 37, so setup asks for `ACCESS_LOCAL_NETWORK` before the first page load; a denial is a screen with a link to app settings, never a blank page. | From API 37 local-network traffic is blocked by default and the WebView inherits the host app's state with no dialog of its own, so an unasked permission fails as a white screen. Users on older devices are unaffected and never re-onboard. | Staying on 36 indefinitely; asking lazily after the first failed load. |
| D31 | The scheme is a client preference: `system` (the default), `light` or `dark`, stored per browser under `freshguard.theme`, applied as `.dark` on the root element by a blocking head script and live-subscribed to `prefers-color-scheme` while on `system`. The Android shell follows the device through its `DayNight` theme and leaves `uiMode` in the activity's handled list, so a flip re-themes without reloading the WebView. | The choice belongs to the person at the screen, not to the household: a server-side preference would sync a phone's scheme to a kitchen tablet, and it would need a schema and an API change for an answer the browser already stores. A CSS-media-only `system` state cannot be overridden, and a `data-theme` attribute would have to be read by hand where the token layer already keys off one class. The head script is what buys a flash-free first paint; its duplicate of the key and the literals is pinned by `themeDocument.test.ts` rather than by a comment. The native half is checked by hand, on a device, in both schemes: `make android` runs lint, the JVM tests and a debug build, but it cannot see a colour. | A per-user theme stored server-side; a `data-theme` attribute; algorithmic darkening through the AndroidX WebKit dependency (it only applies to pages that do not declare dark support, and this one does); `prefers-contrast` or custom palettes. |
| D32 | The API follows the Zalando RESTful API Guidelines, with the deviations in `docs/adr/0001-zalando-api-guidelines.md`: failures are RFC 9457 problems (D18), collections are keyset pages with absolute links and no total, the two bulk endpoints are deleted, `consumptions` replaces the consume verb, and v1 lives in the media type (`application/x.freshguard+json;version=1`), not in the path. `docs/openapi.yaml` is the contract and `internal/httpapi/openapi_test.go` fails when it and the mux disagree in either direction. | One route at a time with no external contract drifted for four years: a bespoke error envelope, offset paging with a total, two atomic bulk deletes and a `/v1` that never incremented. The household is the only consumer, which is exactly why nothing outside the repo ever complained; an external standard and a checked document make the drift visible to someone other than the author (`#100`). | A bespoke error envelope; path-based versioning; keeping the bulk endpoints behind `207`; offset pagination; an OpenAPI UI. |
