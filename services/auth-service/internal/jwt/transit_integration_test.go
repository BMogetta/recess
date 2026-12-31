package jwt

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/uuid"
	"github.com/recess/auth-service/internal/openbao"
	"github.com/recess/shared/config"
	"github.com/recess/shared/middleware"
	"github.com/recess/shared/testutil"
)

// signerPolicy is the OpenBao policy docs/security.md gives auth-service:
// read the key's public half and sign with it, nothing else.
const signerPolicy = `
path "transit/keys/recess-jwt" { capabilities = ["read"] }
path "transit/sign/recess-jwt" { capabilities = ["update"] }
`

// Signs through a real OpenBao: transit engine, ed25519 key, a token
// limited to signerPolicy, and a rotation.
func TestTransitSigner_OpenBao(t *testing.T) {
	if testing.Short() {
		t.Skip("requires docker")
	}
	ctx := context.Background()
	bao := testutil.NewOpenBao(t)
	root := bao.RootToken
	bao.Call(t, root, "POST", "sys/mounts/transit", map[string]any{"type": "transit"}, nil)
	bao.Call(t, root, "POST", "transit/keys/recess-jwt", map[string]any{"type": "ed25519"}, nil)
	bao.Call(t, root, "PUT", "sys/policies/acl/auth-service", map[string]any{"policy": signerPolicy}, nil)
	var created struct {
		Auth struct {
			ClientToken string `json:"client_token"`
		} `json:"auth"`
	}
	bao.Call(t, root, "POST", "auth/token/create",
		map[string]any{"policies": []string{"auth-service"}, "no_default_policy": true, "ttl": "10m"}, &created)

	tokenFile := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(tokenFile, []byte(created.Auth.ClientToken), 0o600); err != nil {
		t.Fatal(err)
	}
	client, err := openbao.New(config.OpenBaoTransitConfig{
		Addr: bao.Addr, TokenFile: tokenFile, Mount: "transit", Key: "recess-jwt",
	})
	if err != nil {
		t.Fatal(err)
	}

	pubOf := func(version int) ed25519.PublicKey {
		key, err := client.ReadTransitKey(ctx, "recess-jwt")
		if err != nil {
			t.Fatal(err)
		}
		return key.PublicKeys[version]
	}
	v1 := pubOf(1)
	if len(v1) != ed25519.PublicKeySize {
		t.Fatal("no version 1 public key")
	}

	sign := func(verifier *middleware.TokenVerifier) string {
		t.Helper()
		s := NewTransitSigner(client, "recess-jwt", verifier)
		if err := s.Check(ctx); err != nil {
			t.Fatalf("check: %v", err)
		}
		token, err := s.Sign(ctx, uuid.New(), "alice", "player", uuid.New())
		if err != nil {
			t.Fatalf("sign: %v", err)
		}
		return kidOf(t, verifier, token)
	}
	if kid := sign(verifierFor(t, v1)); kid != middleware.KeyID(v1) {
		t.Fatalf("kid = %s, want version 1's", kid)
	}

	// Rotation in OpenBao: version 2 signs only once it is listed.
	bao.Call(t, root, "POST", "transit/keys/recess-jwt/rotate", nil, nil)
	v2 := pubOf(2)
	if kid := sign(verifierFor(t, v1)); kid != middleware.KeyID(v1) {
		t.Fatal("moved to version 2 before it was listed")
	}
	if kid := sign(verifierFor(t, v1, v2)); kid != middleware.KeyID(v2) {
		t.Fatal("did not move to version 2 once listed")
	}

	// docs/security.md turns the raw key `bao read` prints into the SPKI
	// form JWT_PUBLIC_KEYS takes by prepending the fixed Ed25519 SPKI
	// header. The result must parse to the same key.
	var raw struct {
		Data struct {
			Keys map[string]struct {
				PublicKey string `json:"public_key"`
			} `json:"keys"`
		} `json:"data"`
	}
	bao.Call(t, root, "GET", "transit/keys/recess-jwt", nil, &raw)
	b, err := base64.StdEncoding.DecodeString(raw.Data.Keys["2"].PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	spkiHeader := []byte{0x30, 0x2a, 0x30, 0x05, 0x06, 0x03, 0x2b, 0x65, 0x70, 0x03, 0x21, 0x00}
	parsed, err := config.ParseEd25519PublicKeys(base64.StdEncoding.EncodeToString(append(spkiHeader, b...)))
	if err != nil || len(parsed) != 1 || !parsed[0].Equal(v2) {
		t.Fatalf("SPKI form of version 2 does not parse to its key: %v", err)
	}
}
