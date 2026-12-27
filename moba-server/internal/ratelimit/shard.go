package ratelimit

import (
	"sync"
	"time"
)

const (
	// 缩容重建防抖 低于峰值 50% 且超过冷却期才重建 map 避免峰谷抖动反复分配
	minShrinkPeak      = 64
	shrinkCooldownNano = int64(5 * time.Minute)

	// 本地负向缓存封顶 挡住高频重试打爆 Redis 的同时确保规则热更或手动解封在几秒内生效
	maxNegCacheDuration = 3 * time.Second
)

type cleanable interface {
	cleanupStep(step int, nowNano int64) int
	cleanupAll(nowNano int64) int
}

type shard[K comparable] struct {
	mu      sync.Mutex
	entries map[K]int64
	peakLen int
	peakAt  int64
}

type shardTable[K comparable] struct {
	shards      []shard[K]
	mask        uint64
	maxPerShard int
	hashFn      func(K) uint64
}

// newShardTable 创建无指针泛型分片表 shardCount 必须为 2 的幂次
func newShardTable[K comparable](shardCount, maxPerShard int, hashFn func(K) uint64) *shardTable[K] {
	return &shardTable[K]{
		shards:      make([]shard[K], shardCount),
		mask:        uint64(shardCount - 1),
		maxPerShard: maxPerShard,
		hashFn:      hashFn,
	}
}

func (t *shardTable[K]) allow(key K, nowNano int64, limit int, window time.Duration) Decision {
	sh := &t.shards[t.hashFn(key)&t.mask]

	sh.mu.Lock()
	if sh.entries == nil {
		sh.entries = make(map[K]int64)
	}
	tat, exists := sh.entries[key]
	if !exists && len(sh.entries) >= t.maxPerShard {
		evictMap(sh.entries, nowNano, t.maxPerShard)
	}
	dec, newTAT, write := evalGCRA(nowNano, tat, limit, window)
	if write {
		sh.entries[key] = newTAT
		sh.recordPeak(nowNano)
	}
	sh.mu.Unlock()
	return dec
}

func (t *shardTable[K]) blocked(key K, nowNano int64) (time.Duration, bool) {
	sh := &t.shards[t.hashFn(key)&t.mask]

	sh.mu.Lock()
	if sh.entries == nil {
		sh.mu.Unlock()
		return 0, false
	}
	until, ok := sh.entries[key]
	if ok && until <= nowNano {
		delete(sh.entries, key)
		ok = false
	}
	sh.mu.Unlock()
	if !ok {
		return 0, false
	}
	return time.Duration(until - nowNano), true
}

func (t *shardTable[K]) setBlocked(key K, nowNano int64, retryAfter time.Duration) {
	if retryAfter <= 0 {
		return
	}
	capped := min(retryAfter, maxNegCacheDuration)
	until := nowNano + capped.Nanoseconds()
	sh := &t.shards[t.hashFn(key)&t.mask]

	sh.mu.Lock()
	if sh.entries == nil {
		sh.entries = make(map[K]int64)
	}
	if _, exists := sh.entries[key]; !exists && len(sh.entries) >= t.maxPerShard {
		evictMap(sh.entries, nowNano, t.maxPerShard)
	}
	if prev, exists := sh.entries[key]; !exists || until > prev {
		sh.entries[key] = until
		sh.recordPeak(nowNano)
	}
	sh.mu.Unlock()
}

func (t *shardTable[K]) cleanupStep(step int, nowNano int64) int {
	return t.shards[uint64(step)&t.mask].cleanup(nowNano)
}

func (t *shardTable[K]) cleanupAll(nowNano int64) int {
	removed := 0
	for i := range t.shards {
		removed += t.shards[i].cleanup(nowNano)
	}
	return removed
}

func (s *shard[K]) recordPeak(nowNano int64) {
	n := len(s.entries)
	if n > s.peakLen {
		s.peakLen = n
		s.peakAt = nowNano
	} else if s.peakLen > 0 && n*2 >= s.peakLen {
		s.peakAt = nowNano
	}
}

func (s *shard[K]) cleanup(nowNano int64) int {
	s.mu.Lock()
	if s.entries == nil {
		s.mu.Unlock()
		return 0
	}
	removed := 0
	for k, ts := range s.entries {
		if ts <= nowNano {
			delete(s.entries, k)
			removed++
		}
	}
	cur := len(s.entries)
	switch {
	case cur == 0:
		if s.peakLen < minShrinkPeak || nowNano-s.peakAt >= shrinkCooldownNano {
			s.entries = nil
			s.peakLen = 0
			s.peakAt = 0
		}
	case cur*2 >= s.peakLen:
		// 仍在 50% 高水位之上 刷新最后高位时间 继续复用现有 bucket
		s.peakAt = nowNano
	case s.peakLen >= minShrinkPeak && nowNano-s.peakAt >= shrinkCooldownNano:
		rebuilt := make(map[K]int64, cur)
		for k, ts := range s.entries {
			rebuilt[k] = ts
		}
		s.entries = rebuilt
		s.peakLen = cur
		s.peakAt = nowNano
	}
	s.mu.Unlock()
	return removed
}

func evictMap[K comparable](m map[K]int64, nowNano int64, maxEntries int) {
	for k, ts := range m {
		if ts <= nowNano {
			delete(m, k)
		}
	}
	if len(m) < maxEntries {
		return
	}
	target := max(maxEntries/8, 1)
	deleted := 0
	for k := range m {
		delete(m, k)
		deleted++
		if deleted >= target {
			break
		}
	}
}
