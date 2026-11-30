# syntax=docker/dockerfile:1

# One image for both halves: the frontend is built to static files, the
# backend to a static binary that serves them next to the API.
#
# The two build stages run on the machine that builds (BUILDPLATFORM) and
# cross-compile for the target: the backend is pure Go with cgo off (SQLite
# is modernc.org/sqlite), so linux/arm64 needs no emulation. Only the last
# stage is per platform, and it only copies files.
#
# Base images are pinned by digest (of the multi-platform index); Dependabot
# moves tag and digest together.

FROM --platform=$BUILDPLATFORM node:26-alpine@sha256:6bd9ab43c0ec0190ca7b2d193906cb8b7edf6e7f4afa43ddeccd6452710bffb5 AS frontend
WORKDIR /src
COPY frontend/package.json frontend/package-lock.json ./
# No install scripts: no dependency needs one, and a hijacked release must
# not run code in the builder of the shipped image.
RUN npm ci --ignore-scripts --no-audit --no-fund
COPY frontend/ ./
RUN npm run build

FROM --platform=$BUILDPLATFORM golang:1.27-alpine@sha256:70bd7ddea8b6cbe5d6943cde279d6b67feb10cc924fb9100d1d8757c1575b280 AS backend
WORKDIR /src
COPY backend/go.mod backend/go.sum ./
RUN go mod download
COPY backend/ ./
ARG TARGETOS
ARG TARGETARCH
ARG VERSION=dev
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath \
      -ldflags "-s -w -X main.version=${VERSION}" \
      -o /out/penny ./cmd/penny
# The data directory must exist and belong to the runtime user, or a run
# without a volume could not create the database.
RUN mkdir -p /out/data

# distroless/static: no shell, no package manager.
FROM gcr.io/distroless/static:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5
COPY --from=backend --chown=65532:65532 /out/data /data
COPY --from=backend /out/penny /penny
COPY --from=frontend /src/dist /app/static
ENV PENNY_LISTEN=:8080 \
    PENNY_DB_PATH=/data/penny.db \
    PENNY_STATIC_DIR=/app/static
# Numeric, so that an orchestrator can verify the process is not root.
USER 65532:65532
EXPOSE 8080
VOLUME /data
ENTRYPOINT ["/penny"]
