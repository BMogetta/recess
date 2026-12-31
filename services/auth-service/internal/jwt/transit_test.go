package jwt

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"strings"
	"testing"
	"time"

	gojwt "github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/recess/auth-service/internal/openbao"
	"github.com/recess/auth-service/internal/openbao/openbaotest"
	"github.com/recess/shared/middleware"
)

func verifierFor(t *testing.T, keys ...ed25519.PublicKey) *middleware.TokenVerifier {
	t.Helper()
	v, err := middleware.NewTokenVerifier(keys)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func newTransitSigner(t *testing.T, fake *openbaotest.Transit, verifier *middleware.TokenVerifier) *TransitSigner {
	t.Helper()
	client, err := openbao.New(fake.Config())
	if err != nil {
		t.Fatal(err)
	}
	return NewTransitSigner(client, openbaotest.Key, verifier)
}

// kidOf returns the kid header of a token that verifier accepts.
func kidOf(t *testing.T, verifier *middleware.TokenVerifier, token string) string {
	t.Helper()
	if _, err := verifier.Verify(token); err != nil {
		t.Fatalf("verify: %v", err)
	}
	parsed, _, err := gojwt.NewParser().ParseUnverified(token, &middleware.Claims{})
	if err != nil {
		t.Fatal(err)
	}
	return parsed.Header["kid"].(string)
}

func TestTransitSigner_SignsVerifiableTokens(t *testing.T) {
	fake := openbaotest.New(t)
	verifier := verifierFor(t, fake.PublicKey(1))
	s := newTransitSigner(t, fake, verifier)

	playerID, sid := uuid.New(), uuid.New()
	token, err := s.Sign(context.Background(), playerID, "alice", "admin", sid)
	if err != nil {
		t.Fatal(err)
	}
	claims, err := verifier.Verify(token)
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if claims.PlayerID != playerID || claims.Username != "alice" || claims.Role != "admin" ||
		claims.SessionID != sid.String() || claims.ID == "" {
		t.Errorf("claims = %+v", claims)
	}
	if kid := kidOf(t, verifier, token); kid != middleware.KeyID(fake.PublicKey(1)) || kid != s.KID() {
		t.Errorf("kid = %s", kid)
	}
	if exp := claims.ExpiresAt.Sub(claims.IssuedAt.Time); exp != middleware.JWTTTL {
		t.Errorf("ttl = %v", exp)
	}
}

// A version created by a rotation in OpenBao is not used until its public
// key is in JWT_PUBLIC_KEYS, so a rotation alone never breaks verification.
func TestTransitSigner_UsesNewestListedVersion(t *testing.T) {
	fake := openbaotest.New(t)
	v1 := fake.PublicKey(1)
	v2 := fake.Rotate(t)

	onlyV1 := verifierFor(t, v1)
	token, err := newTransitSigner(t, fake, onlyV1).Sign(context.Background(), uuid.New(), "a", "player", uuid.New())
	if err != nil {
		t.Fatal(err)
	}
	if kidOf(t, onlyV1, token) != middleware.KeyID(v1) {
		t.Fatal("signed with an unlisted version")
	}

	both := verifierFor(t, v1, v2)
	token, err = newTransitSigner(t, fake, both).Sign(context.Background(), uuid.New(), "a", "player", uuid.New())
	if err != nil {
		t.Fatal(err)
	}
	if kidOf(t, both, token) != middleware.KeyID(v2) {
		t.Fatal("did not move to the newest listed version")
	}

	// A version below min_encryption_version is never used, even if listed.
	fake.SetMinEncryptionVersion(2)
	if _, err := newTransitSigner(t, fake, onlyV1).Sign(context.Background(), uuid.New(), "a", "player", uuid.New()); err == nil {
		t.Fatal("signed with a version below min_encryption_version")
	}
}

func TestTransitSigner_CachesKeyReads(t *testing.T) {
	fake := openbaotest.New(t)
	s := newTransitSigner(t, fake, verifierFor(t, fake.PublicKey(1)))
	now := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return now }

	for range 3 {
		if _, err := s.Sign(context.Background(), uuid.New(), "a", "player", uuid.Nil); err != nil {
			t.Fatal(err)
		}
	}
	if fake.Reads() != 1 || fake.Signs() != 3 {
		t.Fatalf("reads = %d, signs = %d; want 1, 3", fake.Reads(), fake.Signs())
	}
	now = now.Add(keyRefresh)
	if _, err := s.Sign(context.Background(), uuid.New(), "a", "player", uuid.Nil); err != nil {
		t.Fatal(err)
	}
	if fake.Reads() != 2 {
		t.Fatalf("reads = %d after the refresh interval, want 2", fake.Reads())
	}
	// Check always reads, so readiness sees OpenBao as it is now.
	if err := s.Check(context.Background()); err != nil || fake.Reads() != 3 {
		t.Fatalf("check: %v, reads = %d", err, fake.Reads())
	}
}

