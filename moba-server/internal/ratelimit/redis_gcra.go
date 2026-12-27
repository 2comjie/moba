package ratelimit

import (
	"context"
	_ "embed"
	"fmt"
	"sync/atomic"
	"time"

	"github.com/2comjie/moba-server/internal/timex"
	"github.com/2comjie/ntool/logx"
	"github.com/2comjie/ntool/logx/logdef"
	"github.com/redis/go-redis/v9"
)

//go:embed gcra.lua
var gcraLuaSource string

var gcraScript = redis.NewScript(gcraLuaSource)

type redisEvaluator struct {
	client     redis.UniversalClient
	timeout    time.Duration
	lastErrLog atomic.Int64
}

func newRedisEvaluator(client redis.UniversalClient, timeout time.Duration) *redisEvaluator {
	if timeout <= 0 {
		timeout = 50 * time.Millisecond
	}
	return &redisEvaluator{
		client:  client,
		timeout: timeout,
	}
}

func (r *redisEvaluator) ready() bool {
	return r != nil && r.client != nil
}

// eval 对单个 Redis Key 执行原子 GCRA 判定 失败时按 5 秒限频告警并返回错误供上层降级
func (r *redisEvaluator) eval(ctx context.Context, redisKey string, limit int, window time.Duration) (Decision, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	callCtx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()

	windowUs := max(window.Microseconds(), 1)
	res, err := gcraScript.Run(callCtx, r.client, []string{redisKey}, windowUs, limit).Int64Slice()
	if err != nil {
		r.logRedisError(err, redisKey)
		return Decision{}, err
	}
	if len(res) < 3 {
		err = fmt.Errorf("unexpected gcra lua result length: %d", len(res))
		r.logRedisError(err, redisKey)
		return Decision{}, err
	}

	return Decision{
		Allowed:    res[0] == 1,
		Limit:      limit,
		Remaining:  int(res[1]),
		RetryAfter: time.Duration(res[2]) * time.Microsecond,
	}, nil
}

func (r *redisEvaluator) logRedisError(err error, redisKey string) {
	now := timex.MonoNano()
	prev := r.lastErrLog.Load()
	if now-prev < int64(5*time.Second) {
		return
	}
	if !r.lastErrLog.CompareAndSwap(prev, now) {
		return
	}
	logx.WithFields(logdef.Fields{
		"module":    "rate-limit",
		"component": "redis_gcra",
		"key":       redisKey,
	}).WithError(err).Warn("Redis 限流执行异常 已降级到本地限流")
}
