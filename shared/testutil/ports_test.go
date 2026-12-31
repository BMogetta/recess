package testutil

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestLookupPortRetriesUntilPortIsPublished(t *testing.T) {
	calls := 0
	lookup := func(context.Context) (string, error) {
		calls++
		switch calls {
		case 1:
			return "", errors.New(`port "5432/tcp" not found`)
		case 2:
			return "", nil
		case 3:
			return "0", nil
		default:
			return "49153", nil
		}
	}

	port, err := lookupPort(context.Background(), lookup, time.Second, time.Millisecond)
	if err != nil {
		t.Fatalf("lookupPort: %v", err)
	}
	if port != "49153" {
		t.Fatalf("port = %q, want 49153", port)
	}
	if calls != 4 {
		t.Fatalf("lookup calls = %d, want 4", calls)
	}
}

func TestLookupPortReturnsLastErrorAfterTimeout(t *testing.T) {
	notFound := errors.New(`port "5432/tcp" not found`)
	lookup := func(context.Context) (string, error) { return "", notFound }

	_, err := lookupPort(context.Background(), lookup, 20*time.Millisecond, time.Millisecond)
	if !errors.Is(err, notFound) {
		t.Fatalf("err = %v, want it to wrap %v", err, notFound)
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v, want it to wrap the deadline", err)
	}
	if !strings.Contains(err.Error(), "attempts") {
		t.Fatalf("err = %v, want the attempt count", err)
	}
}

func TestLookupPortStopsWhenContextEnds(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	lookup := func(context.Context) (string, error) { return "", errors.New("not found") }

	start := time.Now()
	if _, err := lookupPort(ctx, lookup, time.Minute, time.Millisecond); err == nil {
		t.Fatal("lookupPort succeeded with a cancelled context")
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("lookupPort took %v after the context ended", elapsed)
	}
}
