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

The health probe is the binary itself, `freshguard healthcheck`, which exits 0 when `GET /api/health` answers. Nothing needs curl inside the image.

### Behind a reverse proxy

The container speaks plain HTTP on `:8080`; TLS terminates in front of it. Whatever the public host is, tell the app, because the CLI prints links with it:

```env
FRESHGUARD_BASE_URL=https://freshguard.example.com
```

Forward `Host` and `X-Forwarded-*` as usual. The `fg_session` cookie is `HttpOnly` and `SameSite=Lax`; `Secure` is set only when the request itself arrived over TLS, because the same binary may also be reached over plain HTTP on the LAN. Terminate TLS at the proxy and keep the plain listener on a trusted network.

### Coolify and other PaaS

Any platform that can run a single container with a persistent volume works. Per application: image `marcelorodrigo/freshguard`, port `8080`, one volume mounted at `/data`, and the environment variables below. Nothing else — no build step on the platform, no database add-on, no scheduler.

## The volume

One directory, `/data`, holding one file, `freshguard.db`. Accounts, sessions, items, batches, locations and tags are all rows in that SQLite database; the server writes nothing else to disk. `freshguard.db-wal` and `freshguard.db-shm` appear beside it while the server runs and are transient.

`docker-compose.yml` already mounts the named volume `freshguard-data` there. A plain `docker run` has to say so explicitly, because the image declares `VOLUME ["/data"]`: without `-v`, Docker silently attaches an *anonymous* volume, and the next container gets a new one instead of your data.

```sh
docker run -d --name freshguard -p 8080:8080 \
  -v freshguard-data:/data \
  marcelorodrigo/freshguard:latest
```

Keep `FRESHGUARD_DATA_DIR` at `/data`. It is the path *inside* the container, and pointing it at a directory the volume does not cover — the binary's own default is `./data` — puts the database in the container's writable layer, which the next `up -d` discards.

Prefer the named volume. Docker creates it owned by `65532:65532`, the non-root user the server runs as, so the first start needs no `chown`. A host directory bind-mounted instead keeps the ownership it already has:

```sh
sudo mkdir -p /srv/freshguard && sudo chown 65532:65532 /srv/freshguard
docker run -d --name freshguard -p 8080:8080 -v /srv/freshguard:/data \
  marcelorodrigo/freshguard:latest
```

Without that `chown` the server starts as 65532, cannot create the database, and exits with a permission error naming `/data/freshguard.db`.

`docker compose down -v` deletes the volume and with it everything; plain `docker compose down` keeps it, and the next `up -d` finds the same database.

### Checking it

The image has no shell, so there is no `exec` into `/data`. From the host:

```sh
docker compose config --volumes          # freshguard-data
docker volume inspect freshguard-data    # Mountpoint, Driver, created-at
docker compose cp freshguard:/data/freshguard.db - | wc -c
```

The last one reads the database out of the running container: a non-zero byte count means the volume is mounted and the server has written to it.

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
| `FRESHGUARD_DATA_DIR` | `/data` in the image, `./data` in the binary | Directory holding `freshguard.db`. Leave it at `/data` so it stays inside the volume. |
| `FRESHGUARD_BASE_URL` | unset | Absolute origin used in the collection page links, in the `Location` of a `201` and in the reset links the CLI prints. Set it in production: behind a reverse proxy it is the only thing an absolute link can be built from, because `X-Forwarded-*` is never read. |
| `FRESHGUARD_LOG_LEVEL` | `info` | `debug`, `info`, `warn` or `error`. |
| `FRESHGUARD_SESSION_TTL` | `720h` | Sliding session lifetime. |
| `FRESHGUARD_TZ` | `UTC` | Zone for date-only logic and log timestamps. |
| `FRESHGUARD_OFF_BASE_URL` | `https://world.openfoodfacts.org` | Open Food Facts endpoint used by the barcode lookup. Point it at a mirror, or at a fake in tests. |

