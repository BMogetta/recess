package redisutil

import (
	"context"
	"testing"

	"github.com/alicebob/miniredis/v2"
)

func TestConnectFailures(t *testing.T) {
	mr := miniredis.RunT(t)
	down := "redis://" + mr.Addr()
	mr.Close()
	for name, url := range map[string]string{
		"bad url":     "not a url",
		"unreachable": down,
	} {
		t.Run(name, func(t *testing.T) {
			if rdb, err := connect(context.Background(), url); err == nil || rdb != nil {
				t.Fatalf("connect(%q) = %v, %v; want an error", url, rdb, err)
			}
		})
	}
}

func TestConnectPingsAndReturnsClient(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := Connect(context.Background(), "redis://"+mr.Addr())
	t.Cleanup(func() { _ = rdb.Close() })

	if err := rdb.Set(context.Background(), "k", "v", 0).Err(); err != nil {
		t.Fatalf("client from Connect does not work: %v", err)
	}
	if got, _ := mr.Get("k"); got != "v" {
		t.Fatalf("value = %q, want v", got)
	}
}
