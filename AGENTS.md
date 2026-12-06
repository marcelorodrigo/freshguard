# Agents

FreshGuard is one Go binary that serves a JSON API and an embedded Vue SPA, backed by one SQLite file. The binary, the database file and one container are the whole system.

`docs/REWRITE.md` is the contract: scope and the freeze list, the known deviations, the decision log and the budgets. Read the decision row before changing an area it covers. `docs/architecture.md`, `schema.md`, `api.md`, `DEPLOYMENT.md`, `android.md` and `releases.md` are its appendices.

The repository was a Laravel app until the Go rewrite; the PHP tree is gone. Use the vocabulary the docs pin: `Item`, `Batch`, `Location`, `consume`, `expiry`, `Quick Consume`, `tiered search`.

## Layout

```
cmd/freshguard/      flag parsing, subcommands, signal handling, shutdown, version
internal/config/     environment to Config; every field has a default
internal/store/      Open, embedded migrations, writer/reader pools
internal/ids/        UUIDv7 generation
internal/inventory/  items, batches, locations, tags; no net/http
internal/auth/       users, argon2id, sessions; no net/http
internal/barcode/    Open Food Facts client
internal/httpapi/    routes, middleware, JSON envelope, SPA serving
internal/web/        go:embed all:dist + SPA fallback
web/                 Vue 3.5 + Vite 8 + Tailwind 4 SPA, pnpm
mobile/android/      capability host: WebView + bridge + alarms + updater (Kotlin)
docs/                the spec set: rewrite, architecture, schema, api, openapi, import, deployment, releases, adr/
```

Rules of thumb: `inventory` and `auth` never import `net/http`; handlers never write SQL; the store never formats JSON. Update `docs/architecture.md` when adding a package.

List the Android tree with `git ls-files mobile/android`: `app/build` holds thousands of generated intermediates and is ignored.

## Commands

| Command | Does |
| --- | --- |
| `make dev` | Go server on :8080 and Vite on :5174 with `/api` proxied. SPA edits hot-reload; Go edits need a restart. Uses `data-dev/`. |
| `make web` | Build the SPA into `internal/web/dist` for `go:embed`. |
| `make server` | Build one stripped, static `bin/freshguard` — after `make web`, because the SPA is embedded. |
| `make test` | `go test ./...` and the web tests. |
| `make check` | gofmt, vet, staticcheck, gocognit, vue-tsc, ESLint, the Vite build, then one Go/Vitest pass with coverage. The correctness gate; CI runs it beside the budgets and the audit, and the coverage reports Sonar reads fall out of it. |
| `make check-web` | The SPA half of that — `vue-tsc`, ESLint, Vitest — for a loop that touches only `web/`. |
| `make check-head` | The Go half of `make check` against `HEAD` in a throwaway worktree, so a working tree carrying someone else's unfinished change cannot answer for this one. `make check` reads the tree; this reads the commit. |
| `make token-parity BASE=<ref>` | Builds the SPA CSS at `BASE` (default `master`) and at the working tree, resolves every renamed palette utility through the token chain, and fails if a pair paints a different colour. How a colour-token sweep proves "nothing changed". |
| `make cover` | That same test pass on its own: Go and web coverage into `coverage.out` and `web/coverage/lcov.info`. |
| `make size` · `make rss` · `make cold` · `make budgets` | Enforce the budgets in `docs/REWRITE.md`; each fails over budget, and `budgets` runs all three. |
| `make audit` | `govulncheck` and `pnpm audit --prod --audit-level moderate`; an advisory fails the build. |
| `make workflows` | `actionlint` over `.github/workflows`, pinned by version through `go run`; the `Workflows` job in `go.yml` runs it on every pull request. |
| `make release-dry-run BRANCH=<pushed-branch>` | Prints the release pull request release-please would open for that branch, without creating anything. How a change to the release config is proven. |
| `make image` · `make image-size` | Build the distroless image; fail above the 30 MB image budget. |
| `make android` | Lint, test and build the debug APK in `mobile/android` — needs the Android SDK (platform/build-tools 37) and a JDK 17–25; not part of `make check`. The SDK comes from `ANDROID_HOME` or `mobile/android/local.properties` (`sdk.dir`, machine-local and ignored), and the JDK from `mobile/android/find-java-home.sh`, so no per-shell export is needed: it tries `GRADLE_JAVA_HOME`, then `JAVA_HOME`, then `~/.sdkman/candidates/java` and `/Library/Java/JavaVirtualMachines`. It does not read `/usr/lib/jvm` or `PATH`, so a JDK there is invisible to it until `JAVA_HOME` (or `GRADLE_JAVA_HOME`, which wins) names it; when it finds nothing at all, the wrapper falls back to `java` on `PATH`, so a supported JDK there still builds. |
| `make android-release` | The same with `assembleRelease`, signed from `FRESHGUARD_KEYSTORE` and the four signing values; what `.github/workflows/android-release.yml` runs. With no keystore the APK is unsigned and the release job refuses it. |
| `make android-helpers` | The table tests for the two shell helpers the Android build depends on: the tag-to-versionCode mapping (`.github/scripts/android-version.sh`) and the JDK discovery. CI runs it before building. |
| `make clean` · `make clean-data` | Drop build output; `clean-data` also deletes `data/` and `data-dev/` (destructive). |

