package config

import (
	"encoding/base64"
	"strings"
	"testing"
	"time"
)

func clearSignerEnv(t *testing.T) {
	t.Helper()
	for _, k := range []string{EnvJWTSigner, EnvJWTSigningKey, EnvOpenBaoAddr, EnvOpenBaoTokenFile,
		EnvOpenBaoCACertFile, EnvOpenBaoTransitMount, EnvOpenBaoTransitKey, EnvOpenBaoCheckInterval} {
		t.Setenv(k, "")
	}
}

func TestTokenSigner_LocalIsDefault(t *testing.T) {
	clearSignerEnv(t)
	_, priv := genEd25519(t)
	t.Setenv(EnvJWTSigningKey, base64.StdEncoding.EncodeToString(pkcs8DER(t, priv)))

	cfg, err := tokenSigner()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Kind != SignerLocal || !cfg.LocalKey.Equal(priv) {
		t.Fatalf("cfg = %+v", cfg.Kind)
	}
}

func TestTokenSigner_LocalNeedsKey(t *testing.T) {
	clearSignerEnv(t)
	if _, err := tokenSigner(); err == nil || !strings.Contains(err.Error(), EnvJWTSigningKey) {
		t.Fatalf("err = %v", err)
	}
}

func TestTokenSigner_Transit(t *testing.T) {
	clearSignerEnv(t)
	t.Setenv(EnvJWTSigner, SignerOpenBaoTransit)
	t.Setenv(EnvOpenBaoAddr, "https://openbao.openbao.svc:8200/")
	t.Setenv(EnvOpenBaoTokenFile, "/var/run/openbao/token")

	cfg, err := tokenSigner()
	if err != nil {
		t.Fatal(err)
	}
	want := OpenBaoTransitConfig{
		Addr:          "https://openbao.openbao.svc:8200",
		TokenFile:     "/var/run/openbao/token",
		Mount:         DefaultOpenBaoTransitMount,
		Key:           DefaultOpenBaoTransitKey,
		CheckInterval: DefaultOpenBaoCheckInterval,
	}
	if cfg.Kind != SignerOpenBaoTransit || cfg.Transit != want || cfg.LocalKey != nil {
		t.Fatalf("cfg = %+v", cfg)
	}

	t.Setenv(EnvOpenBaoTransitMount, "/platform/transit/")
	t.Setenv(EnvOpenBaoTransitKey, "access-tokens")
	t.Setenv(EnvOpenBaoCACertFile, "/etc/openbao/ca.pem")
	t.Setenv(EnvOpenBaoCheckInterval, "2m")
	cfg, err = tokenSigner()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Transit.Mount != "platform/transit" || cfg.Transit.Key != "access-tokens" || cfg.Transit.CACertFile != "/etc/openbao/ca.pem" ||
		cfg.Transit.CheckInterval != 2*time.Minute {
		t.Fatalf("transit = %+v", cfg.Transit)
	}
}

func TestTokenSigner_TransitRefusals(t *testing.T) {
	_, priv := genEd25519(t)
	privB64 := base64.StdEncoding.EncodeToString(pkcs8DER(t, priv))
	valid := map[string]string{
		EnvJWTSigner:        SignerOpenBaoTransit,
		EnvOpenBaoAddr:      "http://openbao:8200",
		EnvOpenBaoTokenFile: "/run/token",
	}
	for name, tc := range map[string]struct {
		key, value, wantInErr string
	}{
		"unknown signer":       {EnvJWTSigner, "vault", EnvJWTSigner},
		"private key left set": {EnvJWTSigningKey, privB64, EnvJWTSigningKey},
		"no addr":              {EnvOpenBaoAddr, "", EnvOpenBaoAddr},
		"addr without scheme":  {EnvOpenBaoAddr, "openbao:8200", EnvOpenBaoAddr},
		"addr with path":       {EnvOpenBaoAddr, "http://openbao:8200/v1", EnvOpenBaoAddr},
		"addr with userinfo":   {EnvOpenBaoAddr, "http://user:pass@openbao:8200", EnvOpenBaoAddr},
		"addr other scheme":    {EnvOpenBaoAddr, "ftp://openbao", EnvOpenBaoAddr},
		"no token file":        {EnvOpenBaoTokenFile, "", EnvOpenBaoTokenFile},
		"mount traversal":      {EnvOpenBaoTransitMount, "transit/../sys", EnvOpenBaoTransitMount},
		"mount query":          {EnvOpenBaoTransitMount, "transit?x=1", EnvOpenBaoTransitMount},
		"key with slash":       {EnvOpenBaoTransitKey, "a/b", EnvOpenBaoTransitKey},
		"key dot dot":          {EnvOpenBaoTransitKey, "..", EnvOpenBaoTransitKey},
	} {
		t.Run(name, func(t *testing.T) {
			clearSignerEnv(t)
			for k, v := range valid {
				t.Setenv(k, v)
			}
			t.Setenv(tc.key, tc.value)
			_, err := tokenSigner()
			if err == nil || !strings.Contains(err.Error(), tc.wantInErr) {
				t.Fatalf("err = %v, want it to name %s", err, tc.wantInErr)
			}
			if strings.Contains(err.Error(), privB64) || strings.Contains(err.Error(), "pass") {
				t.Fatalf("error leaks a value: %v", err)
			}
		})
	}
}
