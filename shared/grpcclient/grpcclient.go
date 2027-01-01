// Package grpcclient builds the gRPC client connections services use to call
// each other: plaintext on the internal network, traced and measured by
// otelgrpc, with two fixes every client needs.
//
// DNS service config is off. grpc-go's DNS resolver otherwise looks up a TXT
// record (_grpc_config.<host>) before it reports the first addresses, and
// every RPC waits for that first report. Nobody publishes those records, and
// a resolver that forwards the query upstream instead of answering it (Docker
// forwards it to the host's DNS) makes the lookup hang for seconds. That
// stalls the first call after startup, and the first call after each idle
// period (the channel drops its resolver when idle), past the short deadlines
// callers use.
//
// Calls that fail before gRPC hands them to the stats handler (still waiting
// for name resolution when the deadline hits) still get a client span and an
// rpc.client.call.duration point, so a failed call never disappears from
// traces and metrics.
package grpcclient

import (
	"context"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	otelcodes "go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/metric"
	semconv "go.opentelemetry.io/otel/semconv/v1.45.0"
	"go.opentelemetry.io/otel/semconv/v1.45.0/rpcconv"
	"go.opentelemetry.io/otel/trace"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/stats"
	"google.golang.org/grpc/status"
)

// New returns a client connection to addr (host:port, or any gRPC target).
// It connects lazily, so a peer that is down only fails calls, never startup.
func New(addr string) (*grpc.ClientConn, error) {
	return newClient(addr, otel.GetTracerProvider(), otel.GetMeterProvider())
}

func newClient(addr string, tp trace.TracerProvider, mp metric.MeterProvider) (*grpc.ClientConn, error) {
	rec := newEarlyRecorder(tp, mp)
	handler := otelgrpc.NewClientHandler(
		otelgrpc.WithTracerProvider(tp),
		otelgrpc.WithMeterProvider(mp),
	)
	conn, err := grpc.NewClient(addr,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithDisableServiceConfig(),
		grpc.WithStatsHandler(taggedHandler{handler}),
		grpc.WithChainUnaryInterceptor(rec.unary),
		grpc.WithChainStreamInterceptor(rec.stream),
	)
	if err != nil {
		return nil, fmt.Errorf("grpcclient: dial %s: %w", addr, err)
	}
	return conn, nil
}

// reachedKey marks the context of a call with a flag the stats handler sets
// once gRPC starts tracking the call.
type reachedKey struct{}

// taggedHandler is the otelgrpc handler plus the flag: TagRPC is the first
// thing gRPC does for a call once name resolution has produced a result.
type taggedHandler struct{ stats.Handler }

func (h taggedHandler) TagRPC(ctx context.Context, info *stats.RPCTagInfo) context.Context {
	if reached, ok := ctx.Value(reachedKey{}).(*atomic.Bool); ok {
		reached.Store(true)
	}
	return h.Handler.TagRPC(ctx, info)
}

// earlyRecorder records calls that failed before reaching the stats handler,
// with the span name, attributes and histogram otelgrpc uses, so they land
// in the same series.
type earlyRecorder struct {
	tracer   trace.Tracer
	duration rpcconv.ClientCallDuration
}

// callDurationBuckets matches otelgrpc's client histogram: an instrument
// registered twice with different boundaries is reported as a conflict.
var callDurationBuckets = []float64{
	0, 0.00001, 0.00005, 0.0001, 0.0003, 0.0006, 0.0008,
	0.001, 0.002, 0.003, 0.004, 0.005, 0.006, 0.008, 0.01,
	0.013, 0.016, 0.02, 0.025, 0.03, 0.04, 0.05, 0.065,
	0.08, 0.1, 0.13, 0.16, 0.2, 0.25, 0.3, 0.4, 0.5,
	0.65, 0.8, 1, 2, 5, 10, 20, 50, 100,
}

func newEarlyRecorder(tp trace.TracerProvider, mp metric.MeterProvider) *earlyRecorder {
	meter := mp.Meter(otelgrpc.ScopeName,
		metric.WithInstrumentationVersion(otelgrpc.Version),
		metric.WithSchemaURL(semconv.SchemaURL),
	)
	duration, err := rpcconv.NewClientCallDuration(meter,
		metric.WithExplicitBucketBoundaries(callDurationBuckets...))
	if err != nil {
		otel.Handle(err)
	}
	return &earlyRecorder{
		tracer:   tp.Tracer(otelgrpc.ScopeName, trace.WithInstrumentationVersion(otelgrpc.Version)),
		duration: duration,
	}
}

