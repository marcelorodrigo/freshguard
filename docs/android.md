---
title: Android client
summary: "The shell that hosts your own server: why it loads the server's origin, the capability-bridge contract, the probe outcomes, the update flow, the permissions and the release train."
audience: developer
section: Reference
specs: []
screens: []
order: 55
---

# Android client

The Android app is a **capability host**, not a second frontend. It asks for a server address once, proves that address is a FreshGuard server, and then gets out of the way while the server's own SPA runs inside a `WebView`. Kotlin grows only where a browser cannot go: the bridge, notifications, the updater and the release plumbing. There are no native screens to keep in step with the Vue app, and there never will be: the interface stays in the frontend.

The tree is `mobile/android`, one Gradle module, `minSdk` 26, `targetSdk` 37.

## Why the server's own origin

The shell loads `<your-server>/` — the same URL the household types into a browser. It never bundles web assets, wraps the SPA in a framework or uses a Trusted Web Activity.

That is not a preference, it is what authentication allows. The API authenticates with a `SameSite=Lax` cookie plus an origin/`Sec-Fetch-Site` check on every non-GET (`internal/httpapi/auth.go`). A page on any other top-level origin — a wrapped bundle, a TWA, an app-served copy of `index.html` — sends a non-matching `Origin`, and every write comes back `403 bad_origin`. A TWA would additionally need an `assetlinks.json` on *each user's own* domain. Loading the server's own origin needs no server change at all, and it keeps the cookie, the origin check and the SPA's own session handling exactly as a browser exercises them.

## The capability bridge

The SPA asks the device for things a browser cannot do through one contract, versioned as `bridge: 1`.

**Where it exists.** The bridge is installed per WebView on the saved server origin only, plus nothing else. A login-wall hop, an SSO redirect or a link to another site lands on a page with no bridge, which is precisely how that page looks in a browser.

**What the page sees.** The shell injects a document-start script that freezes `window.freshguardShell`:

```js
{ bridge: 1, app: "1.2.3", platform: "android", capabilities: ["notifications"], call }
```

`window.freshguardShell` is defined non-writable and non-configurable, so a page script cannot replace it, and `capabilities` is frozen too. `call(method, args)` returns a promise.

**The envelope.** Inbound `{id, method, args}`; outbound `{id, result}` on success or `{id, error}` on failure. `id` is a string the page generates. A fire-and-forget call carries no `id` and is never answered; a call *with* an `id` is always answered, because a promise that never settles is a hang the page cannot see. Every refusal is a rule token — `unknown_method`, `invalid_message`, `failed` — never prose: the SPA localizes. (A capability drops unreadable rows from its arguments rather than refusing the whole call, so there is no `invalid_args`: a phone that refuses to remind at all is worse than one that reminds about six of seven batches.)

**The rules on every message.** Main frame only, normalised origin equality (`scheme://host:port`, default port spelled out), then the method must exist and its arguments must validate. The platform listener filters by origin as a convenience; the bridge re-checks both, and that re-check is what the tests exercise.

**Degradation.** If the WebView does not support `WEB_MESSAGE_LISTENER` or `DOCUMENT_START_SCRIPT`, nothing is installed. If the page is on another origin, nothing is installed. Either way the object is simply absent, `web/src/shell.ts` answers "no shell", and the app behaves exactly as it does today: a plain web app.

**Who owns the wire format.** Neither side invents one. `web/src/shell.test.ts` writes the fixtures — the shell object and a table of message/reply pairs — into `mobile/android/app/src/test/resources/shell/bridge.json` when run with `UPDATE_SHELL_FIXTURES=1`, and `ShellBridgeTest` asserts the Kotlin bridge answers exactly those replies. Regenerate them with:

```sh
cd web && UPDATE_SHELL_FIXTURES=1 pnpm vitest run src/shell.test.ts
```

