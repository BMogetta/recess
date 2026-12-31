package testutil

import (
	"context"
	"fmt"
	"time"

	"github.com/testcontainers/testcontainers-go"
)

const (
	// portLookupTimeout bounds how long a helper keeps asking Docker for a
	// published port after the container passed its wait strategy.
	portLookupTimeout = 30 * time.Second
	portLookupPoll    = 100 * time.Millisecond
)

// lookupPort retries lookup until it returns a non-empty port, the timeout
// passes or ctx ends. Under load the Docker API can report a running
// container without its port bindings for a moment ("port 5432/tcp not
// found"), so one MappedPort call right after start is not enough.
func lookupPort(ctx context.Context, lookup func(context.Context) (string, error), timeout, poll time.Duration) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	ticker := time.NewTicker(poll)
	defer ticker.Stop()

	attempts := 0
	var lastErr error
	for {
		attempts++
		port, err := lookup(ctx)
		// "0" is what MappedPort returns for a binding without a host port yet.
		if err == nil && port != "" && port != "0" {
			return port, nil
		}
		if err == nil {
			err = fmt.Errorf("no host port yet (got %q)", port)
		}
		// Keep the last Docker error: a lookup cut short by the deadline only
		// reports the context error, which hides why the port never showed up.
		if lastErr == nil || ctx.Err() == nil {
			lastErr = err
		}
		select {
		case <-ctx.Done():
			return "", fmt.Errorf("mapped port after %d attempts: %w (%w)", attempts, lastErr, ctx.Err())
		case <-ticker.C:
		}
	}
}

// mappedPort returns the host port Docker published for a container port
// (for example "5432/tcp"), retrying through lookupPort.
func mappedPort(ctx context.Context, c testcontainers.Container, port string) (string, error) {
	return lookupPort(ctx, func(ctx context.Context) (string, error) {
		p, err := c.MappedPort(ctx, port)
		if err != nil {
			return "", err
		}
		return p.Port(), nil
	}, portLookupTimeout, portLookupPoll)
}
