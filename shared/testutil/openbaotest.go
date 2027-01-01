package testutil

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
)

// openBaoImage is the OpenBao server the integration tests run against
// (multi-arch index, arm64 included).
const openBaoImage = "openbao/openbao:2.7.4@sha256:6e7c059d654591ae0bc342e9d86d7f8e8c63ecc3353d1b7ea9087da302969908"

// OpenBao is a dev-mode OpenBao server in a container: unsealed, in-memory,
// with a root token generated per run. Never use dev mode outside tests.
type OpenBao struct {
	// Addr is the base URL, http://host:port.
	Addr string
	// RootToken is the dev server's root token.
	RootToken string
}

// NewOpenBao starts a dev-mode OpenBao container for t and terminates it
// when t ends.
func NewOpenBao(t *testing.T) OpenBao {
	t.Helper()
	requireDocker(t)
	ctx := context.Background()
	tok := make([]byte, 16)
	if _, err := rand.Read(tok); err != nil {
		t.Fatalf("testutil: openbao token: %v", err)
	}
	root := hex.EncodeToString(tok)

	req := testcontainers.ContainerRequest{
		Image:        openBaoImage,
		ExposedPorts: []string{"8200/tcp"},
		Cmd:          []string{"server", "-dev", "-dev-root-token-id=" + root, "-dev-listen-address=0.0.0.0:8200"},
		// setcap needs a capability the test container does not get; dev
		// mode does not lock memory anyway.
		Env: map[string]string{"SKIP_SETCAP": "true"},
		WaitingFor: wait.ForHTTP("/v1/sys/health").WithPort("8200/tcp").
			WithStartupTimeout(60 * time.Second),
	}
	c, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		ContainerRequest: req,
		Started:          true,
	})
	if c != nil {
		t.Cleanup(func() { _ = c.Terminate(context.Background()) })
	}
	if err != nil {
		t.Fatalf("testutil: start openbao container: %v", err)
	}
	host, err := c.Host(ctx)
	if err != nil {
		t.Fatalf("testutil: openbao container host: %v", err)
	}
	port, err := mappedPort(ctx, c, "8200/tcp")
	if err != nil {
		t.Fatalf("testutil: openbao container port: %v", err)
	}
	return OpenBao{Addr: "http://" + net.JoinHostPort(host, port), RootToken: root}
}

// Call sends one API request as token (path without /v1/) and decodes a
// JSON answer into out when out is not nil. It fails t on a non-2xx status.
func (b OpenBao) Call(t *testing.T, token, method, path string, body, out any) {
	t.Helper()
	var rd io.Reader
	if body != nil {
		buf, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		rd = bytes.NewReader(buf)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, b.Addr+"/v1/"+path, rd)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("X-Vault-Token", token)
	res, err := http.DefaultClient.Do(req) //nolint:gosec // G704: test helper calling the test container
	if err != nil {
		t.Fatalf("testutil: openbao %s %s: %v", method, path, err)
	}
	defer func() { _ = res.Body.Close() }()
	data, _ := io.ReadAll(res.Body)
	if res.StatusCode < 200 || res.StatusCode > 299 {
		t.Fatalf("testutil: openbao %s %s: status %d: %s", method, path, res.StatusCode, data)
	}
	if out != nil {
		if err := json.Unmarshal(data, out); err != nil {
			t.Fatalf("testutil: openbao %s %s: decode: %v", method, path, err)
		}
	}
}
