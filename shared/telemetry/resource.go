package telemetry

import (
	"context"
	"runtime/debug"

	"github.com/recess/shared/config"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.21.0"
)

// unknownVersion is service.version when the binary carries no version.
const unknownVersion = "unknown"

// newResource describes this process on every span, metric and log:
// service.name, service.version (from the build info) and, when ENV is set,
// deployment.environment. OTEL_RESOURCE_ATTRIBUTES overrides any of them,
// so a deployment can set the released version.
func newResource(ctx context.Context, serviceName string) (*resource.Resource, error) {
	return resource.New(ctx,
		resource.WithAttributes(resourceAttrs(serviceName)...),
		resource.WithFromEnv(),
	)
}

func resourceAttrs(serviceName string) []attribute.KeyValue {
	attrs := []attribute.KeyValue{
		semconv.ServiceName(serviceName),
		semconv.ServiceVersion(buildVersion(debug.ReadBuildInfo())),
	}
	if env := config.Env("ENV", ""); env != "" {
		attrs = append(attrs, semconv.DeploymentEnvironment(env))
	}
	return attrs
}

// buildVersion is the module version the binary was built at, or its VCS
// revision (with "-dirty" for uncommitted changes) when the build recorded
// one. Builds from a plain source tree, like the service images, record
// neither and get unknownVersion.
func buildVersion(info *debug.BuildInfo, ok bool) string {
	if !ok || info == nil {
		return unknownVersion
	}
	if v := info.Main.Version; v != "" && v != "(devel)" {
		return v
	}
	var revision string
	var modified bool
	for _, s := range info.Settings {
		switch s.Key {
		case "vcs.revision":
			revision = s.Value
		case "vcs.modified":
			modified = s.Value == "true"
		}
	}
	if revision == "" {
		return unknownVersion
	}
	if len(revision) > 12 {
		revision = revision[:12]
	}
	if modified {
		revision += "-dirty"
	}
	return revision
}

// newTracerProvider builds the tracer provider without a sampler option, so
// the SDK takes it from OTEL_TRACES_SAMPLER and OTEL_TRACES_SAMPLER_ARG
// (for example parentbased_traceidratio and 0.1) and falls back to
// parentbased_always_on when they are unset.
func newTracerProvider(res *resource.Resource, opts ...sdktrace.TracerProviderOption) *sdktrace.TracerProvider {
	return sdktrace.NewTracerProvider(append([]sdktrace.TracerProviderOption{sdktrace.WithResource(res)}, opts...)...)
}