Single Go test: `go test ./internal/httpapi -run TestHealth -v`. Single web test: `cd web && pnpm vitest run src/session.test.ts`. Format: `make fmt`. Static analysis alone: `make staticcheck`, which runs the tool pinned by the `tool` directive in `go.mod`, and `make complexity`, which is `gocognit -test`: the 15-point budget counts `_test.go` too, so a table's assertions belong in a helper. A reviewer bot's findings arrive as HTML through `gh api` and nothing else: `make review PR=<n>`, and `make review` alone says what it needs.

Nothing is vendored, so the module is read from the module cache. The Makefile exports `GOFLAGS=-mod=readonly`, which makes a missing `go.sum` entry a failure instead of a silent rewrite of `go.mod`; export the same before running `go` commands outside make. Add a dependency with `go get module@version`, not by hand-editing `go.mod`.

While iterating, run the narrow check for what you touched — `go test ./internal/x`, `cd web && pnpm vitest run src/y.test.ts`, `make android`. Run `make check` once before the push, `make workflows` when you touch `.github/workflows`, together with the shipping gate (`make budgets`, `make audit`, `make image-size`) when the change touches the build or a dependency. Do not push with a red gate. When `make check` fails in a package this change never touched, `make check-head` decides whether the commit is red or the tree is.

## Go conventions

- Go 1.27+, stdlib `net/http` with method-pattern `ServeMux`. No router, no ORM, no dependency added without approval. The `go` directive in `go.mod` is the security floor that `make audit` runs on; do not lower it.
- Declare no mutable package-level state. Constructors take their dependencies and return concrete types; accept an interface only at a seam that needs one.
- Type everything: parameters, results, struct fields. No `any` in signatures unless the value is genuinely dynamic.
- Wrap errors with context (`fmt.Errorf("load item: %w", err)`); never swallow one silently. Log at the boundary that owns the failure, with `slog` and structured attributes.
- Every write path is one transaction through `Store.Writer()`; reads use `Store.Reader()`, which is opened `mode=ro` so a handler cannot write by accident.
- Migrations are `internal/store/migrations/NNNN_name.sql`, applied in numeric order inside a transaction, bumping `PRAGMA user_version`; an applied file is never edited. They are embedded, so rebuild after adding one.
- IDs are UUIDv7 text from `internal/ids`; timestamps are RFC3339 UTC; `expires_at` is date-only `YYYY-MM-DD`. Date-only logic follows `FRESHGUARD_TZ`.
- Validation failures are `FieldError{Field, Rule}` rule tokens (`required`, `max`, `min`, `email`, `unique`, `mismatch`, `date`, `exists`, `cycle`, `invalid`, `format`), never prose.
- Tests are table-driven where the cases differ only in input, and use `t.TempDir()` for a data directory. `httptest` covers handlers and the Open Food Facts fake; do not mock the database. The `testClock`/`testEnv` helpers are the pattern.
- Anything that emits a token or a link the API parses back — a cursor, a page link — gets a round-trip property test over a generated collection, not three examples: every link the API hands out decodes, paging visits each row once, and `last` ends at the final row. The Kotlin `WebOriginTest` is the same rule for an origin parser.
- Serve JSON through `httpapi`'s envelope helpers so `{"error":{"code":…}}` and `Content-Type` stay uniform.

## Vue and TypeScript conventions

