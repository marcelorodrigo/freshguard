# 🥗 FreshGuard

> **Keep Your Inventory Fresh**

FreshGuard is a household inventory app for one household, several accounts, and the food in the fridge, freezer and pantry. It tracks items in batches with expiry dates, sorts them into locations and tags, and shows what is about to go off before it does.

It is one static Go binary serving a JSON API and an embedded Vue SPA, backed by one SQLite file. No database server, no cache, no queue worker, no second process.

- **One container, one volume.** Backup is copying one file.
- **Batches, not quantities.** An item's quantity is the sum of its batches, so "four apples bought Tuesday, two bought Friday" is a thing you can see.
- **Locations are a tree.** Fridge → top shelf. A location holding stock cannot be deleted; child locations are re-parented.
- **Barcode lookup.** Scan or paste an EAN and Open Food Facts pre-fills the item.
- **Two languages.** English and Português do Brasil, server-side locale-free: the API answers rule tokens, the UI translates them.

## Quick start

```sh
docker compose up -d
```

Then open <http://localhost:8080>. The first launch asks for the administrator account; after that, setup is closed and administrators create the rest of the household under **Members**.

Data lives in the named volume `freshguard-data`, mounted at `/data` as the non-root user, so `docker compose down` and `up` keep it. `docker compose down -v` deletes it. The volume, a plain `docker run`, and bind mounts are covered in [docs/DEPLOYMENT.md](docs/DEPLOYMENT.md#the-volume).

To run the published image instead of a local build:

```sh
FRESHGUARD_IMAGE=marcelorodrigo/freshguard:latest docker compose up -d
```

Nothing needs to be installed on the host: the image contains the binary and nothing else.

### What it does

| Screen | What you do there |
| --- | --- |
| Today | The signed-in home dashboard: urgency tiles count and filter Expired, Today and Next 7 days, and each location's batches sit in one panel with long names wrapping freely, each batch confirming Consume 1 in its row; an empty day reads "Nothing needs attention, everything is fresh!". |
| Items | Search, filter by location and tags, create, edit, delete. |
| Item form | Identity and the first batch on one page with one Save; batch list on edit; barcode prefill from Open Food Facts. |
| Locations | One row per location with its path, stock and reminder window; a location that still holds stock explains why it cannot go, and links to its batches. |
| Locations form | Create or edit a location on its own page: name, description, reminder window and a searchable parent, with the cycle rule enforced. |
| Quick Consume | Tiered search that consumes a batch in one step. |
| Members | Administrators create accounts, set a role and a temporary password; a member's deletion is refused for yourself and the last administrator. |
| Member form | Create or edit a member on its own page with one Save, a role Select and a temporary password. |
| Profile | One page with one Save: your details and an optional password change behind one disclosure, Language and Appearance applying on press because they live on this device, and sign out in its own section; the header carries the same theme switch. |

## Configuration

Every variable is optional. The ones worth setting in production:

| Variable | Default | Purpose |
| --- | --- | --- |
| `FRESHGUARD_BASE_URL` | unset | Public origin, used in the API's page links and `201` `Location`s and in links the CLI prints. Required behind a reverse proxy. |
| `FRESHGUARD_TZ` | `UTC` | Zone for date-only logic. Set it: expiry is a calendar question. |
| `FRESHGUARD_DATA_DIR` | `/data` in the image | Where `freshguard.db` lives. |
| `FRESHGUARD_LOG_LEVEL` | `info` | `debug`, `info`, `warn`, `error`. |

The whole list, plus reverse-proxy notes, is in [docs/DEPLOYMENT.md](docs/DEPLOYMENT.md#configuration).

## Backup and upgrade

```sh
docker compose stop freshguard
docker compose cp freshguard:/data/freshguard.db ./freshguard-$(date +%F).db
docker compose start freshguard
```

Stopping is what makes the copy complete: the server checkpoints and truncates the write-ahead log on shutdown, so a stopped volume holds exactly one file. Upgrade with `docker compose pull && docker compose up -d`; migrations are embedded in the binary and applied in one transaction on start. [docs/DEPLOYMENT.md](docs/DEPLOYMENT.md#backup) has the details, including the restore recipe and the `chown` it needs.

## Command line

The binary is also the admin tool. Inside the container:

```sh
docker compose exec freshguard /freshguard version                    # build version
docker compose exec freshguard /freshguard healthcheck                # probe the listener
docker compose exec freshguard /freshguard user password <email>      # single-use reset link
docker compose exec freshguard /freshguard user create --name --email [--admin]
```

There is no SMTP anywhere in the system: password recovery is a link printed to stdout, or an administrator setting a temporary password.

## Development

Requirements: [Go](https://go.dev/dl/) 1.27+, [Node](https://nodejs.org/) 26+, [pnpm](https://pnpm.io/) 12+. Docker is packaging only.

```sh
make dev     # Go server on :8080, Vite on :5174 with /api proxied
make check   # gofmt, vet, staticcheck, cognitive complexity, vue-tsc, ESLint, Go and Vitest suites
make budgets # binary size, RSS and cold start against the budgets in docs/REWRITE.md
make audit   # govulncheck and pnpm audit; an advisory fails the build
make image   # distroless image, tagged freshguard:$(git describe)
```

`make server` builds `bin/freshguard` with the SPA embedded. Tests are `go test ./...` and `pnpm vitest run`; the conventions are in [AGENTS.md](AGENTS.md).

### Layout

```
cmd/freshguard/    flags, subcommands, signals, shutdown, version
internal/config/   environment to Config
internal/store/    SQLite open, embedded migrations, reader/writer pools
internal/auth/     users, argon2id, sessions
internal/inventory/ items, batches, locations, tags
internal/barcode/  Open Food Facts client
internal/httpapi/  routes, middleware, RFC 9457 problems, SPA serving
internal/web/      go:embed all:dist
web/               Vue 3.5 + Vite + Tailwind 4 SPA
```

### Documentation

| Document | Covers |
| --- | --- |
| [docs/REWRITE.md](docs/REWRITE.md) | The contract: scope, freeze list, known deviations, decision log, budgets. |
| [docs/architecture.md](docs/architecture.md) | Packages, request flow, SQLite concurrency, auth, the dev loop. |
| [docs/schema.md](docs/schema.md) | DDL, invariants, the queries that replace stored columns. |
| [docs/api.md](docs/api.md) | The v1 REST surface and every problem it can answer. |
| [docs/openapi.yaml](docs/openapi.yaml) | The same surface as an OpenAPI 3.1 document, which `make check` holds to the mux. |
| [docs/ux-criteria.md](docs/ux-criteria.md) | The bar every screen clears: WCAG 2.2 AA, contrast thresholds, widths, keyboard, states, the device matrix. |
| [GLOSSARY.md](GLOSSARY.md) | The domain vocabulary: Item, Batch, Quantity, Location, Expiry, Consume, Tag, tiered search, Quick Consume. |
| [docs/DEPLOYMENT.md](docs/DEPLOYMENT.md) | Install, first run, backup, upgrade, configuration. |
| [docs/releases.md](docs/releases.md) | What bumps the version, how a release is cut, what the tag stamps. |
| [docs/android.md](docs/android.md) | The Android capability host: the bridge contract, the probe, updates, permissions. |

## License

AGPL-3.0. Self-hosted software with a network clause: if you run a modified FreshGuard as a service, publish the modification.
