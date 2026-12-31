# Build stage (pinned to the build host's native arch; cross-compile via GOARCH).
FROM --platform=$BUILDPLATFORM golang:1.26-alpine@sha256:4d2cf55d41880773be5cf6ad35fbdd53d3555d44e476a7892594482eac973bbe AS builder
ARG TARGETOS
ARG TARGETARCH
WORKDIR /app

COPY shared/go.mod shared/go.sum ./shared/
COPY services/notification-service/go.mod services/notification-service/go.sum ./services/notification-service/

WORKDIR /app/services/notification-service
RUN GOWORK=off go mod download

WORKDIR /app
COPY shared/ ./shared/
COPY services/notification-service/ ./services/notification-service/

WORKDIR /app/services/notification-service
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH GOWORK=off go build -o /bin/notification-service ./cmd/server

# Run stage
# Distroless static, nonroot (uid 65532): the binary is static, so the image
# needs no shell or package manager. It ships CA certificates and tzdata.
# See docs/infrastructure/docker.md, "Base images".
FROM gcr.io/distroless/static-debian13:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5

WORKDIR /app
COPY --from=builder /bin/notification-service /app/notification-service

USER 65532:65532

EXPOSE 8086

ENTRYPOINT ["/app/notification-service"]