- Vue 3.5 single-file components with `<script setup lang="ts">`. TypeScript is strict (`noUncheckedIndexedAccess`): no `any`, no `@ts-ignore`, no non-null `!` to silence a real null case.
- pnpm only (`pnpm install`, `pnpm add`, `pnpm run …`); never npm or yarn. The lockfile `web/pnpm-lock.yaml` is committed, and `packageManager` pins the version. `make` targets run `pnpm install --frozen-lockfile` when `web/node_modules` is missing.
- Tailwind 4 utilities in the markup, on the semantic tokens. Every stateful control is a local typed SFC in `web/src/components` wrapping `@ui-sdk/vue` (D13, `docs/adr/0006-component-and-icon-strategy.md`): import parts from their own entry (`@ui-sdk/vue/dialog`), never the package root, and style them from tokens plus `data-slot`/`data-open` state attributes. Plain HTML stays plain where there is no interaction to own. `@ui-sdk/core/layer.css` is the only ui-sdk stylesheet; `@ui-sdk/core/web.css` is banned — its palette is OS-keyed against D31, and its colours would escape the §2 token-pair test.
- ui-sdk: follow the `ui-sdk` skill and read `web/node_modules/@ui-sdk/vue/docs/llms.txt`; build a missing component from `@ui-sdk/core` rather than hand-rolling a `role="menu"`, `"listbox"` or `"dialog"`. `web/src/uiSdk.test.ts` fails on a hand-written composite, a second primitive library, an unpinned layer, the SDK palette or the retired `lucide-vue-next` name. Icons are `@lucide/vue` named imports, the accessible name goes on the button and never on the SVG, and the brand mark stays hand-written. The docs ship with the installed version, so trust them over memory.
- Colour is a token, never a palette utility: `bg-surface`, `text-ink-strong`, `border-line-strong`, `focus:border-accent-focus`, declared in `web/src/style.css`. `web/src/style.test.ts` fails on a raw palette name, a `dark:` variant, or a token the stylesheet does not declare.
- Tailwind scans every file under `web/`, tests included, so a class name spelled out in a test reaches the bundle. `style.css` pins `@source not "./**/*.test.ts"`; a new fixture file needs the same treatment.
- Every user-facing string goes through `vue-i18n` (`en` and `pt-BR`, `pt-BR` typed against the `en` schema). A missing key is a `vue-tsc` failure. The API answers rule tokens, never prose.
- The API lives behind `web/src/api.ts`; screens call one function each and never `fetch` directly.
- A module holds only state a caller cannot own: a monotonic counter, a single-flight promise, a debounce handle. Anything with a lifecycle lives in a closure and is disposed with it — `installTheme` owns the live theme preference, no module-scope variable holds it.
- Tests: Vitest + Vue Test Utils, API module mocked with `vi.mock`. Assert rendered text with `[data-test="…"]` hooks, not CSS classes or snapshots. Colocated `*.test.ts` files are the only ones Vitest picks up.

## Kotlin conventions (mobile/android)

- The app is a **capability host**, not a second frontend: setup asks for a server address, proves it with `GET /api/health`, then loads that server's own origin in a `WebView`. Never bundle web assets, never add a native screen for something the SPA already draws. `docs/android.md` is the contract.
- One module, AndroidX only. No new runtime dependency without the same approval a Go package needs: the platform's `org.json` and `HttpURLConnection` cover JSON and HTTP, and `androidx.webkit` is what the bridge needs.
- The bridge is one origin and the main frame only. `window.freshguardShell` is frozen at document start, `capabilities` names what exists, and every call answers — an unknown method gets an error token rather than a promise that never settles. When the WebView is too old or the page is on another origin, the object is **absent** and the app is the plain web app.
- Nothing parses JSON by hand twice: the bridge envelope, the update manifest and the reminder schedule each have one parser with its own tests. The wire fixtures are written by `web/src/shell.test.ts` and asserted by the Kotlin test, so neither side invents its own envelope.
- Pure logic is `android.webkit`-free and unit-tested on the JVM; the platform glue that cannot be tested is thin and named after what it touches (`HttpProbeTransport`, `ApkInstaller`, `AndroidSignerIdentity`).
- A permission is declared before it is used: `AndroidManifestTest` fails when the code names a `Manifest.permission` the manifest lacks, or calls an API whose permission cannot be named in the call (`canRequestPackageInstalls`, `registerDefaultNetworkCallback`). A missing declaration compiles, lints and tests green and then answers `false` at runtime.
- A URL or origin parser gets a round-trip property test, not three examples (`WebOriginTest`): for every shape, the result must parse as a `URI` whose scheme, host and port are the ones asked for. Example-based tests pin the shapes someone thought of; the shape space is what ships.
- Anything stored is the server origin and the last reminder schedule. **No credential, ever**: the session cookie is the login and lives in the WebView's own cookie jar, flushed in `onPause`.
- Signing is CI-only. `make android-release` reads `FRESHGUARD_KEYSTORE`, `FRESHGUARD_KEYSTORE_PASSWORD`, `FRESHGUARD_KEY_ALIAS`, `FRESHGUARD_KEY_PASSWORD`, `FRESHGUARD_VERSION_NAME` and `FRESHGUARD_VERSION_CODE`; without them the release variant is unsigned, and nothing publishes an unsigned or debug-signed APK.
- Strings live in `res/values/strings.xml` and `res/values-pt-rBR/strings.xml`; both locales ship, and a new string belongs in both in the same commit.

