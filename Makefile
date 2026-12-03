# FreshGuard — one binary, one database file, one SPA.
#
# docs/REWRITE.md is the contract; docs/architecture.md explains the pieces.
# `make check` is the correctness gate and leaves the coverage reports Sonar
# reads next to it; `make budgets`, `make audit` and `make image-size` are the
# shipping gate CI runs beside it.

SHELL := /bin/sh

GO      ?= go
PNPM    ?= pnpm

# Nothing in the checkout is vendored, so the module is read from the cache and
# a missing go.sum entry fails instead of being written behind a reviewer's back.
export GOFLAGS ?= -mod=readonly

BIN     := bin/freshguard
VERSION := $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X main.version=$(VERSION)

# The image is built the same way CI builds it: multi-stage, distroless, and
# told the version explicitly because a Docker build has no git to describe.
IMAGE      ?= freshguard:$(VERSION)
DOCKER     ?= docker

DEV_ADDR := 127.0.0.1:8080

SIZE_BUDGET_BYTES  := 30000000
RSS_BUDGET_KB      := 51200
COLD_BUDGET_MS     := 200
IMAGE_BUDGET_BYTES := 30000000

.PHONY: dev web server test check check-web check-head gotest web-test web-static cover fmt fmt-check vet staticcheck complexity token-parity workflows review budgets size rss cold audit release-dry-run image image-size android android-release android-helpers clean clean-data

dev: web/node_modules
	@set -m; \
		server=""; vite=""; \
		cleanup() { \
			trap - EXIT INT TERM; \
			[ -z "$$server" ] || kill -TERM -- -"$$server" 2>/dev/null || true; \
			[ -z "$$vite" ] || kill -TERM -- -"$$vite" 2>/dev/null || true; \
			wait; \
		}; \
		trap cleanup EXIT INT TERM; \
		FRESHGUARD_ADDR=$(DEV_ADDR) FRESHGUARD_DATA_DIR=./data-dev $(GO) run ./cmd/freshguard & server=$$!; \
		( cd web && $(PNPM) run dev ) & vite=$$!; \
		wait

web: web/node_modules
	cd web && $(PNPM) run build
	@touch internal/web/dist/.gitkeep

web/node_modules: web/package.json web/pnpm-lock.yaml
	cd web && $(PNPM) install --frozen-lockfile

# The SPA is embedded with go:embed, so the binary is only shippable after the
# frontend is built. `make server` therefore owns both halves, which keeps
# `make size`, `make rss` and `make cold` measuring the thing that ships.
server: web
	CGO_ENABLED=0 $(GO) build -trimpath -ldflags="$(LDFLAGS)" -o $(BIN) ./cmd/freshguard

gotest:
	$(GO) test ./...

web-test: web/node_modules
	cd web && $(PNPM) run test

test: gotest web-test

# The one full test execution in the gate. -count=1 stops a warm GOCACHE from
# reporting a cached pass, which -coverprofile would otherwise hide.
cover: web/node_modules
	$(GO) test -count=1 -covermode=atomic -coverprofile=coverage.out ./...
	cd web && $(PNPM) run test:coverage

web-static: web/node_modules
	cd web && $(PNPM) run type-check && $(PNPM) run lint

# The SPA half of `make check`, for a loop that only touches `web/`. `make check`
# stays the gate: it also builds the bundle `make server` embeds and leaves the
# coverage reports Sonar reads.
check-web: web/node_modules
	cd web && $(PNPM) run type-check && $(PNPM) run lint && $(PNPM) run test

# A token sweep claims the screen looks identical, which no unit test can see.
# This builds the SPA twice — at `BASE` and at the working tree — resolves every
# renamed palette utility through the token chain on each side, and fails when a
# pair paints a different colour. The comparison is `web/src/tokenParity.ts`,
# tested beside it; the base build runs in a throwaway worktree, so neither the
# working tree nor `internal/web/dist` is touched. `BASE` defaults to master.
token-parity: web/node_modules
	node web/scripts/token-parity.mjs --base $(or $(BASE),master)

