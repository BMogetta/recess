# Build stage (pinned to the build host's native arch; cross-compile via GOARCH).
FROM --platform=$BUILDPLATFORM golang:1.27-alpine@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa AS builder
ARG TARGETOS
ARG TARGETARCH
WORKDIR /app

# 1. Copy module definitions first to leverage Docker cache
# This ensures "go mod download" only runs when dependencies change.
COPY shared/go.mod shared/go.sum ./shared/
COPY services/user-service/go.mod services/user-service/go.sum ./services/user-service/

# 2. Download dependencies
# GOWORK=off is used here to build the service in isolation using its own mod file
WORKDIR /app/services/user-service
RUN GOWORK=off go mod download

# 3. Copy the actual source code
# We copy shared because user-service depends on it via the go.mod replace directive
WORKDIR /app
COPY shared/ ./shared/
COPY services/user-service/ ./services/user-service/

# 4. Build the binary
# CGO_ENABLED=0 ensures a statically linked binary for the distroless image
WORKDIR /app/services/user-service
# The build cache mount is shared by every service image (same id), so a
# builder that already compiled the shared dependencies for one service
# reuses them for the next. -trimpath drops build-host paths; -s -w drops the
# symbol table and DWARF (pprof symbolizes from pclntab, which stays).
RUN --mount=type=cache,id=recess-go-build,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH GOWORK=off \
    go build -trimpath -ldflags="-s -w" -o /bin/user-service ./cmd/server

# --- Run stage ---
# Distroless static, nonroot (uid 65532): the binary is static, so the image
# needs no shell or package manager. It ships CA certificates and tzdata.
# See docs/infrastructure/docker.md, "Base images".
FROM gcr.io/distroless/static-debian13:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5

# Copy the compiled binary from the builder stage
COPY --from=builder /bin/user-service /bin/user-service

USER 65532:65532

ENTRYPOINT ["/bin/user-service"]