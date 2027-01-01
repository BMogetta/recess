package telemetry

import (
	"context"
	"log/slog"
	"testing"
	"time"

	"go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
)

func TestSetup_InstallsProvidersAndLogLevel(t *testing.T) {
	prevLogger := slog.Default()
	prevTP := otel.GetTracerProvider()
	prevMP := otel.GetMeterProvider()
	prevProp := otel.GetTextMapPropagator()
	t.Cleanup(func() {
		slog.SetDefault(prevLogger)
		otel.SetTracerProvider(prevTP)
		otel.SetMeterProvider(prevMP)
		otel.SetTextMapPropagator(prevProp)
	})
	t.Setenv("LOG_LEVEL", "info")

	// Exporters connect lazily, so an endpoint nobody listens on is enough.
	shutdown, err := Setup(context.Background(), "svc", "127.0.0.1:1")
	if err != nil {
		t.Fatalf("Setup: %v", err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
		defer cancel()
		_ = shutdown(ctx)
	})

	if _, ok := otel.GetTracerProvider().(*sdktrace.TracerProvider); !ok {
		t.Errorf("tracer provider is %T, want the SDK provider", otel.GetTracerProvider())
	}
	ctx := context.Background()
	if slog.Default().Enabled(ctx, slog.LevelDebug) {
		t.Error("debug logs enabled with LOG_LEVEL=info")
	}
	if !slog.Default().Enabled(ctx, slog.LevelInfo) {
		t.Error("info logs disabled with LOG_LEVEL=info")
	}
}