# Static checks first so they fail fast, then the SPA build, then the suites run
# once, with coverage, because Sonar reads the reports this gate leaves behind.
# The build also leaves the `internal/web/dist` that `make server` embeds, so a
# Vite failure lands here rather than in the image or at release.
check: fmt-check vet staticcheck complexity web-static web cover

# `make check` answers for the working tree, so a colleague's half-finished
# change makes it fail in a package this branch never touched — and the fix is
# not to stash their work. This answers for the commit: the Go half of `check`,
# run in a worktree of its own, gone again when the target exits. The SPA half is
# absent on purpose: a fresh worktree has no `web/node_modules`, and `check-web`
# reads `web/` only, where a Go change cannot lie.
check-head:
	@dir=$$(mktemp -d); \
	trap 'git worktree remove --force "$$dir" >/dev/null 2>&1; rm -rf "$$dir"' EXIT INT TERM; \
	git worktree add --detach --quiet "$$dir" HEAD || exit 1; \
	unformatted=$$(cd "$$dir" && gofmt -l cmd internal); \
	if [ -n "$$unformatted" ]; then \
		echo "check-head: HEAD needs gofmt, run make fmt:"; \
		echo "$$unformatted"; \
		exit 1; \
	fi; \
	$(GO) -C "$$dir" vet ./... && \
	$(GO) -C "$$dir" run honnef.co/go/tools/cmd/staticcheck ./... && \
	$(GO) -C "$$dir" run github.com/uudashr/gocognit/cmd/gocognit -test -exact-recursion -over 15 cmd internal && \
	$(GO) -C "$$dir" test ./...

fmt:
	gofmt -w cmd internal

fmt-check:
	@unformatted=$$(gofmt -l cmd internal); \
	if [ -n "$$unformatted" ]; then \
		echo "gofmt: formatting needed, run make fmt:"; \
		echo "$$unformatted"; \
		exit 1; \
	fi

vet:
	$(GO) vet ./...

staticcheck:
	$(GO) run honnef.co/go/tools/cmd/staticcheck ./...

# Sonar flags functions over 15; keep the gate local so review catches nothing
# the agent could have caught before the push. -test includes _test.go files.
complexity:
	$(GO) run github.com/uudashr/gocognit/cmd/gocognit -test -exact-recursion -over 15 cmd internal

# A reviewer bot's findings arrive through `gh api`, wrapped in HTML, with the
# agent-facing prompt block trailing each one. This prints them as one line each
# — where the comment is and what it says — so reading a review is a command
# rather than a rediscovery. Inline comments only: they are where findings live.
review:
	@test -n "$(PR)" || { echo "usage: make review PR=<number>"; exit 2; }
	@gh api "repos/$$(gh repo view --json nameWithOwner --jq .nameWithOwner)/pulls/$(PR)/comments?per_page=100" \
		--jq '.[] | "\(.path):\(.line // .original_line // 0)  " + (.body | split("Prompt to fix issue")[0] | gsub("<[^>]*>"; "") | gsub("[ \t]*\n[ \t]*"; " ") | gsub("  +"; " "))'

# actionlint is a program this repository runs, not a module it imports, so it
# is pinned here by version and fetched on demand: nothing has to be installed on
# PATH, and a tool that cannot be fetched fails the target instead of being
# skipped. Both the workflows and this repository run it
# (`.github/workflows/go.yml`); the runner labels actionlint does not ship yet are
# declared in `.github/actionlint.yaml`, so a `runner-label` finding here is a
# real one.
ACTIONLINT_VERSION := v1.7.7

workflows:
	$(GO) run github.com/rhysd/actionlint/cmd/actionlint@$(ACTIONLINT_VERSION)

budgets: size rss cold

size: server
	@bytes=$$(wc -c < $(BIN) | tr -d ' '); \
	mb=$$(awk -v b="$$bytes" 'BEGIN { printf "%.2f", b / 1000000 }'); \
	echo "size: $$bytes bytes ($$mb MB), budget $(SIZE_BUDGET_BYTES) bytes"; \
	awk -v b="$$bytes" -v max="$(SIZE_BUDGET_BYTES)" 'BEGIN { exit (b > max) }' || { \
		echo "size: over budget"; \
		exit 1; \
	}

