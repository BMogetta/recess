package config

import (
	"crypto/ed25519"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"
)

// Environment variables that choose and configure auth-service's access
// token signer. None of them carries key material: the OpenBao token is
// read from the file OPENBAO_TOKEN_FILE names, never from the environment.
const (
	// EnvJWTSigner picks the signer: SignerLocal (default) or
	// SignerOpenBaoTransit.
	EnvJWTSigner = "JWT_SIGNER"
	// EnvOpenBaoAddr is OpenBao's base URL, for example
	// https://openbao.openbao.svc:8200.
	EnvOpenBaoAddr = "OPENBAO_ADDR"
	// EnvOpenBaoTokenFile is the path of a file holding the OpenBao token.
	// It is read again before every request, so a token the platform
	// rotates into a mounted file takes effect without a restart.
	EnvOpenBaoTokenFile = "OPENBAO_TOKEN_FILE" //nolint:gosec // G101: the name of a variable that holds a path, not a credential
	// EnvOpenBaoCACertFile is an optional PEM bundle that verifies
	// OpenBao's TLS certificate instead of the system roots.
	EnvOpenBaoCACertFile = "OPENBAO_CACERT_FILE"
	// EnvOpenBaoTransitMount is the transit engine's mount path.
	EnvOpenBaoTransitMount = "OPENBAO_TRANSIT_MOUNT"
	// EnvOpenBaoTransitKey is the name of the ed25519 transit key.
	EnvOpenBaoTransitKey = "OPENBAO_TRANSIT_KEY"
	// EnvOpenBaoCheckInterval is how often auth-service checks in the
	// background that the transit key can sign (a Go duration).
	EnvOpenBaoCheckInterval = "OPENBAO_CHECK_INTERVAL"
)

// Signer kinds accepted in JWT_SIGNER.
const (
	// SignerLocal signs with JWT_SIGNING_KEY held in memory.
	SignerLocal = "local"
	// SignerOpenBaoTransit signs inside OpenBao's transit engine: the
	// private key never leaves OpenBao.
	SignerOpenBaoTransit = "openbao-transit"
)

// Defaults for the transit mount and key name.
const (
	DefaultOpenBaoTransitMount = "transit"
	DefaultOpenBaoTransitKey   = "recess-jwt"
)

// DefaultOpenBaoCheckInterval is the default OPENBAO_CHECK_INTERVAL: an
// outage shows on the availability gauge within this long, at the cost of
// one key read per replica per interval.
const DefaultOpenBaoCheckInterval = 30 * time.Second

// openBaoPath matches a mount path or key name: segments of letters,
// digits, dot, dash and underscore, so it can be put into a URL path as is.
var openBaoPath = regexp.MustCompile(`^[A-Za-z0-9_.-]+(/[A-Za-z0-9_.-]+)*$`)

// validOpenBaoPath also refuses "." and ".." segments, which would move the
// request to another API path.
func validOpenBaoPath(p string) bool {
	if !openBaoPath.MatchString(p) {
		return false
	}
	for _, seg := range strings.Split(p, "/") {
		if seg == "." || seg == ".." {
			return false
		}
	}
	return true
}

// OpenBaoTransitConfig says where and how auth-service reaches OpenBao.
type OpenBaoTransitConfig struct {
	// Addr is OpenBao's base URL (scheme and host, no path).
	Addr string
	// TokenFile holds the OpenBao token, re-read before every request.
	TokenFile string
	// CACertFile, when set, is the PEM bundle that verifies OpenBao's TLS
	// certificate.
	CACertFile string
	// Mount is the transit engine's mount path.
	Mount string
	// Key is the transit key's name.
	Key string
	// CheckInterval is how often the background check reads the key.
	CheckInterval time.Duration
}

// TokenSignerConfig is the signer auth-service builds at startup.
type TokenSignerConfig struct {
	// Kind is SignerLocal or SignerOpenBaoTransit.
	Kind string
	// LocalKey is JWT_SIGNING_KEY, set only for SignerLocal.
	LocalKey ed25519.PrivateKey
	// Transit is set only for SignerOpenBaoTransit.
	Transit OpenBaoTransitConfig
}

// LoadTokenSigner reads JWT_SIGNER and the variables of the signer it
// names. It exits on a missing or invalid value.
func LoadTokenSigner() TokenSignerConfig {
	cfg, err := tokenSigner()
	if err != nil {
		slog.Error("invalid token signer configuration", "error", err)
		os.Exit(1)
	}
	return cfg
}

func tokenSigner() (TokenSignerConfig, error) {
	switch kind := Env(EnvJWTSigner, SignerLocal); kind {
	case SignerLocal:
		key, err := JWTSigningKey()
		if err != nil {
			return TokenSignerConfig{}, err
		}
		return TokenSignerConfig{Kind: SignerLocal, LocalKey: key}, nil
	case SignerOpenBaoTransit:
		// The point of transit is that no pod holds the private key, so a
		// leftover one is refused rather than ignored.
		if strings.TrimSpace(os.Getenv(EnvJWTSigningKey)) != "" {
			return TokenSignerConfig{}, fmt.Errorf("%s must be unset when %s=%s", EnvJWTSigningKey, EnvJWTSigner, SignerOpenBaoTransit)
		}
		t, err := openBaoTransit()
		if err != nil {
			return TokenSignerConfig{}, err
		}
		return TokenSignerConfig{Kind: SignerOpenBaoTransit, Transit: t}, nil
	default:
		return TokenSignerConfig{}, fmt.Errorf("%s must be %q or %q", EnvJWTSigner, SignerLocal, SignerOpenBaoTransit)
	}
}

func openBaoTransit() (OpenBaoTransitConfig, error) {
	addr := strings.TrimRight(os.Getenv(EnvOpenBaoAddr), "/")
	if addr == "" {
		return OpenBaoTransitConfig{}, fmt.Errorf("%s is not set", EnvOpenBaoAddr)
	}
	u, err := url.Parse(addr)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" ||
		u.User != nil || (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" {
		return OpenBaoTransitConfig{}, fmt.Errorf("%s must be an http or https URL with only a scheme, host and port", EnvOpenBaoAddr)
	}
	tokenFile := os.Getenv(EnvOpenBaoTokenFile)
	if tokenFile == "" {
		return OpenBaoTransitConfig{}, fmt.Errorf("%s is not set", EnvOpenBaoTokenFile)
	}
	mount := strings.Trim(Env(EnvOpenBaoTransitMount, DefaultOpenBaoTransitMount), "/")
	if !validOpenBaoPath(mount) {
		return OpenBaoTransitConfig{}, fmt.Errorf("%s is not a valid mount path", EnvOpenBaoTransitMount)
	}
	key := Env(EnvOpenBaoTransitKey, DefaultOpenBaoTransitKey)
	if !validOpenBaoPath(key) || strings.Contains(key, "/") {
		return OpenBaoTransitConfig{}, fmt.Errorf("%s is not a valid key name", EnvOpenBaoTransitKey)
	}
	return OpenBaoTransitConfig{
		Addr:          u.Scheme + "://" + u.Host,
		TokenFile:     tokenFile,
		CACertFile:    os.Getenv(EnvOpenBaoCACertFile),
		Mount:         mount,
		Key:           key,
		CheckInterval: EnvDuration(EnvOpenBaoCheckInterval, DefaultOpenBaoCheckInterval),
	}, nil
}
