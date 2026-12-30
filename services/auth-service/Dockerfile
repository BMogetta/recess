# Build stage (pinned to the build host's native arch; cross-compile via GOARCH).
FROM --platform=$BUILDPLATFORM golang:1.26-alpine@sha256:4d2cf55d41880773be5cf6ad35fbdd53d3555d44e476a7892594482eac973bbe AS builder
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
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH GOWORK=off go build -o /bin/auth-service ./cmd/server

# --- Run stage ---
FROM alpine:3.25@sha256:deacde40308b959536d03736c06b3d40e090189155a25fe244ec5c606cf9dc2e
# The base digest lags Alpine security fixes; upgrade so Trivy sees patched packages.
RUN apk --no-cache upgrade && apk --no-cache add ca-certificates tzdata wget

COPY --from=builder /bin/auth-service /bin/auth-service

RUN adduser -D -u 1001 appuser
USER appuser

ENTRYPOINT ["/bin/auth-service"]