## Git

Conventional commits, scoped by area when it helps (`feat(auth): …`); the types that are allowed are the ones `.github/workflows/pr-title.yml` gates, and a dependency bump is one of them, `deps:`, because release-please only renders its dependency section for that literal type — which is why Dependabot no longer writes `chore(deps)`. Keep commits small and green; prefer a new commit over amending a published one.

Work each ticket on `feat/<issue>-<slug>` from `master`; commit there, push, and open the PR. `master` takes merged PRs only. Never commit `.env`, `data/`, `bin/` or a built `internal/web/dist`.

One exception, decided in [`docs/adr/0008`](docs/adr/0008-delivery-and-verification.md): the SPA redesign ships as one move, on the long-lived `feat/604-redesign` branch. Its slices are separate pull requests **into that branch**, each named for its ticket and each keeping the gates green; the branch merges to `master` in one pull request, and the ordinary per-ticket branches resume after it. Everything else here still applies on the branch — small green commits, Conventional Commits, no push with a red gate.

A reviewer bot reads every pull request, and its findings are reachable only through `gh api`, wrapped in HTML: `make review PR=<n>` prints them one line each, and answers with what it needs when `PR` is absent.

release-please owns the version, `CHANGELOG.md` and the tag. Do not run `git tag`, do not hand-edit the changelog, and do not add a second release path: a release is a merge of the bot's `chore(release): X.Y.Z` pull request. `docs/releases.md` is the release contract, and the place a renewed `RELEASE_PLEASE_TOKEN`'s expiry date goes.

## Definition of done

1. The behaviour has a test that fails without the change, and `make check` is green.
2. New or changed endpoints, screens or schema appear in `docs/api.md` or `docs/schema.md`, a new screen also in `README.md`'s table, and a user-visible behaviour that differs from the panel this replaced in `docs/REWRITE.md`'s deviations.
3. Nothing from the freeze list in `docs/REWRITE.md` slipped in.
4. Touching the build or runtime dependencies means `make size`, `make rss` and `make cold` still pass.
5. A new or changed screen clears `docs/ux-criteria.md`: the axe sweep, the token-pair contrast test and the motion sweep are green, and the screen is walked in the task scenario it belongs to.

## Agent skills

### Issue tracker

Issues live as GitHub issues in `marcelorodrigo/freshguard`, driven by the `gh` CLI, with blocking edges as native issue dependencies. See `docs/agents/issue-tracker.md`.

### Triage labels

The five canonical triage labels (`needs-triage`, `needs-info`, `ready-for-agent`, `ready-for-human`, `wontfix`). See `docs/agents/triage-labels.md`.

### Domain docs

Single-context: one `GLOSSARY.md` and `docs/adr/` at the repo root. They are created lazily when terms or decisions are actually resolved; if they are absent, proceed without flagging it. See `docs/agents/domain.md`.

### Go skill pack

`.agents/skills/golang-*` is the `samber/cc-skills-golang` pack, pinned by `skills-lock.json`. Refresh it with `npx skills add https://github.com/samber/cc-skills-golang --all` in its own commit. Per-agent copies/symlinks (`/.claude/`, `/agent/`) are gitignored and regenerated; edit the committed pack, not those. The pack is reference material: this file still decides.
