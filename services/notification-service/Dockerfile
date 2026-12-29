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
FROM alpine:3.24@sha256:f59abe656b692d901e184be3445e084786602108599d2a51d229c0f5a48c71bf
# The base digest lags Alpine security fixes; upgrade so Trivy sees patched packages.
RUN apk --no-cache upgrade && apk --no-cache add ca-certificates tzdata wget

WORKDIR /app
COPY --from=builder /bin/notification-service /app/notification-service

RUN adduser -D -u 1001 appuser
USER appuser

EXPOSE 8086

ENTRYPOINT ["/app/notification-service"]
