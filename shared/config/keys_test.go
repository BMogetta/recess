package config

import (
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"strings"
	"testing"
)

// Keys are generated per run; no key material is committed.
func genEd25519(t *testing.T) (ed25519.PublicKey, ed25519.PrivateKey) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return pub, priv
}

func spkiDER(t *testing.T, pub any) []byte {
	t.Helper()
	der, err := x509.MarshalPKIXPublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	return der
}

func pkcs8DER(t *testing.T, priv any) []byte {
	t.Helper()
	der, err := x509.MarshalPKCS8PrivateKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	return der
}

func TestParseEd25519PublicKeys_Formats(t *testing.T) {
	a, _ := genEd25519(t)
	b, _ := genEd25519(t)
	derA, derB := spkiDER(t, a), spkiDER(t, b)
	pemAB := string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: derA})) +
		string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: derB}))

	for name, in := range map[string]string{
		"pem":             pemAB,
		"pem commas":      strings.Replace(pemAB, "-----\n-----BEGIN", "-----\n,\n-----BEGIN", 1) + ",",
		"base64 comma":    base64.StdEncoding.EncodeToString(derA) + "," + base64.StdEncoding.EncodeToString(derB),
		"base64 spaces":   " " + base64.StdEncoding.EncodeToString(derA) + "\n  " + base64.RawURLEncoding.EncodeToString(derB) + " ",
		"base64 trailing": base64.StdEncoding.EncodeToString(derA) + "," + base64.StdEncoding.EncodeToString(derB) + ",",
	} {
		keys, err := ParseEd25519PublicKeys(in)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if len(keys) != 2 || !keys[0].Equal(a) || !keys[1].Equal(b) {
			t.Errorf("%s: wrong keys", name)
		}
	}
}

func TestParseEd25519PublicKeys_Refusals(t *testing.T) {
	a, priv := genEd25519(t)
	ec, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	derA := base64.StdEncoding.EncodeToString(spkiDER(t, a))
	for name, in := range map[string]string{
		"empty":         "  ",
		"not base64":    "@@@",
		"duplicate":     derA + "," + derA,
		"ecdsa":         base64.StdEncoding.EncodeToString(spkiDER(t, &ec.PublicKey)),
		"private block": string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: pkcs8DER(t, priv)})),
		"pem trailer":   string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: spkiDER(t, a)})) + "junk",
		"pem leader":    "junk\n" + string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: spkiDER(t, a)})),
		"raw 32 bytes":  base64.StdEncoding.EncodeToString(a),
	} {
		if _, err := ParseEd25519PublicKeys(in); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestParseEd25519PrivateKey(t *testing.T) {
	pub, priv := genEd25519(t)
	der := pkcs8DER(t, priv)
	for name, in := range map[string]string{
		"pem":    string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})),
		"base64": base64.StdEncoding.EncodeToString(der) + "\n",
	} {
		k, err := ParseEd25519PrivateKey(in)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if !k.Public().(ed25519.PublicKey).Equal(pub) {
			t.Errorf("%s: wrong key", name)
		}
	}

	ec, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	for name, in := range map[string]string{
		"ecdsa":      base64.StdEncoding.EncodeToString(pkcs8DER(t, ec)),
		"public pem": string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: spkiDER(t, pub)})),
		"garbage":    "not-a-key",
	} {
		if _, err := ParseEd25519PrivateKey(in); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

// Parse errors name the entry, never echo the value.
func TestParseErrors_DoNotLeakValues(t *testing.T) {
	_, priv := genEd25519(t)
	secret := base64.StdEncoding.EncodeToString(pkcs8DER(t, priv))
	_, err := ParseEd25519PublicKeys(secret)
	if err == nil {
		t.Fatal("private key accepted as public key")
	}
	if strings.Contains(err.Error(), secret[:16]) {
		t.Errorf("error leaks the value: %v", err)
	}
	t.Setenv(EnvAuthKeySeed, "short-seed-value")
	if _, err := AuthKeySeed(); err == nil || strings.Contains(err.Error(), "short-seed-value") {
		t.Errorf("seed error: %v", err)
	}
}

func TestEnvLoaders(t *testing.T) {
	pub, priv := genEd25519(t)
	t.Setenv(EnvJWTPublicKeys, base64.StdEncoding.EncodeToString(spkiDER(t, pub)))
	t.Setenv(EnvJWTSigningKey, base64.StdEncoding.EncodeToString(pkcs8DER(t, priv)))
	t.Setenv(EnvAuthKeySeed, strings.Repeat("s", MinAuthKeySeedLen))

	keys, err := JWTPublicKeys()
	if err != nil || len(keys) != 1 || !keys[0].Equal(pub) {
		t.Errorf("JWTPublicKeys: %v", err)
	}
	k, err := JWTSigningKey()
	if err != nil || !k.Equal(priv) {
		t.Errorf("JWTSigningKey: %v", err)
	}
	if s, err := AuthKeySeed(); err != nil || len(s) != MinAuthKeySeedLen {
		t.Errorf("AuthKeySeed: %v", err)
	}

	t.Setenv(EnvJWTPublicKeys, "")
	t.Setenv(EnvJWTSigningKey, "")
	t.Setenv(EnvAuthKeySeed, "")
	if _, err := JWTPublicKeys(); err == nil {
		t.Error("unset JWT_PUBLIC_KEYS accepted")
	}
	if _, err := JWTSigningKey(); err == nil {
		t.Error("unset JWT_SIGNING_KEY accepted")
	}
	if _, err := AuthKeySeed(); err == nil {
		t.Error("unset AUTH_KEY_SEED accepted")
	}
}
