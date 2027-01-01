# Build stage (pinned to the build host's native arch; cross-compile via GOARCH).
FROM --platform=$BUILDPLATFORM golang:1.27-alpine@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa AS builder
ARG TARGETOS
ARG TARGETARCH
WORKDIR /app

# 1. Copy module definitions first to leverage Docker cache
# Includes shared and any other local module the rating-service depends on.
COPY shared/go.mod shared/go.sum ./shared/
COPY services/rating-service/go.mod services/rating-service/go.sum ./services/rating-service/

# 2. Download dependencies
# We bypass the root go.work to ensure the build is self-contained.
WORKDIR /app/services/rating-service
RUN GOWORK=off go mod download

# 3. Copy the actual source code
WORKDIR /app
COPY shared/ ./shared/
COPY services/rating-service/ ./services/rating-service/

# 4. Build the binary
# Targeted to ./cmd/server as requested.
WORKDIR /app/services/rating-service
# The build cache mount is shared by every service image (same id), so a
# builder that already compiled the shared dependencies for one service
# reuses them for the next. -trimpath drops build-host paths; -s -w drops the
# symbol table and DWARF (pprof symbolizes from pclntab, which stays).
RUN --mount=type=cache,id=recess-go-build,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH GOWORK=off \
    go build -trimpath -ldflags="-s -w" -o /bin/rating-service ./cmd/server

# --- Run stage ---
# Distroless static, nonroot (uid 65532): the binary is static, so the image
# needs no shell or package manager. It ships CA certificates and tzdata.
# See docs/infrastructure/docker.md, "Base images".
FROM gcr.io/distroless/static-debian13:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5

WORKDIR /app

# Copy the compiled binary from the builder stage
COPY --from=builder /bin/rating-service /app/rating-service

USER 65532:65532

EXPOSE 8085 9085

ENTRYPOINT ["/app/rating-service"]