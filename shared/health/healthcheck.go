package health

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"time"
)

// HealthcheckArg is the first argument that turns a service binary into its
// own liveness client: `/bin/<service> healthcheck` GETs /healthz on the
// local HTTP listener and exits 0 when it answers 200, 1 otherwise. The
// images are distroless (no shell, no wget), so the Docker Compose
// healthcheck runs the service binary itself in exec form.
const HealthcheckArg = "healthcheck"

// LivenessPath is where every service serves its static liveness probe.
const LivenessPath = "/healthz"

// HealthcheckTimeout bounds one healthcheck request. It stays below the
// Compose healthcheck timeout so a hung listener exits 1 instead of being
// killed by Docker.
const HealthcheckTimeout = 3 * time.Second

// ExitIfHealthcheck runs the healthcheck and exits when os.Args[1] is
// HealthcheckArg, and returns without doing anything otherwise. Call it
// first in main with the same listen address the server binds (for example
// config.Env("HTTP_ADDR", ":8083")), before any dependency is set up.
func ExitIfHealthcheck(listenAddr string) {
	if len(os.Args) < 2 || os.Args[1] != HealthcheckArg {
		return
	}
	os.Exit(runHealthcheck(listenAddr))
}

func runHealthcheck(listenAddr string) int {
	ctx, cancel := context.WithTimeout(context.Background(), HealthcheckTimeout)
	defer cancel()
	// No proxy: the target is this container, never a host behind a proxy.
	client := &http.Client{Transport: &http.Transport{Proxy: nil}}
	if err := CheckLiveness(ctx, client, listenAddr); err != nil {
		fmt.Fprintln(os.Stderr, "healthcheck failed:", err)
		return 1
	}
	return 0
}

// CheckLiveness GETs LivenessPath on the loopback side of listenAddr and
// returns nil when the server answers 200.
func CheckLiveness(ctx context.Context, client *http.Client, listenAddr string) error {
	url, err := LivenessURL(listenAddr)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return fmt.Errorf("build request: %w", err)
	}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("GET %s: %w", url, err)
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<10))
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("GET %s: status %d", url, resp.StatusCode)
	}
	return nil
}

// LivenessURL maps a server listen address to the URL a client in the same
// container uses to reach its liveness probe. A wildcard or empty host
// (":8080", "0.0.0.0:8080", "[::]:8080") becomes 127.0.0.1; a specific host
// is kept, since the server only listens there.
func LivenessURL(listenAddr string) (string, error) {
	host, port, err := net.SplitHostPort(listenAddr)
	if err != nil {
		return "", fmt.Errorf("parse listen address %q: %w", listenAddr, err)
	}
	if port == "" {
		return "", fmt.Errorf("parse listen address %q: missing port", listenAddr)
	}
	if ip := net.ParseIP(host); host == "" || (ip != nil && ip.IsUnspecified()) {
		host = "127.0.0.1"
	}
	return "http://" + net.JoinHostPort(host, port) + LivenessPath, nil
}
