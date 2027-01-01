package grpcclient

import (
	"context"
	"fmt"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	"go.opentelemetry.io/otel/attribute"
	otelcodes "go.opentelemetry.io/otel/codes"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
	"golang.org/x/net/dns/dnsmessage"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/status"
)

const testHost = "svc.test."

// dnsMode says which queries the fake DNS server leaves unanswered, the way
// Docker's embedded DNS leaves a TXT query it forwarded upstream hanging.
type dnsMode int

const (
	dropTXT dnsMode = iota
	dropAll
)

// startDNS serves A records for svc.test (127.0.0.1) over UDP and returns
// its address. Dropped queries are held until release and then answered with
// SERVFAIL, so closing a client does not wait for the resolver's lookup to
// time out. Defer release after the client's Close, so it runs first.
func startDNS(t *testing.T, mode dnsMode) (string, func()) {
	t.Helper()
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	type held struct {
		query []byte
		from  net.Addr
	}
	var (
		mu      sync.Mutex
		pending []held
		done    bool
	)
	release := func() {
		mu.Lock()
		defer mu.Unlock()
		done = true
		for _, h := range pending {
			if reply := dnsFailure(h.query); reply != nil {
				_, _ = pc.WriteTo(reply, h.from)
			}
		}
		pending = nil
	}
	go func() {
		buf := make([]byte, 1500)
		for {
			n, from, err := pc.ReadFrom(buf)
			if err != nil {
				return
			}
			query := append([]byte(nil), buf[:n]...)
			reply := dnsReply(query, mode)
			mu.Lock()
			if reply == nil && !done {
				pending = append(pending, held{query, from})
				mu.Unlock()
				continue
			}
			mu.Unlock()
			if reply == nil {
				reply = dnsFailure(query)
			}
			if reply != nil {
				_, _ = pc.WriteTo(reply, from)
			}
		}
	}()
	t.Cleanup(func() { _ = pc.Close() })
	t.Cleanup(release)
	return pc.LocalAddr().String(), release
}

func dnsFailure(query []byte) []byte {
	var p dnsmessage.Parser
	hdr, err := p.Start(query)
	if err != nil {
		return nil
	}
	q, err := p.Question()
	if err != nil {
		return nil
	}
	b := dnsmessage.NewBuilder(nil, dnsmessage.Header{ID: hdr.ID, Response: true, RCode: dnsmessage.RCodeServerFailure})
	_ = b.StartQuestions()
	_ = b.Question(q)
	msg, err := b.Finish()
	if err != nil {
		return nil
	}
	return msg
}

func dnsReply(query []byte, mode dnsMode) []byte {
	var p dnsmessage.Parser
	hdr, err := p.Start(query)
	if err != nil {
		return nil
	}
	q, err := p.Question()
	if err != nil {
		return nil
	}
	if mode == dropAll || q.Type == dnsmessage.TypeTXT {
		return nil
	}
	rcode := dnsmessage.RCodeSuccess
	if !strings.EqualFold(q.Name.String(), testHost) {
		rcode = dnsmessage.RCodeNameError
	}
	b := dnsmessage.NewBuilder(nil, dnsmessage.Header{ID: hdr.ID, Response: true, Authoritative: true, RCode: rcode})
	b.EnableCompression()
	_ = b.StartQuestions()
	_ = b.Question(q)
	_ = b.StartAnswers()
	if rcode == dnsmessage.RCodeSuccess && q.Type == dnsmessage.TypeA {
		_ = b.AResource(
			dnsmessage.ResourceHeader{Name: q.Name, Class: dnsmessage.ClassINET, TTL: 60},
			dnsmessage.AResource{A: [4]byte{127, 0, 0, 1}},
		)
	}
	msg, err := b.Finish()
	if err != nil {
		return nil
	}
	return msg
}

// startServer runs a gRPC health server on 127.0.0.1 and returns its port.
func startServer(t *testing.T) int {
	t.Helper()
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := grpc.NewServer()
	healthpb.RegisterHealthServer(srv, health.NewServer())
	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(srv.Stop)
	return lis.Addr().(*net.TCPAddr).Port
}

