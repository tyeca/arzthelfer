# syntax=docker/dockerfile:1
# One image per Go service. Build from the repository root:
#   docker build -f deploy/Dockerfile --build-arg APP=api -t arzthelfer-api .
# APP is one of: api, worker, scheduler, migrate, booking.
# Base images are pinned by digest (Dependabot keeps them current).

FROM golang:1.27-alpine@sha256:116c17d8c68fa18fe4d06e6701246279c4640780f2b45d91282fa33b3bc8e3b1 AS build
ARG APP=api
ARG VERSION=dev
ARG COMMIT=unknown
WORKDIR /src
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download && go mod verify
COPY apps ./apps
COPY internal ./internal
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 go build -trimpath \
      -ldflags="-s -w -X github.com/tyeca/arzthelfer/internal/platform/buildinfo.Version=${VERSION} -X github.com/tyeca/arzthelfer/internal/platform/buildinfo.Commit=${COMMIT}" \
      -o /out/app ./apps/${APP} \
 && mkdir -p /out/data

# distroless: no shell, no package manager, runs as uid 65532.
FROM gcr.io/distroless/static-debian13:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5
COPY --from=build /out/app /app
# /data must belong to the nonroot user: a new named volume mounted there
# inherits this ownership (used by the api prototype for calls.jsonl).
COPY --from=build --chown=65532:65532 /out/data /data
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/app"]