**No new runtime dependency.** AndroidX only, `:app` stays a single module. The app ships no JSON library (the platform's `org.json` is enough for the manifest and the schedule) and no HTTP client (`HttpURLConnection` is enough for a probe and a download).

### Capabilities in v1

| Capability | Method | Args | Answers |
| --- | --- | --- | --- |
| `notifications` | `scheduleNotifications` | `{days:[{date,entries:[{item,location,quantity}]}]}` | `"granted"` or `"denied"` |

`scheduleNotifications` replaces the whole schedule; it never merges and never diffs, so a batch that was eaten yesterday stops being reminded today. Read more under [expiry reminders](#expiry-reminders).

## Onboarding: prove the server, then load it

Setup asks for one address, parses it (`ServerAddress`), and then probes `GET <origin>/api/v1/health` — 10 s connect, 10 s read, redirects not followed, the WebView's cookies attached so an already-signed-in session passes a wall it has already paid for.

The probe runs on **every launch**, including when an address is already stored: the setup screen appears with the address filled in, says "Checking the server…", and either hands over to the SPA or shows the outcome below. That is one local request, and it is what keeps a moved server, an expired certificate or a stranger on the same LAN address from loading a page nobody can interpret.

A plain-`http` address is only inferred for loopback, private ranges, `.local`/`.localhost`/`.lan`-style hosts and single labels; anything else defaults to `https`. Because cleartext on a LAN is a real trade, the shell asks the user to confirm it explicitly before probing.

| Outcome | Rule | What the user gets |
| --- | --- | --- |
| `OK` | 200, `status: "ok"`, a non-blank `version` | the address is saved and the SPA loads; `setup_required` decides between the SPA's setup and login screens |
| `NO_NETWORK` | DNS, connect, refuse or timeout anywhere in the cause chain | the message, a retry, and an automatic retry when a network appears |
| `UNTRUSTED` | TLS handshake or certificate failure, anywhere in the cause chain | "certificate not trusted" — never bypassed |
| `NOT_FRESHGUARD` | a body that is not the health envelope, a redirect off this origin (a captive portal, a stranger's site), a JSON 401/403, or any other status | "this is not a FreshGuard server" |
| `LOGIN_WALL` | a redirect to another path on the same origin, or a 401/403 with an HTML body | "Sign in here" opens the WebView on that origin; the probe then runs again — with the cookie the wall just set — as the page finishes loading |

A redirect that still lands on a health path is followed **once**, because an http→https upgrade or a reverse proxy rewriting the prefix is the same household server. Anything else that redirects is classified, never chased.

**No credential is stored.** Kotlin saves the base URL — the origin plus any base path — and nothing else; the session cookie is the login. It survives process death because `CookieManager.flush()` runs in `onPause`, and it slides for 30 days like any browser session. "Change server" clears cookies, web storage, cache, form data and history *before* returning to setup, so a moved box does not keep a stale session.

## Colour scheme

The native half follows the device: the app theme is `Theme.AppCompat.DayNight.NoActionBar`, so the setup screen, the dialogs and the frame around the page agree with it. `uiMode` stays in `MainActivity`'s `configChanges` on purpose — recreating the activity would reload the WebView and lose the screen the user was on, which is a worse trade than a live re-theme of a screen seen once. The window background and the WebView's own background are both taken from the theme's `colorBackground`, at creation and again in `onConfigurationChanged`, so the frame behind the page is never a white rectangle on a dark device and never a stale colour after a flip.

The web content owns its own answer: `web/src/theme.ts` applies a `system` | `light` | `dark` preference stored under `freshguard.theme`, and the inline script in `web/index.html` puts the class on the root element before the first paint. On `system` the two halves agree by construction; on an explicit `light` or `dark` the page is the one that overrides, and that is deliberate — the preference is a per-browser choice, and the shell has no screen to offer it. Algorithmic darkening through the AndroidX WebKit dependency is not enabled: it only applies to pages that do not declare dark support, and this one does.

There is no CI check for the native colours. `make android` runs lint, the JVM tests and a debug build; a colour is judged by hand, on a device, in both schemes.

## Expiry reminders

The phone computes nothing about inventory and the server schedules nothing. One read-only endpoint and one local alarm replace a cron, a delivery channel and a second process.

1. The SPA reads `GET /api/v1/reminders` — up to 50 batches inside **their own location's** `expiration_notify_days` window.
2. It groups those rows into one digest per day, for the next seven days, dropping days with nothing in them.
3. It hands the whole schedule over with `scheduleNotifications`, on every load and on resume while the session is live.
4. Android schedules one `PendingIntent` per day, at 09:00 local, with a `Uri` identity (`freshguard://reminder/YYYY-MM-DD`), using `setAndAllowWhileIdle`.
5. Tapping the digest opens the app at `items?sort=earliest_expiration&dir=asc`, a route the SPA already has.

The alarms are **inexact on purpose**: delivery can be up to an hour late, and in exchange the app asks for no `SCHEDULE_EXACT_ALARM` permission and sends nobody through a settings screen. A digest about expiring food does not need second precision.

`POST_NOTIFICATIONS` is requested lazily — inside the first non-empty schedule, only on API 33+ — and the answer goes back to the caller, so the SPA shows "notifications are off for this app" instead of quietly doing nothing. A schedule with nothing in it asks for nothing.

The schedule is stored as JSON and the alarms are rebuilt from it on `BOOT_COMPLETED`, on `MY_PACKAGE_REPLACED`, and on every resume (which is how a permission change, which cannot be observed directly, is picked up). Nothing survives a reboot otherwise.

**Not built, and not going to be:** `internal/jobs`, `internal/notify`, `locations.last_reminder_sent_at`, push infrastructure and API tokens. The price of this design is that the horizon is only as fresh as the last app open. For a household expiry list that is the right amount of correctness.

## Self-update

The app updates itself from its own release page, without a store.

`GET .../releases/download/android-latest/latest.json` — a **fixed tag on a rolling pointer release**, because `releases/latest` resolves to the newest release of *any* train and a server release would shadow the Android one. The manifest is:

```json
{"version":"0.1.0","versionCode":100,
 "url":"https://github.com/marcelorodrigo/freshguard/releases/download/android-v0.1.0/freshguard-0.1.0.apk",
 "sha256":"…","size":3066975,"minSdk":26,"notesUrl":"…","publishedAt":"2026-02-01T10:00:00Z"}
```

`url` is tag-pinned and immutable, so a stale manifest can be old but is never wrong. The fetch sends `Cache-Control: no-cache` and a per-minute query key: no API call, no token, no rate limit.

`REQUEST_INSTALL_PACKAGES` is declared because `canRequestPackageInstalls()` answers false without it, and the app never appears in the per-app unknown-sources list — the updater could verify a perfect APK and still have nowhere to send it. The declaration grants nothing: the user still allows installs from this app once.

**What happens, in order.** The check runs non-blocking after the SPA loads (and from a manual "Check for updates" on the setup screen). An update is offered only when the manifest's `versionCode` is greater than the installed one; a `minSdk` above the device says "this update needs a newer Android" instead of failing a download. The download goes to app-private storage with progress, and the file is **deleted** unless all three proofs pass, in this order:

1. sha256 against the manifest;
2. zip integrity — the `PK` magic bytes plus the archive actually opening, which is what catches a truncated download;
3. **signer identity** — the archive's signing certificate equals the installed app's.

A lost or changed key means no installed copy can ever update, so a foreign signer is a hard stop, never a warning the user may dismiss.

**What is impossible, said plainly.** Unattended installation is not available to a normal app: that needs device owner, system, root, or being the installer of record while holding `UPDATE_PACKAGES_WITHOUT_USER_ACTION`, plus unknown-sources already granted. So the app detects silently, downloads silently and verifies thoroughly, and then it is one tap plus the system dialog — `ACTION_INSTALL_PACKAGE` with a `FileProvider` content URI, `FLAG_GRANT_READ_URI_PERMISSION` and `EXTRA_NOT_UNKNOWN_SOURCE`. `canRequestPackageInstalls()` is checked *before* an install is attempted, so the grant prompt never appears mid-install and reads as a failure.

The banner is dismissable and sits above the WebView; it never blocks the list. Its states: available → downloading (percent) → ready → installing ("the app will close") → failed (retry), plus "What's new" opening the release notes.

## Permissions

| Permission | Why | When it is asked |
| --- | --- | --- |
| `INTERNET` | every request the SPA makes | install time |
| `ACCESS_NETWORK_STATE` | the probe's automatic retry when a network appears | install time |
| `RECEIVE_BOOT_COMPLETED` | re-arming the expiry alarms after a reboot | install time |
| `POST_NOTIFICATIONS` | the daily digest | lazily, inside the first non-empty schedule, API 33+ |
| `ACCESS_LOCAL_NETWORK` | reaching a household server on the LAN | on setup, before the first page load, API 37+ |
| `REQUEST_INSTALL_PACKAGES` | being allowed to hand an update to the installer at all | install time; without it `canRequestPackageInstalls()` is false forever and the app never appears in the unknown-sources list |
| `CAMERA` | the SPA's barcode scanner via `getUserMedia` | when the page asks, never at launch |

No `SCHEDULE_EXACT_ALARM`, no background location, no contacts, no storage.

### The `targetSdk` 37 caveat

From API 37, local-network traffic is blocked by default. The failure mode is invisible: the WebView inherits the host app's permission state, there is no dialog the WebView can raise, and the page simply fails to load — a blank screen with no explanation.

Whether a destination is "local" is decided by the **resolved address**, not the spelling of the host: a public hostname that resolves into the LAN needs the grant exactly as much as `192.168.1.10` does, so the check runs off the main thread and falls back to the resolver whenever the host is neither an IP literal nor a LAN suffix.

So `ACCESS_LOCAL_NETWORK` (NEARBY_DEVICES group, an ordinary runtime grant) is asked for **before anything touches the network** — before the probe, not only before the first `loadUrl`, because the probe is LAN traffic too — with copy that explains why a server address wants "Nearby devices". It is asked for on every path that is about to talk to a local address, including a stored address on a fresh launch. Granting continues into the app; denying is a screen with an explanation and a link to the app settings, not a blank page. On API 36 and below the permission does not exist and nothing is asked; a user who upgrades the app does not re-onboard.

## Building it

| Command | Does |
| --- | --- |
| `make android` | lint, unit tests and the debug APK. Needs the Android SDK (platform/build-tools 37) on `ANDROID_HOME` or in `local.properties`, and a JDK 17–25, which `mobile/android/find-java-home.sh` finds so no shell export is needed |
| `make android-helpers` | the table tests for the tag-to-versionCode mapping and the JDK discovery; CI runs it before building |
| `make android-release` | the same with `assembleRelease`, reading `FRESHGUARD_KEYSTORE`, `FRESHGUARD_KEYSTORE_PASSWORD`, `FRESHGUARD_KEY_ALIAS`, `FRESHGUARD_KEY_PASSWORD` and the version from `FRESHGUARD_VERSION_NAME`/`FRESHGUARD_VERSION_CODE`. With no keystore the APK comes out unsigned and the release job refuses it |

Neither is part of `make check`: the Go/web gate does not carry an Android SDK. `docs/releases.md` owns the release train.

For the helper to pick it, a JDK 17–25 outside those paths has to be named. `mobile/android/find-java-home.sh` prefers `GRADLE_JAVA_HOME`, then `JAVA_HOME`, then the sdkman candidates (`~/.sdkman/candidates/java`) and the macOS bundles in `/Library/Java/JavaVirtualMachines`; `FRESHGUARD_JAVA_ROOTS` replaces that whole list — both roots, colon-separated — rather than the last one. The helper never reads `/usr/lib/jvm` or `PATH`. When it finds nothing it prints nothing, `make android` passes an empty `JAVA_HOME`, and the Gradle wrapper falls back to `java` on `PATH`: a JDK 17–25 there builds without being named, and anything else reaches Gradle as the launcher JVM instead of being caught by the helper. Point `JAVA_HOME` at a supported home — `GRADLE_JAVA_HOME` wins when both are set, which is the way to build one target on a different JDK — and `make android` uses it without any other export.
