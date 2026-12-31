package main

import (
	"github.com/redis/go-redis/v9"

	authjwt "github.com/recess/auth-service/internal/jwt"
	"github.com/recess/shared/health"
)

// readyChecks lists what /readyz probes: the dependencies auth-service cannot
// serve without. Postgres holds the login allowlist and refresh tokens, and Redis
// holds the token denylist every authenticated request reads. With the OpenBao
// transit signer (transit not nil), every sign-in and refresh signs inside
// OpenBao, so OpenBao is required too: the probe reads the transit key and
// fails unless a version of it can sign.
// Unleash and the OTel exporter are optional and never fail readiness.
func readyChecks(db health.Pinger, rdb redis.UniversalClient, transit *authjwt.TransitSigner) []health.Check {
	checks := []health.Check{health.Postgres(db), health.Redis(rdb)}
	if transit != nil {
		checks = append(checks, health.Check{Name: "openbao", Probe: transit.Check})
	}
	return checks
}