type telemetry struct {
	spans  *tracetest.SpanRecorder
	reader *sdkmetric.ManualReader
	tp     trace.TracerProvider
	mp     *sdkmetric.MeterProvider
}

func newTelemetry() telemetry {
	spans := tracetest.NewSpanRecorder()
	reader := sdkmetric.NewManualReader()
	return telemetry{
		spans:  spans,
		reader: reader,
		tp:     sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(spans)),
		mp:     sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader)),
	}
}

// callDurations returns the count of rpc.client.call.duration points per
// rpc.response.status_code.
func (tel telemetry) callDurations(t *testing.T) map[string]uint64 {
	t.Helper()
	var rm metricdata.ResourceMetrics
	if err := tel.reader.Collect(context.Background(), &rm); err != nil {
		t.Fatal(err)
	}
	counts := map[string]uint64{}
	for _, sm := range rm.ScopeMetrics {
		for _, m := range sm.Metrics {
			if m.Name != "rpc.client.call.duration" {
				continue
			}
			hist, ok := m.Data.(metricdata.Histogram[float64])
			if !ok {
				t.Fatalf("rpc.client.call.duration is %T", m.Data)
			}
			for _, dp := range hist.DataPoints {
				code, _ := dp.Attributes.Value("rpc.status_code")
				counts[code.AsString()] += dp.Count
			}
		}
	}
	return counts
}

func check(ctx context.Context, conn *grpc.ClientConn, timeout time.Duration) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	_, err := healthpb.NewHealthClient(conn).Check(ctx, &healthpb.HealthCheckRequest{})
	return err
}

// A resolver that never answers the TXT query used to hold the first call
// until its deadline, so the first call after startup failed.
func TestFirstCallDoesNotWaitForTXTLookup(t *testing.T) {
	port := startServer(t)
	// Each client gets its own DNS server: a released server answers the
	// held TXT query, which would let the next client through.
	target := func(t *testing.T) (string, func()) {
		dns, release := startDNS(t, dropTXT)
		return fmt.Sprintf("dns://%s/svc.test:%d", dns, port), release
	}

	t.Run("default client options time out", func(t *testing.T) {
		target, release := target(t)
		conn, err := grpc.NewClient(target, grpc.WithTransportCredentials(insecure.NewCredentials()))
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = conn.Close() }()
		defer release()
		if err := check(t.Context(), conn, 500*time.Millisecond); status.Code(err) != codes.DeadlineExceeded {
			t.Fatalf("first call: got %v, want DeadlineExceeded", err)
		}
	})

	t.Run("grpcclient succeeds", func(t *testing.T) {
		target, release := target(t)
		tel := newTelemetry()
		conn, err := newClient(target, tel.tp, tel.mp)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = conn.Close() }()
		defer release()
		if err := check(t.Context(), conn, 2*time.Second); err != nil {
			t.Fatalf("first call: %v", err)
		}
	})
}

func TestCallFailingBeforeResolutionIsRecorded(t *testing.T) {
	dns, release := startDNS(t, dropAll)
	tel := newTelemetry()
	conn, err := newClient(fmt.Sprintf("dns://%s/svc.test:9082", dns), tel.tp, tel.mp)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	defer release()

	if err := check(t.Context(), conn, 200*time.Millisecond); status.Code(err) != codes.DeadlineExceeded {
		t.Fatalf("got %v, want DeadlineExceeded", err)
	}

	ended := tel.spans.Ended()
	if len(ended) != 1 {
		t.Fatalf("got %d spans, want 1", len(ended))
	}
	span := ended[0]
	if span.Name() != "grpc.health.v1.Health/Check" || span.SpanKind() != trace.SpanKindClient {
		t.Errorf("span %q kind %v, want grpc.health.v1.Health/Check client", span.Name(), span.SpanKind())
	}
	if span.Status().Code != otelcodes.Error {
		t.Errorf("span status %v, want Error", span.Status())
	}
	want := map[attribute.Key]string{
		"rpc.method":      "grpc.health.v1.Health/Check",
		"rpc.system.name": "grpc",
		"rpc.status_code": "DEADLINE_EXCEEDED",
		"server.address":  "svc.test",
	}
	got := map[attribute.Key]string{}
	for _, kv := range span.Attributes() {
		got[kv.Key] = kv.Value.String()
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("span attribute %s = %q, want %q", k, got[k], v)
		}
	}
	if got["server.port"] != "9082" {
		t.Errorf("span attribute server.port = %q, want 9082", got["server.port"])
	}

	if counts := tel.callDurations(t); counts["DEADLINE_EXCEEDED"] != 1 || len(counts) != 1 {
		t.Errorf("rpc.client.call.duration points = %v, want one DEADLINE_EXCEEDED", counts)
	}
}

