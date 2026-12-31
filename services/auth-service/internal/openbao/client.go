// Package openbao is the small part of OpenBao's HTTP API auth-service
// uses: reading a transit key's public keys and signing with it. It talks
// to the API with net/http; the private key never leaves OpenBao.
//
// Errors name the operation, the HTTP status and OpenBao's own error
// messages. They never carry the token, the data that was signed or a
// response body.
package openbao

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/recess/shared/config"
)

// requestTimeout bounds one call to OpenBao, so a hung OpenBao fails a
// sign-in instead of holding it open.
const requestTimeout = 5 * time.Second

// maxResponseBytes caps what is read from a response.
const maxResponseBytes = 1 << 20

// maxErrorLen caps the OpenBao error text kept in an error.
const maxErrorLen = 200

// Client calls one OpenBao server's transit engine.
type Client struct {
	addr      string
	mount     string
	tokenFile string
	http      *http.Client
}

// New builds a Client from cfg. It loads the CA bundle when one is set; the
// token file is read on every request instead, so a rotated token is used
// without a restart.
func New(cfg config.OpenBaoTransitConfig) (*Client, error) {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS12}
	// OpenBao is reached directly; an HTTP_PROXY from the environment
	// would see the token and the data to sign.
	tr.Proxy = nil
	if cfg.CACertFile != "" {
		pem, err := os.ReadFile(cfg.CACertFile)
		if err != nil {
			return nil, fmt.Errorf("openbao: read CA bundle: %w", err)
		}
		pool := x509.NewCertPool()
		if !pool.AppendCertsFromPEM(pem) {
			return nil, fmt.Errorf("openbao: CA bundle %s holds no PEM certificate", cfg.CACertFile)
		}
		tr.TLSClientConfig.RootCAs = pool
	}
	return &Client{
		addr:      cfg.Addr,
		mount:     cfg.Mount,
		tokenFile: cfg.TokenFile,
		http: &http.Client{
			Transport: tr,
			Timeout:   requestTimeout,
			// The token travels in a custom header, which Go keeps on a
			// redirect to another host. OpenBao has no reason to redirect
			// these calls, so a redirect is an error, not a hop.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}, nil
}

// TransitKey is the public view of a transit key.
type TransitKey struct {
	// Type is the key type, "ed25519" for access tokens.
	Type string
	// LatestVersion is the newest version.
	LatestVersion int
	// MinEncryptionVersion is the oldest version OpenBao still signs with
	// (0 means any).
	MinEncryptionVersion int
	// SupportsSigning reports whether the key type can sign.
	SupportsSigning bool
	// PublicKeys holds the Ed25519 public key of every version OpenBao
	// still has, by version.
	PublicKeys map[int]ed25519.PublicKey
}

// Versions returns the versions in PublicKeys, newest first.
func (k TransitKey) Versions() []int {
	out := make([]int, 0, len(k.PublicKeys))
	for v := range k.PublicKeys {
		out = append(out, v)
	}
	sort.Sort(sort.Reverse(sort.IntSlice(out)))
	return out
}

// ReadTransitKey reads the key's type, versions and public keys
// (GET /v1/{mount}/keys/{name}). The token needs read on that path.
func (c *Client) ReadTransitKey(ctx context.Context, name string) (TransitKey, error) {
	var resp struct {
		Data struct {
			Type                 string                     `json:"type"`
			LatestVersion        int                        `json:"latest_version"`
			MinEncryptionVersion int                        `json:"min_encryption_version"`
			SupportsSigning      bool                       `json:"supports_signing"`
			Keys                 map[string]json.RawMessage `json:"keys"`
		} `json:"data"`
	}
	if err := c.do(ctx, http.MethodGet, "keys/"+name, nil, &resp); err != nil {
		return TransitKey{}, fmt.Errorf("openbao: read transit key %s: %w", name, err)
	}
	d := resp.Data
	key := TransitKey{
		Type:                 d.Type,
		LatestVersion:        d.LatestVersion,
		MinEncryptionVersion: d.MinEncryptionVersion,
		SupportsSigning:      d.SupportsSigning,
		PublicKeys:           make(map[int]ed25519.PublicKey, len(d.Keys)),
	}
	if d.Type != "ed25519" {
		// Other key types carry no public key in this shape; the caller
		// refuses the type anyway.
		return key, nil
	}
	for ver, raw := range d.Keys {
		n, err := strconv.Atoi(ver)
		if err != nil || n < 1 {
			return TransitKey{}, fmt.Errorf("openbao: read transit key %s: bad version %q", name, ver)
		}
		var entry struct {
			PublicKey string `json:"public_key"`
		}
		if err := json.Unmarshal(raw, &entry); err != nil {
			return TransitKey{}, fmt.Errorf("openbao: read transit key %s: version %d: malformed entry", name, n)
		}
		pub, err := base64.StdEncoding.DecodeString(entry.PublicKey)
		if err != nil || len(pub) != ed25519.PublicKeySize {
			return TransitKey{}, fmt.Errorf("openbao: read transit key %s: version %d: not an Ed25519 public key", name, n)
		}
		key.PublicKeys[n] = ed25519.PublicKey(pub)
	}
	return key, nil
}

// SignTransit signs input with one version of an ed25519 transit key
// (POST /v1/{mount}/sign/{name}) and returns the raw 64-byte signature.
// Ed25519 signs the input itself, not a hash of it. The token needs update
// on that path.
func (c *Client) SignTransit(ctx context.Context, name string, version int, input []byte) ([]byte, error) {
	body, err := json.Marshal(map[string]any{
		"input":       base64.StdEncoding.EncodeToString(input),
		"key_version": version,
	})
	if err != nil {
		return nil, fmt.Errorf("openbao: sign: encode request: %w", err)
	}
	var resp struct {
		Data struct {
			Signature string `json:"signature"`
		} `json:"data"`
	}
	if err := c.do(ctx, http.MethodPost, "sign/"+name, body, &resp); err != nil {
		return nil, fmt.Errorf("openbao: sign with transit key %s: %w", name, err)
	}
	// The signature is "<prefix>:v<version>:<base64>"; the prefix is
	// "vault" for compatibility.
	parts := strings.Split(resp.Data.Signature, ":")
	if len(parts) != 3 || parts[1] != "v"+strconv.Itoa(version) {
		return nil, fmt.Errorf("openbao: sign with transit key %s: malformed signature or wrong version", name)
	}
	sig, err := base64.StdEncoding.DecodeString(parts[2])
	if err != nil || len(sig) != ed25519.SignatureSize {
		return nil, fmt.Errorf("openbao: sign with transit key %s: not an Ed25519 signature", name)
	}
	return sig, nil
}

// do sends one request to the transit mount and decodes a 2xx JSON answer
// into out.
func (c *Client) do(ctx context.Context, method, path string, body []byte, out any) error {
	token, err := c.token()
	if err != nil {
		return err
	}
	url := c.addr + "/v1/" + c.mount + "/" + path
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	var rd io.Reader
	if body != nil {
		rd = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, url, rd)
	if err != nil {
		return fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("X-Vault-Token", token)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := c.http.Do(req) //nolint:gosec // G704: the URL is the operator's OPENBAO_ADDR plus a validated mount and key name
	if err != nil {
		// url.Error names the URL, which holds no secret.
		return fmt.Errorf("request: %w", err)
	}
	defer func() { _ = res.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(res.Body, maxResponseBytes))
	if err != nil {
		return fmt.Errorf("read response: %w", err)
	}
	if res.StatusCode < 200 || res.StatusCode > 299 {
		return &StatusError{Code: res.StatusCode, Message: errorMessage(data)}
	}
	if err := json.Unmarshal(data, out); err != nil {
		return errors.New("malformed response")
	}
	return nil
}

// token reads the token file. The error names the file, never its content.
func (c *Client) token() (string, error) {
	b, err := os.ReadFile(c.tokenFile)
	if err != nil {
		return "", fmt.Errorf("read token file: %w", err)
	}
	tok := strings.TrimSpace(string(b))
	if tok == "" {
		return "", fmt.Errorf("token file %s is empty", c.tokenFile)
	}
	if strings.ContainsAny(tok, "\r\n") {
		return "", fmt.Errorf("token file %s holds more than one line", c.tokenFile)
	}
	return tok, nil
}

// StatusError is a non-2xx answer from OpenBao.
type StatusError struct {
	Code    int
	Message string
}

func (e *StatusError) Error() string {
	if e.Message == "" {
		return "status " + strconv.Itoa(e.Code)
	}
	return "status " + strconv.Itoa(e.Code) + ": " + e.Message
}

// errorMessage extracts OpenBao's {"errors": [...]} text, capped. Anything
// else in the body is dropped.
func errorMessage(body []byte) string {
	var e struct {
		Errors []string `json:"errors"`
	}
	if json.Unmarshal(body, &e) != nil || len(e.Errors) == 0 {
		return ""
	}
	msg := strings.Join(e.Errors, "; ")
	if len(msg) > maxErrorLen {
		msg = msg[:maxErrorLen] + "..."
	}
	return msg
}
