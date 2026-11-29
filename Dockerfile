# syntax=docker/dockerfile:1
#
# One binary, one volume, nothing else. The SPA is compiled into the binary by
# go:embed, so the runtime image needs no Node, no OS packages and no shell:
# distroless/static carries only ca-certificates, which the Open Food Facts
# client needs for TLS.
#
# Base images are pinned by digest as well as tag. The tag keeps the line
# readable and lets a bot bump it; the digest is what actually runs, so a
# re-tagged upstream image cannot change this build. Update both together.

ARG NODE_IMAGE=node:26-alpine@sha256:6bd9ab43c0ec0190ca7b2d193906cb8b7edf6e7f4afa43ddeccd6452710bffb5
ARG GO_IMAGE=golang:1.27-alpine@sha256:70bd7ddea8b6cbe5d6943cde279d6b67feb10cc924fb9100d1d8757c1575b280
ARG RUNTIME_IMAGE=gcr.io/distroless/static-debian13:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5

############################################
# Stage 1: the SPA
############################################
FROM ${NODE_IMAGE} AS web

WORKDIR /src/web

# pnpm is the only package manager this project allows. Node 26 no longer
# bundles corepack, and the version is pinned in web/package.json's
# packageManager field, so it is read from there rather than repeated here.
COPY web/package.json ./
RUN node -p "require('./package.json').packageManager.replace('pnpm@', '')" > /tmp/pnpm-version \
  && npm install -g "pnpm@$(cat /tmp/pnpm-version)"

# Dependencies first: this layer is reused until the lockfile changes.
COPY web/pnpm-lock.yaml ./
RUN --mount=type=cache,id=pnpm-store,target=/root/.cache/pnpm \
  pnpm install --frozen-lockfile

COPY web/ ./

# Vite writes to ../internal/web/dist, which is the directory go:embed reads.
RUN pnpm run build

############################################
# Stage 2: the binary
############################################
FROM ${GO_IMAGE} AS build

# The digest, not a background download, decides the compiler: an image older
# than go.mod's directive fails here instead of silently fetching another Go.
ENV GOTOOLCHAIN=local

ARG VERSION=dev

WORKDIR /src

# Modules first, for the same caching reason. The Laravel vendor/ tree is not
# in the context, so -mod=readonly reads go.mod as written.
COPY go.mod go.sum ./
RUN --mount=type=cache,id=go-modules,target=/go/pkg/mod \
  go version \
  && go mod download

COPY cmd/ cmd/
COPY internal/ internal/
COPY --from=web /src/internal/web/dist internal/web/dist

RUN --mount=type=cache,id=go-build,target=/root/.cache/go-build \
  CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X main.version=${VERSION}" \
  -o /out/freshguard ./cmd/freshguard

# The data directory is created here, owned by the runtime user. A named volume
# mounted over it inherits this ownership on first creation, so the non-root
# process can write freshguard.db without a chown at start-up.
RUN mkdir -p /out/data

############################################
# Stage 3: the image
############################################
FROM ${RUNTIME_IMAGE} AS runtime

ARG VERSION=dev

LABEL org.opencontainers.image.title="FreshGuard" \
  org.opencontainers.image.description="Household inventory server: one binary, one SQLite file, one SPA." \
  org.opencontainers.image.version="${VERSION}" \
  org.opencontainers.image.licenses="AGPL-3.0-only" \
  org.opencontainers.image.source="https://github.com/marcelorodrigo/freshguard"

# Defaults that need no configuration: an empty volume starts a working server.
ENV FRESHGUARD_ADDR=":8080" \
  FRESHGUARD_DATA_DIR="/data"

COPY --from=build /out/freshguard /freshguard
COPY --from=build --chown=65532:65532 /out/data /data

# The binary answers its own probe; there is no curl in a distroless image.
HEALTHCHECK --interval=30s --timeout=5s --start-period=5s --retries=3 \
  CMD ["/freshguard", "healthcheck"]

EXPOSE 8080
VOLUME ["/data"]

# distroless/static sets this too; stating it keeps the non-root promise
# visible next to the volume it has to write.
USER 65532:65532

ENTRYPOINT ["/freshguard"]
CMD ["serve"]
