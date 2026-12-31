package asynqx

import (
	"github.com/hibiken/asynq"
	"github.com/redis/go-redis/v9"
)

// RedisOpt returns the Asynq connection options for the server and
// identity of a go-redis client, typically rdb.Options() of the client
// built from REDIS_URL. Asynq opens its own connections, so the ACL user
// must be passed explicitly: without Username, Asynq authenticates with the
// password alone, which Redis treats as a login as the default user.
func RedisOpt(o *redis.Options) asynq.RedisClientOpt {
	return asynq.RedisClientOpt{
		Network:   o.Network,
		Addr:      o.Addr,
		Username:  o.Username,
		Password:  o.Password,
		DB:        o.DB,
		TLSConfig: o.TLSConfig,
	}
}
