---
title: Releases
summary: "What bumps the version, how a release is cut, what the tag stamps into the image, and why the Android APK has its own train."
audience: developer
section: Rewrite
specs: []
screens: []
order: 80
---

# Releases

release-please owns the version number. Nothing is tagged by hand: the Conventional Commit types that land on `master` decide the bump, a bot writes `CHANGELOG.md`, and a tag exists only when a human merges the pull request the bot opened. One owner for the decision and the artefact is the whole policy — a second route to a release is how a changelog starts disagreeing with the tags.

This is a contract, not a snapshot of `master`: the three files it lives in are `release-please-config.json`, `.release-please-manifest.json` and `.github/workflows/release-please.yml`. `v0.0.1` ran that route once, on 2026-12-01, so the release chain is proven rather than intended; the parts of this page that `v0.0.1` did not touch stay an argument.

`.github/workflows/pr-title.yml` checks the type on the input side and labels the pull request with the release it implies. It is advisory rather than a required check, so a title outside Conventional Commits still merges — it just never reaches the changelog. Squash-merging is why that input gate is sufficient: only the pull request title survives onto `master`, so the branch's own commit messages cannot contradict it.

## What bumps what

| Commit | Bump | Why |
| --- | --- | --- |
| `feat` | minor | A capability a user can reach. |
| `fix`, `perf`, `revert`, `deps` | patch | Same surface, different bytes: a repaired defect, a faster path, an undone change, an upgraded dependency. |
| `!` after the type, or a `BREAKING CHANGE:` footer | major | Someone has to read the changelog before upgrading. |

0.x is the current line, and release-please's defaults apply unmodified: from `0.0.1` a `feat` proposes `0.1.0`, and a breaking change promotes straight to `1.0.0`. That is deliberate — the first major version should be the one the project is willing to call stable. Moving that line takes one of these keys in `release-please-config.json`, and they act independently:

- `"bump-minor-pre-major": true` keeps a breaking change inside 0.x (`0.1.0` → `0.2.0`) instead of promoting to `1.0.0`.
- `"bump-patch-for-minor-pre-major": true` makes `feat` a patch (`0.0.1` → `0.0.2`) instead of a minor.

## Types that ride along

`docs`, `chore`, `refactor`, `test`, `ci`, `build` and `style` never cut a release alone. They do ride along in whatever release comes next — the commit sits inside its range and ships in its image — but their changelog sections are hidden, so a release made only of them normally has nothing to say and is not opened at all.

`deps` is the deliberate exception on the visible list. A dependency bump is not housekeeping: it changes the bytes in the image, and whoever decides whether to deploy a release should be able to read which dependency moved. It is also why Dependabot writes `deps:` and not `chore(deps)`.

The one thing that overrides the hidden switch is a `Release-As` footer, and it is not a footnote. With a lone `chore(ci)` commit carrying `Release-As: 0.0.2` as the only commit since `v0.0.1`, the bot proposed `0.0.2` — with a `Miscellaneous Chores` line in the body, because a commit carrying the footer is kept in the notes even when its section is hidden. The footer forces the number whether or not anything renders, so "nothing rendered" is not a reason to predict that no pull request will appear.

