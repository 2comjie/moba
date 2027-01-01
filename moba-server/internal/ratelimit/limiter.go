package ratelimit

import (
	"cmp"
	"context"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/2comjie/moba-server/internal/env"
	"github.com/2comjie/moba-server/internal/timex"
	"github.com/2comjie/ntool/logx"
	"github.com/redis/go-redis/v9"
	"github.com/spf13/cast"
)

type Limiter struct {
	redisEval *redisEvaluator
	keyPrefix string

	mu     sync.Mutex
	tables []cleanable

	ctx    context.Context
	cancel context.CancelFunc
	done   chan struct{}
}

func New(rc redis.UniversalClient) *Limiter {
	ctx, cancel := context.WithCancel(context.Background())
	l := &Limiter{
		redisEval: newRedisEvaluator(rc, 50*time.Millisecond),
		keyPrefix: "moba:" + env.Env + ":rl:",
		ctx:       ctx,
		cancel:    cancel,
		done:      make(chan struct{}),
	}
	go l.cleanupLoop()
	return l
}

func (l *Limiter) Close() {
	l.cancel()
	<-l.done
}

// Compile 为单条路由编译一组限流规则 按本地路由 -> 本地主体 -> Redis 成本顺序自动排序短路
func (l *Limiter) Compile(route string, policies ...Policy) *Checker {
	if route == "" {
		logx.Fatal("empty route")
	}

	sorted := slices.Clone(policies)
	seen := make(map[string]struct{}, len(sorted))
	for _, p := range sorted {
		if !p.Valid() {
			logx.Fatalf("invalid policy route %s policy %+v", route, p)
		}
		if _, dup := seen[p.Name]; dup {
			logx.Fatalf("duplicate policy name route %s name %s", route, p.Name)
		}
		seen[p.Name] = struct{}{}
	}
	slices.SortStableFunc(sorted, func(a, b Policy) int {
		if c := cmp.Compare(policyCostTier(a), policyCostTier(b)); c != 0 {
			return c
		}
		// 同层级优先执行短窗口规则 避免短突发被拒误消耗长窗口额度
		return cmp.Compare(a.Window, b.Window)
	})

	rules := make([]*compiledRule, 0, len(sorted))
	for _, p := range sorted {
		rules = append(rules, l.buildRule(route, p))
	}
	return &Checker{
		route: route,
		rules: rules,
	}
}

func (l *Limiter) buildRule(route string, p Policy) *compiledRule {
	r := &compiledRule{
		policy:    p,
		redisBase: l.keyPrefix + route + ":" + p.Name + ":",
		redisEval: l.redisEval,
	}

	// 按规则维度按需分配状态 避免空分片内存浪费且隔离同路由多窗口规则的 tat
	switch p.By {
	case ByUid:
		r.uidTable = newShardTable[uint64](128, 1024, hashUid)
		l.registerTable(r.uidTable)
		if p.Scope == ScopeRedis {
			r.uidNeg = newShardTable[uint64](128, 1024, hashUid)
			l.registerTable(r.uidNeg)
		}
	case ByDevice, ByIp:
		r.subTable = newShardTable[[2]uint64](32, 2048, hashPair)
		l.registerTable(r.subTable)
		if p.Scope == ScopeRedis {
			r.subNeg = newShardTable[[2]uint64](32, 2048, hashPair)
			l.registerTable(r.subNeg)
		}
	}
	return r
}

func (l *Limiter) registerTable(t cleanable) {
	l.mu.Lock()
	l.tables = append(l.tables, t)
	l.mu.Unlock()
}

func (l *Limiter) cleanupLoop() {
	defer close(l.done)

	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()

	step := 0
	for {
		select {
		case <-l.ctx.Done():
			return
		case <-ticker.C:
			l.cleanupStep(step)
			step++
		}
	}
}

func (l *Limiter) cleanupStep(step int) int {
	l.mu.Lock()
	tables := slices.Clone(l.tables)
	l.mu.Unlock()

	nowNano := timex.MonoNano()
	removed := 0
	for _, t := range tables {
		removed += t.cleanupStep(step, nowNano)
	}
	return removed
}

func (l *Limiter) Cleanup() int {
	l.mu.Lock()
	tables := slices.Clone(l.tables)
	l.mu.Unlock()

	nowNano := timex.MonoNano()
	removed := 0
	for _, t := range tables {
		removed += t.cleanupAll(nowNano)
	}
	return removed
}

type Checker struct {
	route string
	rules []*compiledRule
}

func (c *Checker) Route() string {
	return c.route
}

func (c *Checker) Allow(ctx context.Context, sub Subject) Decision {
	best := Decision{Allowed: true, Result: ResultAllow}
	hasAllowed := false
	var dryRunHit *Decision

	for _, r := range c.rules {
		dec, evaluated := r.eval(ctx, sub)
		if !evaluated {
			continue
		}
		dec.PolicyName = r.policy.Name

		if !dec.Allowed {
			if r.policy.DryRun {
				if dryRunHit == nil {
					hit := dec
					hit.Allowed = true
					hit.Result = ResultDryRunReject
					dryRunHit = &hit
				}
				continue
			}
			if dec.Degraded {
				dec.Result = ResultDegradedReject
			} else {
				dec.Result = ResultReject
			}
			return dec
		}

		if dec.Degraded {
			best.Degraded = true
			best.Result = ResultDegradedAllow
		}
		if !hasAllowed || dec.Remaining < best.Remaining {
			best.PolicyName = dec.PolicyName
			best.Limit = dec.Limit
			best.Remaining = dec.Remaining
			hasAllowed = true
		}
	}

	if dryRunHit != nil {
		return *dryRunHit
	}
	return best
}