rss: server
	@tmp=$$(mktemp -d); \
	log="$$tmp/server.log"; \
	FRESHGUARD_ADDR=127.0.0.1:0 FRESHGUARD_DATA_DIR="$$tmp/data" ./$(BIN) serve >"$$log" 2>&1 & \
	pid=$$!; \
	trap 'kill $$pid 2>/dev/null; rm -rf "$$tmp"' EXIT INT TERM; \
	deadline=$$(($$(date +%s) + 10)); \
	addr=""; \
	until [ -n "$$addr" ] && curl -fsS --max-time 1 "http://$$addr/api/v1/health" >/dev/null 2>&1; do \
		kill -0 $$pid 2>/dev/null || { echo "rss: server exited before answering"; cat "$$log"; exit 1; }; \
		if [ "$$(date +%s)" -ge "$$deadline" ]; then \
			echo "rss: server did not answer within 10 s"; cat "$$log"; exit 1; \
		fi; \
		addr=$$(sed -n 's/.*msg=listening addr=\([^ ]*\) .*/\1/p' "$$log" | head -1); \
		sleep 0.05; \
	done; \
	kb=$$(ps -o rss= -p $$pid | tr -d ' '); \
	case "$$kb" in ''|*[!0-9]*) echo "rss: unreadable RSS value '$$kb'"; exit 1;; esac; \
	[ "$$kb" -gt 0 ] || { echo "rss: RSS is zero"; exit 1; }; \
	echo "rss: $$kb KiB, budget $(RSS_BUDGET_KB) KiB"; \
	[ "$$kb" -le "$(RSS_BUDGET_KB)" ] || { echo "rss: over budget"; exit 1; }

cold: server
	@tmp=$$(mktemp -d); \
	log="$$tmp/server.log"; \
	ms() { perl -MTime::HiRes=time -e 'printf "%.0f", time() * 1000'; }; \
	start=$$(ms); \
	FRESHGUARD_ADDR=127.0.0.1:0 FRESHGUARD_DATA_DIR="$$tmp/data" ./$(BIN) serve >"$$log" 2>&1 & \
	pid=$$!; \
	trap 'kill $$pid 2>/dev/null; rm -rf "$$tmp"' EXIT INT TERM; \
	addr=""; \
	until [ -n "$$addr" ] && curl -fsS --max-time 1 -o /dev/null "http://$$addr/api/v1/health" 2>/dev/null; do \
		kill -0 $$pid 2>/dev/null || { echo "cold: server exited before answering"; cat "$$log"; exit 1; }; \
		took=$$(( $$(ms) - start )); \
		if [ $$took -gt "$(COLD_BUDGET_MS)" ]; then echo "cold: over budget after $${took} ms"; exit 1; fi; \
		addr=$$(sed -n 's/.*msg=listening addr=\([^ ]*\) .*/\1/p' "$$log" | head -1); \
		sleep 0.005; \
	done; \
	took=$$(( $$(ms) - start )); \
	echo "cold: $${took} ms to the first health response, budget $(COLD_BUDGET_MS) ms"; \
	if [ $$took -gt "$(COLD_BUDGET_MS)" ]; then echo "cold: over budget"; exit 1; fi

# Advisories fail the gate: a known vulnerability in a dependency is a defect,
# not a warning. govulncheck reports only Go code the binary actually reaches;
# pnpm audit covers production dependencies at moderate and above, because a
# dev-only advisory in the test harness never ships.
audit:
	$(GO) run golang.org/x/vuln/cmd/govulncheck ./...
	cd web && $(PNPM) audit --prod --audit-level moderate

