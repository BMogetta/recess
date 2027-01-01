package main

import (
	"github.com/redis/go-redis/v9"

	"github.com/recess/shared/health"
)

// readyChecks lists what /readyz probes: the dependencies auth-service cannot
// serve without. Postgres holds the login allowlist and refresh tokens, and Redis
// holds the token denylist every authenticated request reads.
//
// OpenBao (the transit signer) is deliberately left out: only sign-in and
// refresh sign, and failing readiness on it would take every replica out of
// rotation, stopping /auth/me, logout and the JWKS too. While it cannot sign,
// those two routes answer 503 signing_unavailable and
// recess_auth_token_signings_total counts the failures (alert
// AuthTokenSigningFailing), while a background check sets
// recess_auth_signer_available even without traffic (alert
// AuthTokenSignerUnavailable). Unleash and the OTel exporter are optional and
// never fail readiness either.
func readyChecks(db health.Pinger, rdb redis.UniversalClient) []health.Check {
	return []health.Check{health.Postgres(db), health.Redis(rdb)}
}
