package external

import (
	"net"

	"github.com/2comjie/moba-server/internal/timex"
	"github.com/2comjie/ntool/logx"
	"github.com/redis/go-redis/v9"
	"github.com/spf13/cast"
)

var (
	RedisRegistry *redis.Client
	RedisGame     *redis.Client
)

type RedisConf struct {
	Host        string               `json:"host"`
	Port        int                  `json:"port"`
	Username    string               `json:"username"`
	Password    string               `json:"password"`
	DB          int                  `json:"db"`
	MaxIdle     int                  `json:"max_idle"`
	MaxActive   int                  `json:"max_active"`
	IdleTimeout timex.PrettyDuration `json:"idle_timeout"`
}

func (c RedisConf) NewClient() *redis.Client {
	return redis.NewClient(&redis.Options{
		Addr:            net.JoinHostPort(c.Host, cast.ToString(c.Port)),
		Username:        c.Username,
		Password:        c.Password,
		DB:              c.DB,
		PoolSize:        c.MaxActive,
		MaxActiveConns:  c.MaxActive,
		MaxIdleConns:    c.MaxIdle,
		ConnMaxIdleTime: c.IdleTimeout.Duration(),
	})
}

func GetRedisConf(name string) RedisConf {
	config, ok := redisConf.Load()[name]
	if !ok || config.Host == "" || config.Port < 1 || config.Port > 65535 {
		logx.Fatalf("Redis %q 缺少有效的连接地址", name)
	}
	return config
}