type compiledRule struct {
	policy    Policy
	redisBase string
	redisEval *redisEvaluator

	routeTAT atomic.Int64
	routeNeg atomic.Int64
	uidTable *shardTable[uint64]
	uidNeg   *shardTable[uint64]
	subTable *shardTable[[2]uint64]
	subNeg   *shardTable[[2]uint64]
}

func (r *compiledRule) eval(ctx context.Context, sub Subject) (Decision, bool) {
	nowNano := timex.MonoNano()
	switch r.policy.By {
	case ByRoute:
		if r.policy.Scope == ScopeLocal {
			return r.allowRouteLocal(nowNano), true
		}
		return r.allowRouteRedis(ctx, nowNano), true
	case ByUid:
		if sub.Uid == 0 {
			return Decision{}, false
		}
		if r.policy.Scope == ScopeLocal {
			return r.uidTable.allow(sub.Uid, nowNano, r.policy.Limit, r.policy.Window), true
		}
		return r.allowUidRedis(ctx, nowNano, sub.Uid), true
	case ByDevice:
		if sub.DeviceId == "" {
			return Decision{}, false
		}
		return r.allowSubject(ctx, nowNano, byte(ByDevice), sub.DeviceId), true
	case ByIp:
		if sub.Ip == "" {
			return Decision{}, false
		}
		return r.allowSubject(ctx, nowNano, byte(ByIp), sub.Ip), true
	default:
		return Decision{}, false
	}
}

func (r *compiledRule) allowRouteLocal(nowNano int64) Decision {
	for {
		tat := r.routeTAT.Load()
		dec, newTAT, write := evalGCRA(nowNano, tat, r.policy.Limit, r.policy.Window)
		if !write {
			return dec
		}
		if r.routeTAT.CompareAndSwap(tat, newTAT) {
			return dec
		}
	}
}

func (r *compiledRule) allowRouteRedis(ctx context.Context, nowNano int64) Decision {
	if until := r.routeNeg.Load(); until > nowNano {
		return Decision{Allowed: false, Limit: r.policy.Limit, RetryAfter: time.Duration(until - nowNano)}
	}
	if !r.redisEval.ready() {
		dec := r.allowRouteLocal(nowNano)
		dec.Degraded = true
		return dec
	}
	dec, err := r.redisEval.eval(ctx, r.redisBase+"all", r.policy.Limit, r.policy.Window)
	if err != nil {
		dec = r.allowRouteLocal(nowNano)
		dec.Degraded = true
		return dec
	}
	if !dec.Allowed && dec.RetryAfter > 0 {
		until := nowNano + min(dec.RetryAfter, maxNegCacheDuration).Nanoseconds()
		r.routeNeg.Store(until)
	}
	return dec
}

func (r *compiledRule) allowUidRedis(ctx context.Context, nowNano int64, uid uint64) Decision {
	if retryAfter, blocked := r.uidNeg.blocked(uid, nowNano); blocked {
		return Decision{Allowed: false, Limit: r.policy.Limit, RetryAfter: retryAfter}
	}
	if !r.redisEval.ready() {
		dec := r.uidTable.allow(uid, nowNano, r.policy.Limit, r.policy.Window)
		dec.Degraded = true
		return dec
	}
	dec, err := r.redisEval.eval(ctx, r.redisBase+cast.ToString(uid), r.policy.Limit, r.policy.Window)
	if err != nil {
		dec = r.uidTable.allow(uid, nowNano, r.policy.Limit, r.policy.Window)
		dec.Degraded = true
		return dec
	}
	if !dec.Allowed {
		r.uidNeg.setBlocked(uid, nowNano, dec.RetryAfter)
	}
	return dec
}

func (r *compiledRule) allowSubject(ctx context.Context, nowNano int64, kind byte, subject string) Decision {
	key := HashSubject(kind, subject)
	if r.policy.Scope == ScopeLocal {
		return r.subTable.allow(key, nowNano, r.policy.Limit, r.policy.Window)
	}
	if retryAfter, blocked := r.subNeg.blocked(key, nowNano); blocked {
		return Decision{Allowed: false, Limit: r.policy.Limit, RetryAfter: retryAfter}
	}
	if !r.redisEval.ready() {
		dec := r.subTable.allow(key, nowNano, r.policy.Limit, r.policy.Window)
		dec.Degraded = true
		return dec
	}
	dec, err := r.redisEval.eval(ctx, r.redisBase+subject, r.policy.Limit, r.policy.Window)
	if err != nil {
		dec = r.subTable.allow(key, nowNano, r.policy.Limit, r.policy.Window)
		dec.Degraded = true
		return dec
	}
	if !dec.Allowed {
		r.subNeg.setBlocked(key, nowNano, dec.RetryAfter)
	}
	return dec
}

func policyCostTier(p Policy) int {
	if p.Scope == ScopeLocal && p.By == ByRoute {
		return 0
	}
	if p.Scope == ScopeLocal {
		return 1
	}
	return 2
}