func TestTransitSigner_Refusals(t *testing.T) {
	ctx := context.Background()

	t.Run("no version listed", func(t *testing.T) {
		fake := openbaotest.New(t)
		other, _, _ := ed25519.GenerateKey(rand.Reader)
		err := newTransitSigner(t, fake, verifierFor(t, other)).Check(ctx)
		if err == nil || !strings.Contains(err.Error(), "JWT_PUBLIC_KEYS") {
			t.Fatalf("err = %v", err)
		}
	})

	t.Run("not an ed25519 key", func(t *testing.T) {
		fake := openbaotest.New(t)
		fake.SetType("rsa-2048")
		err := newTransitSigner(t, fake, verifierFor(t, fake.PublicKey(1))).Check(ctx)
		if err == nil || !strings.Contains(err.Error(), "ed25519") {
			t.Fatalf("err = %v", err)
		}
	})

	t.Run("signature from another key", func(t *testing.T) {
		fake := openbaotest.New(t)
		_, rogue, _ := ed25519.GenerateKey(rand.Reader)
		fake.SignWith(rogue)
		_, err := newTransitSigner(t, fake, verifierFor(t, fake.PublicKey(1))).Sign(ctx, uuid.New(), "a", "player", uuid.Nil)
		if err == nil || !strings.Contains(err.Error(), "does not verify") {
			t.Fatalf("err = %v", err)
		}
	})

	t.Run("permission denied names the status, not the token", func(t *testing.T) {
		fake := openbaotest.New(t)
		s := newTransitSigner(t, fake, verifierFor(t, fake.PublicKey(1)))
		stale := fake.Token()
		fake.SetToken(t, "rotated-on-the-server-only", false)
		_, err := s.Sign(ctx, uuid.New(), "a", "player", uuid.Nil)
		if err == nil || !strings.Contains(err.Error(), "status 403") {
			t.Fatalf("err = %v", err)
		}
		if strings.Contains(err.Error(), stale) || strings.Contains(err.Error(), "rotated-on-the-server-only") {
			t.Fatalf("error leaks a token: %v", err)
		}
	})
}

// Available answers from a recent successful call and reads the key again
// once that is old or a call failed since.
func TestTransitSigner_Available(t *testing.T) {
	fake := openbaotest.New(t)
	s := newTransitSigner(t, fake, verifierFor(t, fake.PublicKey(1)))
	now := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return now }
	ctx := context.Background()

	if err := s.Available(ctx); err != nil || fake.Reads() != 1 {
		t.Fatalf("first call: %v, reads = %d", err, fake.Reads())
	}
	if err := s.Available(ctx); err != nil || fake.Reads() != 1 {
		t.Fatalf("within recentSuccess: %v, reads = %d", err, fake.Reads())
	}
	now = now.Add(recentSuccess)
	if err := s.Available(ctx); err != nil || fake.Reads() != 2 {
		t.Fatalf("after recentSuccess: %v, reads = %d", err, fake.Reads())
	}

	// A failed sign makes the next Available ask OpenBao, which now refuses.
	fake.SetToken(t, "revoked-elsewhere", false)
	if _, err := s.Sign(ctx, uuid.New(), "a", "player", uuid.Nil); err == nil {
		t.Fatal("sign with a refused token succeeded")
	}
	if err := s.Available(ctx); err == nil {
		t.Fatal("Available after a failure did not check OpenBao")
	}
	fake.SetToken(t, "renewed", true)
	if err := s.Available(ctx); err != nil {
		t.Fatalf("after recovery: %v", err)
	}
}

// blockingTransit holds ReadTransitKey until release is closed.
type blockingTransit struct {
	TransitAPI
	release chan struct{}
}

func (b *blockingTransit) ReadTransitKey(ctx context.Context, name string) (openbao.TransitKey, error) {
	<-b.release
	return b.TransitAPI.ReadTransitKey(ctx, name)
}

// A slow key read (a readiness probe) does not hold up signing with the
// cached version.
func TestTransitSigner_SlowReadDoesNotBlockSigning(t *testing.T) {
	fake := openbaotest.New(t)
	client, err := openbao.New(fake.Config())
	if err != nil {
		t.Fatal(err)
	}
	open := make(chan struct{})
	close(open)
	api := &blockingTransit{TransitAPI: client, release: open}
	s := NewTransitSigner(api, openbaotest.Key, verifierFor(t, fake.PublicKey(1)))
	ctx := context.Background()
	if err := s.Check(ctx); err != nil {
		t.Fatal(err)
	}

	release := make(chan struct{})
	api.release = release
	checkDone := make(chan error, 1)
	go func() { checkDone <- s.Check(ctx) }()

	signed := make(chan error, 1)
	go func() {
		_, err := s.Sign(ctx, uuid.New(), "a", "player", uuid.Nil)
		signed <- err
	}()
	select {
	case err := <-signed:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Sign waited for a key read in progress")
	}
	close(release)
	if err := <-checkDone; err != nil {
		t.Fatal(err)
	}
}
