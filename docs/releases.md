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

This is a contract, not a snapshot of `master`: the two files it lives in are `release-please-config.json` and `.github/workflows/release-please.yml`, neither of which exists until the adoption commit that introduces them, and none of it is proven until `v0.0.1` exists.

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

`docs`, `chore`, `refactor`, `test`, `ci`, `build` and `style` never cut a release alone. They do ride along in whatever release comes next — the commit sits inside its range and ships in its image — but their changelog sections are hidden, so they never appear as headings. That hidden switch is the same one read twice: with nothing rendered, a `master` that only saw them produces empty notes and opens no release pull request at all, so a non-shipping commit cannot move a number.

`deps` is the deliberate exception on the visible list. A dependency bump is not housekeeping: it changes the bytes in the image, and whoever decides whether to deploy a release should be able to read which dependency moved. It is also why Dependabot writes `deps:` and not `chore(deps)`.

## How a release happens

1. A pull request merges into `master`; its title becomes the commit header.
2. `push` on `master` runs release-please (`.github/workflows/release-please.yml`) with `RELEASE_PLEASE_TOKEN`, on the permissions `contents`, `pull-requests` and `issues: write`, and with `cancel-in-progress: false` because a cancelled run leaves an open release pull request half-updated. When the commits since the last release earn it, the bot opens — or updates the open one — a pull request titled `chore(release): <version>`, holding the new `CHANGELOG.md` entry and the bump in `.release-please-manifest.json`. Nothing else has happened yet.
3. A human merges that pull request when the changelog reads like a release. This is the pipeline's only judgement: entries can be reworded, reordered or dropped while the pull request is open, and until it merges no tag exists, so a release can always be postponed by leaving it alone.
4. That merge makes the tag `vX.Y.Z` and the GitHub Release whose body is the changelog entry.
5. Publishing the release fires the `release` event in `.github/workflows/docker.yml`, which checks out the tagged tree, builds once per architecture, assembles the manifest and pushes `marcelorodrigo/freshguard:vX.Y.Z` and `:latest`. The release's smoke test asserts that the binary reports the tag.

Tagging by hand is not another route to the same place: the image is built from the `release` event rather than a tag push, so a hand-made tag publishes nothing, and the next release proposal would be counted from a tag release-please never wrote.

## What the tag stamps

A version is only worth having if nothing edits it on the way in, so the release passes its tag verbatim with no `v`-stripping and no parsing of the release name. `VERSION` then travels as `-X main.version` and as the `org.opencontainers.image.version` label, which makes it one string in three places: `freshguard version`, the `version` field of `GET /api/v1/health`, and the image label. On a release all three read `v0.0.1`.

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
- `bootstrap-sha` is the commit where history stops being considered, so the first changelog does not try to ingest the Laravel application.
- `pull-request-title-pattern` is `chore(release): ${version}`; the default renders `chore(main): release <version>`, and this document names that title in three places, so the pattern has to say the same thing.
- `changelog-sections` is written out in full, and that is not decoration: supplying the key **replaces** the preset's default sections instead of extending them, so a half-written list silently drops the rest.

## The release token

release-please runs on `RELEASE_PLEASE_TOKEN`, a fine-grained personal access token with Contents, Pull requests and Issues read/write, rather than on the default `GITHUB_TOKEN`. A personal access token authors the pull request as a real actor; one authored by `GITHUB_TOKEN` triggers no `pull_request` workflows, so the required `make check` never runs and, with no bypass actor on a protected branch, that pull request can never merge.

The token is minted with no expiration. That trades an annual chore for a standing credential, which is the smaller risk here: it is fine-grained, scoped to this one repository and revoked in a click, whereas a rotation that fails to happen takes the release pipeline with it. The failure mode survives the change in shape — revoke the token, delete the secret or drop a permission and release-please stops opening pull requests with no error, no failing workflow, just a queue that never fills. A release pull request that fails to show up is that symptom; minting a new token with `scripts/renew-release-token.sh` is the cure.

`scripts/renew-release-token.sh` performs that minting: it opens the token page, proves the pasted token against the API (a repository read that reports `permissions.push` is what `Contents: read/write` looks like from outside), stores it as the secret, records it in the table below, and diffs branch protection before and after to show it untouched. Re-running it is the renewal.

| Token | Scope | Expires |
| --- | --- | --- |
| `RELEASE_PLEASE_TOKEN` | `marcelorodrigo/freshguard`: Contents, Pull requests, Issues — read/write | none — minted 2026-11-30 |

## Android is a separate train

The APK ships on its own axis and nothing about it is automated: `android.yml` lints, tests and uploads a debug APK artifact, and stops there. `android-v*` is reserved for that train and nothing currently produces such a tag. `versionName` and `versionCode` stay as written in `mobile/android/app/build.gradle.kts`, untouched by a release, because the shell loads a server over the network rather than carrying one: the app's version and the server's version describe different things and have no reason to agree. Signing and reproducible APKs are v2 work.

## The first release

`v0.0.1` is the first number, and two things put it there. The adoption commit — the one that introduces the pipeline — is a `feat` whose body carries a `Release-As: 0.0.1` footer, which is what makes the first proposal `0.0.1` instead of the `0.1.0` a `feat` would otherwise earn. `bootstrap-sha` stays at the point where history stops being considered, so that first changelog covers the Go application and not the Laravel one it replaced.

The `0.0.1` and `v1.0.0` that earlier drafts of `docs/REWRITE.md` described were abandoned, and the two annotated tags carrying them were deleted rather than pushed: they never reached the remote, and neither named what the draft claimed — `0.0.1` pointed at the commit before the Laravel tree was deleted, `v1.0.0` at the deletion itself, so neither was the last Laravel release or the first Go one. A clone that still holds them reports `v1.0.0-…` from `git describe`, which is the one way a local build can print a version no release ever carried. The numbering restarts here rather than pretending those two were releases.