// Calls that reach the stats handler are recorded by otelgrpc only, never a
// second time by the early recorder, whether they succeed or fail.
func TestReachedCallsAreRecordedOnce(t *testing.T) {
	tel := newTelemetry()
	conn, err := newClient(fmt.Sprintf("127.0.0.1:%d", startServer(t)), tel.tp, tel.mp)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()

	if err := check(t.Context(), conn, 2*time.Second); err != nil {
		t.Fatalf("ok call: %v", err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	_, err = healthpb.NewHealthClient(conn).Check(ctx, &healthpb.HealthCheckRequest{Service: "missing"})
	if status.Code(err) != codes.NotFound {
		t.Fatalf("missing service: got %v, want NotFound", err)
	}

	if n := len(tel.spans.Ended()); n != 2 {
		t.Errorf("got %d spans, want 2", n)
	}
	if counts := tel.callDurations(t); counts["OK"] != 1 || counts["NOT_FOUND"] != 1 || len(counts) != 2 {
		t.Errorf("rpc.client.call.duration points = %v, want one OK and one NOT_FOUND", counts)
	}
}

func TestStreamFailingBeforeResolutionIsRecorded(t *testing.T) {
	dns, release := startDNS(t, dropAll)
	tel := newTelemetry()
	conn, err := newClient(fmt.Sprintf("dns://%s/svc.test:9082", dns), tel.tp, tel.mp)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	defer release()

	ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
	defer cancel()
	_, err = healthpb.NewHealthClient(conn).Watch(ctx, &healthpb.HealthCheckRequest{})
	if status.Code(err) != codes.DeadlineExceeded {
		t.Fatalf("got %v, want DeadlineExceeded", err)
	}
	if n := len(tel.spans.Ended()); n != 1 {
		t.Errorf("got %d spans, want 1", n)
	}
	if counts := tel.callDurations(t); counts["DEADLINE_EXCEEDED"] != 1 {
		t.Errorf("rpc.client.call.duration points = %v, want one DEADLINE_EXCEEDED", counts)
	}
}

func TestCodeString(t *testing.T) {
	for code, want := range map[codes.Code]string{
		codes.Canceled:         "CANCELLED",
		codes.DeadlineExceeded: "DEADLINE_EXCEEDED",
		codes.Code(99):         "CODE(99)",
	} {
		if got := codeString(code); got != want {
			t.Errorf("codeString(%v) = %q, want %q", code, got, want)
		}
	}
}

func TestServerAttrs(t *testing.T) {
	for target, want := range map[string]string{
		"dns:///user-service:9082":  "server.address=user-service server.port=9082",
		"passthrough:///10.0.0.1:1": "server.address=10.0.0.1 server.port=1",
		"unix:///tmp/sock":          "server.address=/tmp/sock",
		"dns:///no-port":            "server.address=no-port",
		"dns:///host:notaport":      "server.address=host",
	} {
		var parts []string
		for _, kv := range serverAttrs(target) {
			parts = append(parts, string(kv.Key)+"="+kv.Value.String())
		}
		if got := strings.Join(parts, " "); got != want {
			t.Errorf("serverAttrs(%q) = %q, want %q", target, got, want)
		}
	}
}

func TestNewUsesGlobalProviders(t *testing.T) {
	conn, err := New(fmt.Sprintf("127.0.0.1:%d", startServer(t)))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	if err := check(t.Context(), conn, 2*time.Second); err != nil {
		t.Fatalf("call: %v", err)
	}
}
