# Build stage (pinned to the build host's native arch; cross-compile via GOARCH).
FROM --platform=$BUILDPLATFORM golang:1.27-alpine@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa AS builder
ARG TARGETOS
ARG TARGETARCH
WORKDIR /app

# 1. Copy module definitions first to leverage Docker cache
# These paths are relative to the build context (project root)
COPY shared/go.mod shared/go.sum ./shared/
COPY services/auth-service/go.mod services/auth-service/go.sum ./services/auth-service/

# 2. Download dependencies
# GOWORK=off ensures Go doesn't look for the root go.work file
WORKDIR /app/services/auth-service
RUN GOWORK=off go mod download

# 3. Copy the actual source code
WORKDIR /app
COPY shared/ ./shared/
COPY services/auth-service/ ./services/auth-service/

# 4. Build the binary
WORKDIR /app/services/auth-service
# The build cache mount is shared by every service image (same id), so a
# builder that already compiled the shared dependencies for one service
# reuses them for the next. -trimpath drops build-host paths; -s -w drops the
# symbol table and DWARF (pprof symbolizes from pclntab, which stays).
RUN --mount=type=cache,id=recess-go-build,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH GOWORK=off \
    go build -trimpath -ldflags="-s -w" -o /bin/auth-service ./cmd/server

# --- Run stage ---
# Distroless static, nonroot (uid 65532): the binary is static, so the image
# needs no shell or package manager. It ships CA certificates and tzdata.
# See docs/infrastructure/docker.md, "Base images".
FROM gcr.io/distroless/static-debian13:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5

COPY --from=builder /bin/auth-service /bin/auth-service

USER 65532:65532

ENTRYPOINT ["/bin/auth-service"]