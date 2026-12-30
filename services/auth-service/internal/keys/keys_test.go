package keys

import (
	"bytes"
	"crypto/hkdf"
	"crypto/sha256"
	"strings"
	"testing"
)

func TestDerive(t *testing.T) {
	seed := []byte(strings.Repeat("a", 64))
	d, err := Derive(seed)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Refresh) != keyLen || len(d.OAuthState) != keyLen {
		t.Fatalf("key lengths %d, %d", len(d.Refresh), len(d.OAuthState))
	}
	if bytes.Equal(d.Refresh, d.OAuthState) {
		t.Error("purposes share a key")
	}
	if bytes.Contains(d.Refresh, seed[:16]) || bytes.Contains(d.OAuthState, seed[:16]) {
		t.Error("derived key contains the seed")
	}

	again, err := Derive(seed)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(d.Refresh, again.Refresh) || !bytes.Equal(d.OAuthState, again.OAuthState) {
		t.Error("derivation is not deterministic: replicas would disagree")
	}

	other, err := Derive([]byte(strings.Repeat("b", 64)))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(d.Refresh, other.Refresh) || bytes.Equal(d.OAuthState, other.OAuthState) {
		t.Error("different seeds gave the same keys")
	}
}

// Bumping a label changes that purpose's key and leaves the other alone.
func TestDerive_LabelVersionRotatesOnePurpose(t *testing.T) {
	seed := []byte(strings.Repeat("a", 64))
	d, err := Derive(seed)
	if err != nil {
		t.Fatal(err)
	}
	v2, err := hkdf.Key(sha256.New, seed, nil, "recess/refresh/v2", keyLen)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(v2, d.Refresh) {
		t.Error("v2 label gave the v1 key")
	}
}

func TestDerive_RefusesShortSeed(t *testing.T) {
	if _, err := Derive([]byte("too-short")); err == nil {
		t.Error("short seed accepted")
	}
}
