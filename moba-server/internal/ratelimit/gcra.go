package ratelimit

import (
	"hash/maphash"
	"time"
)

var (
	// 基准时间提前 1 秒确保启动瞬间的单调纳秒恒大于 0 避免与零值 tat 混淆
	monoEpoch    = time.Now().Add(-time.Second)
	subjectSeed1 = maphash.MakeSeed()
	subjectSeed2 = maphash.MakeSeed()
)

func nowMonoNano() int64 {
	return int64(time.Since(monoEpoch))
}

func HashSubject(kind byte, subject string) [2]uint64 {
	var h1 maphash.Hash
	h1.SetSeed(subjectSeed1)
	_ = h1.WriteByte(kind)
	_, _ = h1.WriteString(subject)

	var h2 maphash.Hash
	h2.SetSeed(subjectSeed2)
	_ = h2.WriteByte(kind)
	_, _ = h2.WriteString(subject)

	return [2]uint64{h1.Sum64(), h2.Sum64()}
}

func hashUid(uid uint64) uint64 {
	h := uid ^ (uid >> 33)
	h *= 0xff51afd7ed558ccd
	h ^= h >> 33
	return h
}

func hashPair(key [2]uint64) uint64 {
	return key[0]
}

func evalGCRA(nowNano, tat int64, limit int, window time.Duration) (Decision, int64, bool) {
	emission := max(window.Nanoseconds()/int64(limit), 1)
	dvt := emission * int64(limit)

	if tat < nowNano {
		tat = nowNano
	}
	newTAT := tat + emission
	allowAt := newTAT - dvt
	if nowNano < allowAt {
		return Decision{
			Allowed:    false,
			Limit:      limit,
			Remaining:  0,
			RetryAfter: time.Duration(allowAt - nowNano),
		}, tat, false
	}

	remaining := max(int((nowNano+dvt-newTAT)/emission), 0)
	return Decision{
		Allowed:   true,
		Limit:     limit,
		Remaining: remaining,
	}, newTAT, true
}
