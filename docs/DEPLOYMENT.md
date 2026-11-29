---
title: Deployment
summary: "Install FreshGuard from the container image, complete the first run, back up the database file, upgrade, and configure it with environment variables."
audience: operator
section: Rewrite
specs: []
screens: []
order: 70
---

# Deployment

One container, one volume, one SQLite file. There is no database service, no cache, no worker and no shell inside the image: the container is the Go binary on a distroless base, running as a non-root user.

## Install

```sh
docker compose up -d
```

`docker-compose.yml` in the repository root builds from the checkout and mounts the named volume `freshguard-data` at `/data`. A deployment that pulls the published image instead sets the image once:

```sh
FRESHGUARD_IMAGE=marcelorodrigo/freshguard:latest docker compose up -d
```

The health probe is the binary itself, `freshguard healthcheck`, which exits 0 when `GET /api/v1/health` answers. Nothing needs curl inside the image.

### Behind a reverse proxy

The container speaks plain HTTP on `:8080`; TLS terminates in front of it. Whatever the public host is, tell the app, because the CLI prints links with it:

```env
FRESHGUARD_BASE_URL=https://freshguard.example.com
```

Forward `Host` and `X-Forwarded-*` as usual. The `fg_session` cookie is `HttpOnly` and `SameSite=Lax`; `Secure` is set only when the request itself arrived over TLS, because the same binary may also be reached over plain HTTP on the LAN. Terminate TLS at the proxy and keep the plain listener on a trusted network.

### Coolify and other PaaS

Any platform that can run a single container with a persistent volume works. Per application: image `marcelorodrigo/freshguard`, port `8080`, one volume mounted at `/data`, and the environment variables below. Nothing else — no build step on the platform, no database add-on, no scheduler.

## First run

The server treats an empty `/data` directory as a fresh install. Open the site: while there are zero accounts, `/setup` asks for the first administrator. Afterwards setup is closed for good, and administrators create the rest of the household under **Members**.

If the setup page is not reachable — a headless install, a locked-out admin — the binary has the same powers on the command line:

```sh
docker compose exec freshguard /freshguard user create --name "Marcelo" --email "marcelo@example.com" --admin
docker compose exec freshguard /freshguard user password marcelo@example.com
```

`user create` reads the password from stdin. `user password` prints a single-use reset link, built from `FRESHGUARD_BASE_URL`; there is no SMTP anywhere in the system, by design.

## Configuration

Every setting is optional; an unset variable falls back to the default and an empty volume starts a working server.

| Variable | Default | Purpose |
| --- | --- | --- |
| `FRESHGUARD_ADDR` | `:8080` | Listen address inside the container. |
| `FRESHGUARD_DATA_DIR` | `/data` in the image, `./data` in the binary | Directory holding `freshguard.db`. |
| `FRESHGUARD_BASE_URL` | unset | Absolute URL used in links printed by the CLI. Set it in production. |
| `FRESHGUARD_LOG_LEVEL` | `info` | `debug`, `info`, `warn` or `error`. |
| `FRESHGUARD_SESSION_TTL` | `720h` | Sliding session lifetime. |
| `FRESHGUARD_TZ` | the host zone | Zone for date-only logic and log timestamps. Set it: date boundaries are the difference between "expires today" and "expired". |
| `FRESHGUARD_OFF_BASE_URL` | `https://world.openfoodfacts.org` | Open Food Facts endpoint used by the barcode lookup. Point it at a mirror, or at a fake in tests. |

A typo in a value fails the start-up with the variable named, rather than surfacing at request time.

## Backup

One file. Stop the server, copy the database, start it again:

```sh
docker compose stop freshguard
docker compose cp freshguard:/data/freshguard.db ./freshguard-$(date +%F).db
docker compose start freshguard
```

Stopping is the checkpoint. FreshGuard checkpoints and truncates the write-ahead log when it shuts down cleanly, so a stopped volume holds exactly one `freshguard.db` — the whole state. A copy taken while the server runs can miss whatever is still in `freshguard.db-wal`, and `freshguard.db-shm` is scratch space that must never be copied without the database.

If the process was killed rather than stopped, start it once and stop it again before copying; that folds the log in.

Restore is the inverse: stop the container, replace `/data/freshguard.db` with the copy, start it.

## Upgrade

1. Back up as above.
2. Pull the new image and recreate the container: `FRESHGUARD_IMAGE=marcelorodrigo/freshguard:<tag> docker compose up -d`.
3. Watch the logs. Migrations are embedded in the binary and applied in one transaction on start, bumping `PRAGMA user_version`; the first line after `listening` reports whether the schema changed.

Downgrading an image that has already migrated the database is not supported: the schema moves forward only. Restore the backup to go back.

## Verifying a build

```sh
docker compose exec freshguard /freshguard version    # the injected git describe
curl -fsS localhost:8080/api/v1/health               # {"status":"ok",…}
```

The same three numbers the project budgets — image ≤ 30 MB, RSS ≤ 50 MB, first response ≤ 200 ms — are enforced by `make image-size`, `make rss` and `make cold`, and by CI on every pull request.
