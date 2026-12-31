package asynqx_test

import (
	"testing"

	"github.com/redis/go-redis/v9"

	"github.com/recess/shared/asynqx"
)

func TestRedisOpt_CarriesTheACLUser(t *testing.T) {
	o, err := redis.ParseURL("redis://game-server:s3cret@redis:6380/2")
	if err != nil {
		t.Fatal(err)
	}
	got := asynqx.RedisOpt(o)
	if got.Addr != "redis:6380" || got.Username != "game-server" || got.Password != "s3cret" || got.DB != 2 {
		t.Fatalf("RedisOpt = %+v, want addr redis:6380, user game-server, its password, db 2", got)
	}
}

func TestRedisOpt_PasswordOnlyURL(t *testing.T) {
	o, err := redis.ParseURL("redis://:s3cret@redis:6379")
	if err != nil {
		t.Fatal(err)
	}
	got := asynqx.RedisOpt(o)
	if got.Username != "" || got.Password != "s3cret" || got.Addr != "redis:6379" {
		t.Fatalf("RedisOpt = %+v", got)
	}
}
