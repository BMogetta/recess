package telemetry

import (
	"context"
	"runtime/debug"
	"testing"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
)

func resourceValue(t *testing.T, res *resource.Resource, key string) (string, bool) {
	t.Helper()
	v, ok := res.Set().Value(attribute.Key(key))
	return v.AsString(), ok
}

func TestNewResource_NameVersionAndEnvironment(t *testing.T) {
	t.Setenv("ENV", "production")
	t.Setenv("OTEL_RESOURCE_ATTRIBUTES", "")
	res, err := newResource(context.Background(), "game-server")
	if err != nil {
		t.Fatal(err)
	}
	if v, _ := resourceValue(t, res, "service.name"); v != "game-server" {
		t.Errorf("service.name = %q", v)
	}
	if v, ok := resourceValue(t, res, "service.version"); !ok || v == "" {
		t.Errorf("service.version missing")
	}
	if v, _ := resourceValue(t, res, "deployment.environment"); v != "production" {
		t.Errorf("deployment.environment = %q, want production", v)
	}
}

func TestNewResource_NoEnvironmentWhenUnset(t *testing.T) {
	t.Setenv("ENV", "")
	t.Setenv("OTEL_RESOURCE_ATTRIBUTES", "")
	res, err := newResource(context.Background(), "svc")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := resourceValue(t, res, "deployment.environment"); ok {
		t.Errorf("deployment.environment set without ENV")
	}
}

func TestNewResource_EnvOverridesVersion(t *testing.T) {
	t.Setenv("OTEL_RESOURCE_ATTRIBUTES", "service.version=v1.2.3")
	res, err := newResource(context.Background(), "svc")
	if err != nil {
		t.Fatal(err)
	}
	if v, _ := resourceValue(t, res, "service.version"); v != "v1.2.3" {
		t.Errorf("service.version = %q, want the OTEL_RESOURCE_ATTRIBUTES value", v)
	}
}

func TestBuildVersion(t *testing.T) {
	settings := func(kv ...string) []debug.BuildSetting {
		var s []debug.BuildSetting
		for i := 0; i < len(kv); i += 2 {
			s = append(s, debug.BuildSetting{Key: kv[i], Value: kv[i+1]})
		}
		return s
	}
	cases := []struct {
		name string
		info *debug.BuildInfo
		ok   bool
		want string
	}{
		{"no build info", nil, false, unknownVersion},
		{"module version", &debug.BuildInfo{Main: debug.Module{Version: "v0.4.1"}}, true, "v0.4.1"},
		{"devel without vcs", &debug.BuildInfo{Main: debug.Module{Version: "(devel)"}}, true, unknownVersion},
		{"vcs revision", &debug.BuildInfo{
			Main:     debug.Module{Version: "(devel)"},
			Settings: settings("vcs.revision", "0123456789abcdef0123", "vcs.modified", "false"),
		}, true, "0123456789ab"},
		{"dirty revision", &debug.BuildInfo{
			Settings: settings("vcs.revision", "abc123", "vcs.modified", "true"),
		}, true, "abc123-dirty"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := buildVersion(tc.info, tc.ok); got != tc.want {
				t.Errorf("buildVersion = %q, want %q", got, tc.want)
			}
		})
	}
}

func sampledRoot(t *testing.T) bool {
	t.Helper()
	rec := tracetest.NewSpanRecorder()
	tp := newTracerProvider(resource.Empty(), sdktrace.WithSpanProcessor(rec))
	t.Cleanup(func() { _ = tp.Shutdown(context.Background()) })
	_, span := tp.Tracer("test").Start(context.Background(), "root")
	span.End()
	return span.SpanContext().IsSampled()
}

func TestTracerProvider_SamplesEverythingByDefault(t *testing.T) {
	t.Setenv("OTEL_TRACES_SAMPLER", "")
	t.Setenv("OTEL_TRACES_SAMPLER_ARG", "")
	if !sampledRoot(t) {
		t.Fatal("root span not sampled with no sampler configured")
	}
}

func TestTracerProvider_HonoursSamplerEnv(t *testing.T) {
	t.Setenv("OTEL_TRACES_SAMPLER", "parentbased_traceidratio")
	t.Setenv("OTEL_TRACES_SAMPLER_ARG", "0")
	if sampledRoot(t) {
		t.Fatal("root span sampled with a 0 ratio")
	}

	// A sampled remote parent is still followed (parent based).
	rec := tracetest.NewSpanRecorder()
	tp := newTracerProvider(resource.Empty(), sdktrace.WithSpanProcessor(rec))
	t.Cleanup(func() { _ = tp.Shutdown(context.Background()) })
	parent := trace.NewSpanContext(trace.SpanContextConfig{
		TraceID:    trace.TraceID{1},
		SpanID:     trace.SpanID{1},
		TraceFlags: trace.FlagsSampled,
		Remote:     true,
	})
	ctx := trace.ContextWithRemoteSpanContext(context.Background(), parent)
	_, span := tp.Tracer("test").Start(ctx, "child")
	span.End()
	if !span.SpanContext().IsSampled() {
		t.Fatal("child of a sampled parent not sampled")
	}
}