The footer also has to reach the **merged commit body**. This repository squash-merges, so a branch's own commit messages and bodies are discarded and only the pull request's title and body survive onto `master`; a `Release-As` written into a branch commit is thrown away with it, and the number falls back to whatever the commits say — `1.0.0` for a first release, as [the last section](#the-first-release) explains. Put the footer in the pull request body.

## How a release happens

1. A pull request merges into `master`; its title becomes the commit header.
2. `push` on `master` runs release-please (`.github/workflows/release-please.yml`) with `RELEASE_PLEASE_TOKEN`, on the permissions `contents`, `pull-requests` and `issues: write`, and with `cancel-in-progress: false` because a cancelled run leaves an open release pull request half-updated. When the commits since the last release earn it, the bot opens — or updates the open one — a pull request titled `chore(release): <version>`, holding the new `CHANGELOG.md` entry and the bump in `.release-please-manifest.json`. Nothing else has happened yet.
3. A human merges that pull request when the changelog reads like a release. This is the pipeline's only judgement: entries can be reworded, reordered or dropped while the pull request is open, and until it merges no tag exists, so a release can always be postponed by leaving it alone.
4. That merge makes the tag `vX.Y.Z` and the GitHub Release whose body is the changelog entry.
5. Publishing the release fires the `release` event in `.github/workflows/docker.yml`, which checks out the tagged tree, builds once per architecture, assembles the manifest and pushes `marcelorodrigo/freshguard:vX.Y.Z` and `:latest`. The release's smoke test asserts that the binary reports the tag.

Publishing a release also creates its tag, so the tag push is deliberately not a trigger: two triggers would build one release twice, once under the version and once under a short SHA. The `release` event is the only route to a versioned image; `workflow_dispatch` stays for a manual rebuild, and its `tag` input is the stamp.

Tagging by hand is not another route to the same place: the image is built from the `release` event rather than a tag push, so a hand-made tag publishes nothing, and the next release proposal would be counted from a tag release-please never wrote.

## What the tag stamps

A version is only worth having if nothing edits it on the way in, so the release passes its tag verbatim with no `v`-stripping and no parsing of the release name. `VERSION` then travels as `-X main.version` and as the `org.opencontainers.image.version` label, which makes it one string in three places: `freshguard version`, the `version` field of `GET /api/health`, and the image label. On a release all three read `v0.0.1`.

| Build | `VERSION` | Images pushed |
| --- | --- | --- |
| A published release | the release tag, `v0.0.1` | `v0.0.1`, `latest` |
| `master` push | short commit SHA | `latest`, when the change touched what the image contains |
| Pull request | short commit SHA | none — built and smoke-tested, never pushed |
| `workflow_dispatch` | the `tag` input | that input |
| `make image` locally | `git describe --tags --always --dirty` — the tag if the clone has one, otherwise the short commit, and `dev` only when `git describe` fails outright | `freshguard:<that>`, to the local daemon |

A release build checks out the tagged tree rather than the default branch, so the image is the commit the tag names and not whatever `master` has become since. Branch and pull-request builds keep the short SHA, which is what makes `latest` identify its commit.

## What release-please is told

`release-please-config.json` is manifest mode with `release-type: go`, which writes `CHANGELOG.md` and nothing else: no version file and no `package.json`, because the version lives in the tag, in the manifest and in the build argument, never in the tree.

- Tags are `vX.Y.Z` with no component prefix (`include-component-in-tag: false`).
- `bootstrap-sha` is `a7e7e25`, the last commit before the Go rewrite began, so the first changelog covers the Go application and stops short of the Laravel one it replaced. It applies to the first release only.
- `pull-request-title-pattern` is `chore(release): ${version}`; the default renders `chore(main): release <version>`, and this document quotes that title, so the pattern has to say the same thing.
- `changelog-sections` is written out in full, and that is not decoration: supplying the key **replaces** the preset's default sections instead of extending them, so a half-written list silently drops the rest.

## How a change to this page is proven

`make check` cannot see this page's subject: it gates Go, the SPA and the suites, and "a test that fails without the change" has no meaning for a `changelog-sections` list. The rehearsal is a dry run against a pushed branch:

```sh
make release-dry-run BRANCH=<pushed-branch>
```

release-please reads `release-please-config.json` and `.release-please-manifest.json` **from that branch**, counts the commits since the last release on it, and prints the pull request it would open — title, branch and full body — without creating anything. The branch has to be pushed because a local tree is invisible to it, and the token comes from `RELEASE_PLEASE_TOKEN` or `gh auth token`. The CLI is pinned in the `Makefile` at the version `release-please-action@v5.0.4` bundles, so the rehearsal runs the code the real run runs. Rehearse a `Release-As` footer the same way, on a branch whose commit or pull-request body carries it.

What that proves is the proposal for the commits on one branch. The real run adds nothing but the API call that opens the pull request. `make check` and this rehearsal cover different halves of a release change; the workflow files themselves are linted by `make workflows`, which `AGENTS.md` describes.

## The release token

release-please runs on `RELEASE_PLEASE_TOKEN`, a fine-grained personal access token with Contents, Pull requests and Issues read/write, rather than on the default `GITHUB_TOKEN`. A personal access token authors the pull request as a real actor; one authored by `GITHUB_TOKEN` triggers no `pull_request` workflows, so the required `make check` never runs and, with no bypass actor on a protected branch, that pull request can never merge.

The token has no expiration: minting it is a one-time step, not a rotation, so there is no date to diary and nothing to renew on schedule. The failure an expiry would have announced is still silent if the token is ever revoked, deleted or stripped of a permission — no error, no failing workflow, just a queue that never fills — and a release pull request that fails to show up is that symptom.

| Token | Scope | Expires |
| --- | --- | --- |
| `RELEASE_PLEASE_TOKEN` | `marcelorodrigo/freshguard`: Contents, Pull requests, Issues — read/write | none — minted 2026-11-30 |

## Android is a train of its own

The APK ships on its own tag prefix and its own GitHub release, because the shell loads a server over the network rather than carrying one: a household may run app `0.2.0` against server `v0.0.1` and that is a normal, supported combination. Its tag is cut for it, from the server release that changed it.

`.github/workflows/android-release.yml` owns the whole train.

**Trigger.** Three ways in, all ending on the same workflow. An `android-vX.Y.Z` tag pushed by hand; the hook at the end of `.github/workflows/release-please.yml`, which tags the released commit `android-<server tag>` when `mobile/android` differs from the previous `android-v*` tag — the highest one by version, not by ancestry, because a release tag can point at a squashed-away branch commit; or `workflow_dispatch` with a `tag` input for a rehearsal. The diff gate is what keeps a server release that touched nothing in the shell from republishing identical bytes under a new version number — and it is why the two versions agree on a release that does ship an APK. No previous `android-v*` tag means the gate has nothing to compare against and the tag is cut. The hook pushes with `RELEASE_PLEASE_TOKEN`: a tag pushed with `GITHUB_TOKEN` triggers no workflow. The job builds the tagged tree, not the default branch. A rehearsal tag cut before `.github/scripts/android-version.sh` existed still resolves: the version step falls back to the helper in the dispatched commit, because that tag's own tree does not carry it. The mapping is the same in every commit, so the rehearsal stamps what a release would.

**Version.** `versionName` is the tag without `v` and `versionCode` is `major*10000 + minor*100 + patch`, so `android-v0.2.1` is `0.2.1` / `201`. **Minor and patch are bounded to 0–99**, which is what keeps the mapping one-to-one: unbounded, `1.2.100` and `1.3.0` would both be `10300` and the newer tag would never be offered as an update. A tag that does not parse — including one with a three-digit minor or patch — fails the job instead of shipping a guess. No version file lives in the tree; a local build stays `0.0.0-dev` / `versionCode 1`.

**Signing.** Four repository secrets: `ANDROID_KEYSTORE_BASE64`, `ANDROID_KEYSTORE_PASSWORD`, `ANDROID_KEY_ALIAS`, `ANDROID_KEY_PASSWORD`. The job decodes the keystore to a temporary path, builds, and deletes it. **There is no debug fallback.** Missing material fails the job, and no path publishes an unsigned or debug-signed APK — a release build without the keystore produces `app-release-unsigned.apk`, which the job refuses. `apksigner verify --print-certs` prints the signing certificate into the job summary so the key behind each release is visible, and `actions/attest-build-provenance` attests the APK.

**Minting the key.** One keystore, made once, never rotated. The updater compares the downloaded APK's certificate against the installed app's (`UpdateVerifier`), so a new key is not an upgrade to any installed copy — Android refuses to replace an app with a different signer. There is no store and no escrow: a lost or overwritten keystore means every installed copy stops updating, and the only fix is a new application id. Keep the keystore file and its password in the same backup a house key would go in, and mint before the first tag, never in a hurry at one.

```sh
JH=$(sh mobile/android/find-java-home.sh)
"$JH/bin/keytool" -genkeypair -keystore android-release.jks -alias freshguard \
  -keyalg RSA -keysize 4096 -validity 10000 \
  -storepass '<password>' -keypass '<password>' -dname 'CN=FreshGuard'
base64 -i android-release.jks | gh secret set ANDROID_KEYSTORE_BASE64
gh secret set ANDROID_KEYSTORE_PASSWORD
gh secret set ANDROID_KEY_ALIAS        # freshguard
gh secret set ANDROID_KEY_PASSWORD
```

The keystore is PKCS12, where the key and store passwords are the same value, and `android-release.jks` stays out of the tree — it is never committed and `.gitignore` covers `*.jks`. Prove the material before cutting a tag: `make android-release` with `FRESHGUARD_KEYSTORE`, `FRESHGUARD_KEYSTORE_PASSWORD`, `FRESHGUARD_KEY_ALIAS`, `FRESHGUARD_KEY_PASSWORD`, `FRESHGUARD_VERSION_NAME` and `FRESHGUARD_VERSION_CODE` set, then `apksigner verify --print-certs mobile/android/app/build/outputs/apk/release/app-release.apk`. An unsigned build there means `app-release-unsigned.apk` and a job that will refuse to publish.

**The first tag.** `workflow_dispatch` cannot create a tag — the job checks out `ref: inputs.tag` — so the train's first release was a pushed `android-v0.1.0` (2026-12-19) once the four secrets existed. Every tag after that comes from the hook, a manual push, or both.

**Publish order.** This order is the feature, not an implementation detail:

1. build and sign;
2. create or update the `android-vX.Y.Z` release and upload `freshguard-X.Y.Z.apk` and its `.sha256`;
3. **wait until both asset URLs actually download** — the release page accepts an upload before the CDN serves it, and a manifest written earlier would advertise a 404;
4. write `latest.json` to the rolling pointer release.

**The pointer release.** The manifest lives on a **fixed tag**, `android-latest`, whose single file is replaced on every publish:

```
https://github.com/marcelorodrigo/freshguard/releases/download/android-latest/latest.json
```

A fixed tag, because `releases/latest` resolves to the newest release of *any* train — a server release would shadow the Android one and its manifest would 404. The rolling file gives a stable URL with no API call and no rate limit, and each manifest's `url` is tag-pinned and immutable, so a stale manifest can be old but never wrong. The pointer release is created with `--latest=false` so it never becomes `releases/latest`.

**The manifest schema.**

| Field | Type | Meaning |
| --- | --- | --- |
| `version` | string | the tag without `v`, as `versionName` |
| `versionCode` | integer | `major*10000 + minor*100 + patch` |
| `url` | string | tag-pinned, immutable APK URL |
| `sha256` | string | lowercase hex digest of the APK |
| `size` | integer | bytes, so the download can show progress and detect a short read |
| `minSdk` | integer | 26; an older phone is told the update needs a newer Android |
| `notesUrl` | string | the tag release's page |
| `publishedAt` | string | RFC3339 UTC |

**What the app does with it.** `docs/android.md` owns the flow: check on open and on demand, download silently, verify sha256 then zip integrity then signer identity, then one tap plus the system dialog. Unattended installation is not available to a normal app, and this document does not promise it.

**Pull requests.** `android.yml` still runs lint, the unit tests and the debug APK artifact on every pull request that touches the Gradle tree, so the shell stays green without any signing material.

## The first release

`v0.0.1` is the first number, and it was cut through the chain above. The bot's first pull request, `chore(release): 0.0.1` (#565), bumped the manifest from `0.0.0` to `0.0.1` and wrote a `CHANGELOG.md` entry listing every commit since `bootstrap-sha`. A second one (#568) replaced that list with a single line, and merging it made tag `v0.0.1` on `cdaf0ef` and a GitHub Release whose body is that same line. The `release` event then published images tagged `v0.0.1` and `latest` from the tagged tree, both stamped `v0.0.1`, which is what `freshguard version` and the `version` field of `GET /api/v1/health` reported inside them (the path that shipped then; the current probe is `/api/health`). A `docs`-only merge afterwards proved the last link: release-please found no user-facing commit and opened no pull request.

Two things put the number at `0.0.1`. The adoption commit — the one that introduces the pipeline — is a `feat` whose body carries a `Release-As: 0.0.1` footer, and the footer is what pinned the number: with no tag to bump from, release-please does not reason about commit types at all and proposes its initial version, `1.0.0`. A `feat` with nothing released before it therefore earns `1.0.0`, not the `0.1.0` a `feat` earns once the line is at `0.0.1`, so the footer — in the merged commit body, which is the pull request body here — was the only thing between the first release and a major version. `bootstrap-sha` stays at the point where history stops being considered, so that first changelog covers the Go application and not the Laravel one it replaced.

The `0.0.1` and `v1.0.0` numbers that earlier drafts of `docs/REWRITE.md` described were abandoned, and the two annotated tags carrying them were deleted: `0.0.1` never reached the remote, and `v1.0.0` reached it only to be removed again. Neither named what the draft claimed — the first pointed at the commit before the Laravel tree was deleted, the second at the deletion itself, so neither was the last Laravel release or the first Go one. A clone that still holds them reports `v1.0.0-…` from `git describe`, which is the one way a local build can print a version no release ever carried. The numbering restarts here rather than pretending those two were releases.

One artefact still carries the abandoned number. Docker Hub holds `marcelorodrigo/freshguard:v1.0.0` — manifest list `sha256:f0d4259f2dee80f7f75bc6b70af4d58bea6bc9fe1032f5dbfaa18c8bda2efd6d`, whose image reports `org.opencontainers.image.version=06933ae`, the short SHA of the commit it was built from. The `docker.yml` of 2026-11-29 triggered on `v*.*.*` tag pushes (`#567` has since removed that trigger), so the `v1.0.0` tag that briefly existed on the remote published that image before being deleted, and the image tag outlived the git tag it came from. It is recorded here as abandoned rather than deleted: deleting a registry tag is a one-off act on Docker Hub, not something a release does, so the token the workflow logs in with — which exists to push what a release publishes — is not wired to remove anything. `v0.0.1` and `latest` are the only tags that name a release, and they are the same image.
