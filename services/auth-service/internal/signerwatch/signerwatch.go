// Package signerwatch checks a remote access token signer (OpenBao transit)
// on a timer and exports whether it can sign. Sign-in and refresh only reach
// the signer when someone signs in, so without this an outage with no
// traffic raises nothing until the next attempt.
package signerwatch

import (
	"context"
	"log/slog"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"

	authjwt "github.com/recess/auth-service/internal/jwt"
)

// MetricName is the gauge the alert AuthTokenSignerUnavailable watches.
const MetricName = "recess_auth_signer_available"

// Checker is a signer that can tell whether it can sign now
// (authjwt.TransitSigner.Check).
type Checker interface {
	Check(ctx context.Context) error
}

// Start watches signer every interval when it is a remote signer and
// reports whether it did. The gauge is registered on reg only then: a local
// signer exports no gauge, so the alert on it never fires for a replica
// that does not use OpenBao.
func Start(ctx context.Context, signer authjwt.Signer, interval time.Duration, reg prometheus.Registerer, log *slog.Logger) bool {
	c, ok := signer.(Checker)
	if !ok {
		return false
	}
	gauge := promauto.With(reg).NewGauge(prometheus.GaugeOpts{
		Name: MetricName,
		Help: "1 when the last background check found that the OpenBao transit key can sign, 0 when it could not (OpenBao down or sealed, token refused, or no key version in JWT_PUBLIC_KEYS). Exported only with JWT_SIGNER=openbao-transit.",
	})
	go Run(ctx, c, interval, gauge, log)
	return true
}

// state is what the last check found.
type state int

const (
	stateUnknown state = iota
	stateAvailable
	stateUnavailable
)

// Run checks c at once and then every interval until ctx is done, setting
// gauge to 1 or 0. It logs when the state changes, not on every check, so a
// long outage is one error line and its end one info line.
func Run(ctx context.Context, c Checker, interval time.Duration, gauge prometheus.Gauge, log *slog.Logger) {
	t := time.NewTicker(interval)
	defer t.Stop()
	last := stateUnknown
	for {
		err := c.Check(ctx)
		// A check cut short by shutdown says nothing about the signer.
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			gauge.Set(0)
			if last != stateUnavailable {
				log.ErrorContext(ctx, "auth: token signer unavailable, sign-in and refresh will fail", "error", err)
			}
			last = stateUnavailable
		} else {
			gauge.Set(1)
			if last == stateUnavailable {
				log.InfoContext(ctx, "auth: token signer available again")
			}
			last = stateAvailable
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
