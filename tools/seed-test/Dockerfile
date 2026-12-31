FROM golang:1.27-alpine AS builder

WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o /bin/seed-test .

# Same base as the service images: the static binary only talks to Postgres
# and writes to stdout, so it needs no shell.
FROM gcr.io/distroless/static-debian13:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5
COPY --from=builder /bin/seed-test /bin/seed-test
USER 65532:65532
ENTRYPOINT ["/bin/seed-test"]