func (r *earlyRecorder) unary(ctx context.Context, method string, req, reply any, cc *grpc.ClientConn, invoker grpc.UnaryInvoker, opts ...grpc.CallOption) error {
	reached := new(atomic.Bool)
	start := time.Now()
	err := invoker(context.WithValue(ctx, reachedKey{}, reached), method, req, reply, cc, opts...)
	if err != nil && !reached.Load() {
		r.record(ctx, method, cc.CanonicalTarget(), start, err)
	}
	return err
}

func (r *earlyRecorder) stream(ctx context.Context, desc *grpc.StreamDesc, cc *grpc.ClientConn, method string, streamer grpc.Streamer, opts ...grpc.CallOption) (grpc.ClientStream, error) {
	reached := new(atomic.Bool)
	start := time.Now()
	cs, err := streamer(context.WithValue(ctx, reachedKey{}, reached), desc, cc, method, opts...)
	if err != nil && !reached.Load() {
		r.record(ctx, method, cc.CanonicalTarget(), start, err)
	}
	return cs, err
}

func (r *earlyRecorder) record(ctx context.Context, fullMethod, target string, start time.Time, err error) {
	name, attrs := parseFullMethod(fullMethod)
	s := status.Convert(err)
	code := codeString(s.Code())
	statusAttr := semconv.RPCStatusCode(code)

	_, span := r.tracer.Start(ctx, name,
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithTimestamp(start),
		trace.WithAttributes(attrs...),
		trace.WithAttributes(serverAttrs(target)...),
		trace.WithAttributes(statusAttr),
	)
	span.SetStatus(otelcodes.Error, s.Message())
	span.End()

	inst := r.duration.Inst()
	if inst == nil || !inst.Enabled(ctx) {
		return
	}
	metricAttrs := make([]attribute.KeyValue, 0, len(attrs)+2)
	metricAttrs = append(metricAttrs, attrs...)
	metricAttrs = append(metricAttrs, statusAttr, semconv.ErrorTypeKey.String(code))
	inst.Record(ctx, time.Since(start).Seconds(), metric.WithAttributeSet(attribute.NewSet(metricAttrs...)))
}

// serverAttrs turns a canonical target (dns:///user-service:9082) into
// server.address and server.port, the way otelgrpc reads a dial target.
func serverAttrs(target string) []attribute.KeyValue {
	endpoint := target
	if u, err := url.Parse(target); err == nil && u.Scheme != "" {
		endpoint = u.Path
		if u.Scheme != "unix" && u.Scheme != "unix-abstract" {
			endpoint = strings.TrimPrefix(endpoint, "/")
		}
		if endpoint == "" {
			endpoint = u.Opaque
		}
	}
	host, portStr, err := net.SplitHostPort(endpoint)
	if err != nil {
		return []attribute.KeyValue{semconv.ServerAddress(endpoint)}
	}
	port, err := strconv.Atoi(portStr)
	if err != nil {
		return []attribute.KeyValue{semconv.ServerAddress(host)}
	}
	return []attribute.KeyValue{semconv.ServerAddress(host), semconv.ServerPort(port)}
}

// parseFullMethod mirrors otelgrpc: the span is named after the method
// without its leading slash, with rpc.method and rpc.system.name set.
func parseFullMethod(fullMethod string) (string, []attribute.KeyValue) {
	if len(fullMethod) == 0 || fullMethod[0] != '/' {
		return fullMethod, []attribute.KeyValue{semconv.RPCSystemNameGRPC}
	}
	name := fullMethod[1:]
	return name, []attribute.KeyValue{semconv.RPCMethod(name), semconv.RPCSystemNameGRPC}
}

// codeString is the status code name otelgrpc records (UPPER_SNAKE_CASE).
func codeString(c codes.Code) string {
	if name, ok := codeNames[c]; ok {
		return name
	}
	return fmt.Sprintf("CODE(%d)", uint32(c))
}

var codeNames = map[codes.Code]string{
	codes.OK:                 "OK",
	codes.Canceled:           "CANCELLED",
	codes.Unknown:            "UNKNOWN",
	codes.InvalidArgument:    "INVALID_ARGUMENT",
	codes.DeadlineExceeded:   "DEADLINE_EXCEEDED",
	codes.NotFound:           "NOT_FOUND",
	codes.AlreadyExists:      "ALREADY_EXISTS",
	codes.PermissionDenied:   "PERMISSION_DENIED",
	codes.ResourceExhausted:  "RESOURCE_EXHAUSTED",
	codes.FailedPrecondition: "FAILED_PRECONDITION",
	codes.Aborted:            "ABORTED",
	codes.OutOfRange:         "OUT_OF_RANGE",
	codes.Unimplemented:      "UNIMPLEMENTED",
	codes.Internal:           "INTERNAL",
	codes.Unavailable:        "UNAVAILABLE",
	codes.DataLoss:           "DATA_LOSS",
	codes.Unauthenticated:    "UNAUTHENTICATED",
}