A typo in a value fails the start-up with the variable named, rather than surfacing at request time.

### Time zone

`FRESHGUARD_TZ` takes an IANA zone name — `UTC`, `America/Sao_Paulo`, `Europe/Lisbon` — never an offset (`-03:00`) and never an abbreviation (`BRT`). Unset, it is `UTC`; the container, the binary and `docker-compose.yml` agree on that. The zone database is compiled into the binary, so the distroless image needs no OS package.

Set it to the household's zone. "Today" is this zone's date, and it decides whether a batch reads as *expires today* or as *expired*, so a server left on `UTC` for a household in another zone turns the day over at the wrong hour. The SPA and the Android reminder digest compute the same boundary from the **device's** zone, which means a server configured for a different zone can disagree with the phone at the day boundary. The resolved zone, and whether it was defaulted or configured, is printed once at start-up (`tz=… source=env|default`) — the quickest way to confirm a deployment. `docker-compose.yml` always passes the variable, so a compose deployment logs `source=env` even when the value is that fallback `UTC`.

## Backup

One file. Stop the server, copy the database, start it again:

```sh
docker compose stop freshguard
docker compose cp freshguard:/data/freshguard.db ./freshguard-$(date +%F).db
docker compose start freshguard
```

Stopping is the checkpoint. FreshGuard checkpoints and truncates the write-ahead log when it shuts down cleanly, so a stopped volume holds exactly one `freshguard.db` — the whole state. A copy taken while the server runs can miss whatever is still in `freshguard.db-wal`, and `freshguard.db-shm` is scratch space that must never be copied without the database.

If the process was killed rather than stopped, start it once and stop it again before copying; that folds the log in.

The volume is an unencrypted copy of the household's data and of the password hashes; treat a backup file like the server it came from.

### Restore

The inverse, with two steps the copy does not cover. The file lands in the volume owned by the host file's owner, not by `65532`, so the server can read the database but cannot write to it; and a `-wal` left behind by a killed container must go rather than be replayed over the fresh database:

```sh
docker compose stop freshguard
docker compose cp ./freshguard-2026-01-01.db freshguard:/data/freshguard.db
docker run --rm -v freshguard-data:/data alpine:3 sh -c \
  'rm -f /data/freshguard.db-wal /data/freshguard.db-shm && chown 65532:65532 /data/freshguard.db'
docker compose start freshguard
```

The one-off `alpine:3` exists only for the `rm` and `chown`: the FreshGuard image has no shell, and the named volume is the same `freshguard-data` compose uses.

## Upgrade

1. Back up as above.
2. Pull the new image and recreate the container: `FRESHGUARD_IMAGE=marcelorodrigo/freshguard:<tag> docker compose up -d`. `<tag>` is a released version such as `v0.0.1`. `latest` is mutable — a published release moves it, and so does a `master` build that touches the image — so anything you want to pin belongs on the version tag; `docs/releases.md` says what each one holds.
3. Watch the logs. Migrations are embedded in the binary and applied in one transaction on start, bumping `PRAGMA user_version`; the first line after `listening` reports whether the schema changed.

Downgrading an image that has already migrated the database is not supported: the schema moves forward only, so restoring the backup is the way back. A release that ran **no migration** needs none of that — repin the previous tag instead: `FRESHGUARD_IMAGE=marcelorodrigo/freshguard:<previous> docker compose up -d`, and the older binary reads the database the newer one wrote. The redesign release is that case, because it changes no schema.

## Verifying a build

```sh
docker compose exec freshguard /freshguard version    # v0.0.1 on a release image, the short SHA on a branch build
curl -fsS localhost:8080/api/health               # {"status":"ok",…}
```

The same three numbers the project budgets — image ≤ 30 MB, RSS ≤ 50 MB, first response ≤ 200 ms — are enforced by `make image-size`, `make rss` and `make cold`, and by CI on every pull request.