# Proves a change to the release config without opening anything. release-please
# reads `release-please-config.json` and `.release-please-manifest.json` from the
# branch it is pointed at and prints the pull request it would open — title,
# branch, full body — which is why the input has to be pushed: a local tree is
# invisible to it. The version is the one `release-please-action@v5.0.0` bundles,
# so the rehearsal runs the code the real run runs; when the action pin in
# `.github/workflows/release-please.yml` moves, move this one with it.
# `docs/releases.md` says when to reach for it.
RELEASE_PLEASE_VERSION := 17.6.0
REPO_URL               := https://github.com/marcelorodrigo/freshguard

release-dry-run:
	@if [ -z "$(BRANCH)" ]; then \
		echo "usage: make release-dry-run BRANCH=<pushed-branch>"; \
		exit 1; \
	fi
	@token="$${RELEASE_PLEASE_TOKEN:-$$(gh auth token 2>/dev/null || true)}"; \
	if [ -z "$$token" ]; then \
		echo "release-dry-run: no token: set RELEASE_PLEASE_TOKEN or run gh auth login"; \
		exit 1; \
	fi; \
	$(PNPM) dlx release-please@$(RELEASE_PLEASE_VERSION) release-pr \
		--dry-run \
		--repo-url=$(REPO_URL) \
		--target-branch=$(BRANCH) \
		--token="$$token"

image:
	$(DOCKER) build --build-arg VERSION=$(VERSION) -t $(IMAGE) .

# The image is the acceptance artefact in docs/REWRITE.md, not the binary, so
# its size is measured on its own and fails over budget like the others.
image-size: image
	@bytes=$$($(DOCKER) image inspect --format '{{.Size}}' $(IMAGE)); \
	mb=$$(awk -v b="$$bytes" 'BEGIN { printf "%.2f", b / 1000000 }'); \
	echo "image: $$bytes bytes ($$mb MB), budget $(IMAGE_BUDGET_BYTES) bytes"; \
	awk -v b="$$bytes" -v max="$(IMAGE_BUDGET_BYTES)" 'BEGIN { exit (b > max) }' || { \
		echo "image: over budget"; \
		exit 1; \
	}

# The shell is deliberately outside `make check`: it needs the Android SDK and
# a JDK 17–25, which a Go/web checkout does not. CI builds it in
# .github/workflows/android.yml; this target is the same command locally.
android: ANDROID_JAVA_HOME := $(shell sh mobile/android/find-java-home.sh)

android:
	@echo "android: JDK $(if $(ANDROID_JAVA_HOME),$(ANDROID_JAVA_HOME),not found, so Gradle uses its default)"
	cd mobile/android && JAVA_HOME="$(ANDROID_JAVA_HOME)" ./gradlew --no-daemon lintDebug testDebugUnitTest assembleDebug

# The shell helpers the Android build depends on, each with a table test: the
# tag-to-versionCode mapping (a collision there silently withholds updates
# forever) and the JDK discovery. CI's /bin/sh is dash, so where dash exists the
# same tests run under it too: a bashism in a fixture shows up on the runner and
# nowhere else otherwise.
android-helpers:
	sh .github/scripts/android-version.test.sh
	sh mobile/android/find-java-home.test.sh
	@if command -v dash >/dev/null 2>&1; then \
		echo "android-helpers: the same tests under dash"; \
		dash .github/scripts/android-version.test.sh && \
		dash mobile/android/find-java-home.test.sh; \
	fi

# What .github/workflows/android-release.yml runs. It needs the release keystore
# in FRESHGUARD_KEYSTORE and the four signing values the workflow exports; with
# no keystore the APK comes out unsigned and the job refuses to publish it.
android-release: ANDROID_JAVA_HOME := $(shell sh mobile/android/find-java-home.sh)

android-release:
	@echo "android-release: JDK $(if $(ANDROID_JAVA_HOME),$(ANDROID_JAVA_HOME),not found, so Gradle uses its default)"
	cd mobile/android && JAVA_HOME="$(ANDROID_JAVA_HOME)" ./gradlew --no-daemon lintRelease testDebugUnitTest assembleRelease

clean:
	rm -rf bin internal/web/dist coverage.out
	@mkdir -p internal/web/dist
	@touch internal/web/dist/.gitkeep

clean-data:
	@echo "removing local databases: data/ and data-dev/"
	rm -rf data data-dev
