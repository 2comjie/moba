package timex

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/spf13/cast"
)

// 基准时间提前 1 秒确保启动瞬间的单调纳秒恒大于 0 避免与零值状态混淆
var monoEpoch = time.Now().Add(-time.Second)

func MonoNano() int64 {
	return time.Since(monoEpoch).Nanoseconds()
}

type PrettyTime string

type PrettyDuration string

func (pt PrettyTime) Time() time.Time {
	t, err := parseTime(strings.TrimSpace(string(pt)))
	if err != nil {
		panic(err)
	}
	return t
}

func (pd PrettyDuration) Duration() time.Duration {
	d, err := parseDuration(strings.TrimSpace(string(pd)))
	if err != nil {
		panic(err)
	}
	return d
}

func parseTime(raw string) (time.Time, error) {
	if raw == "" {
		return time.Time{}, nil
	}
	if t, err := time.Parse(time.RFC3339Nano, raw); err == nil {
		return t, nil
	}
	// 无时区字面量按服务端本地时区解析 避免 time.Parse 默认落到 UTC 导致偏移
	if t, err := time.ParseInLocation(time.DateTime, raw, time.Local); err == nil {
		return t, nil
	}
	if t, err := time.ParseInLocation(time.DateOnly, raw, time.Local); err == nil {
		return t, nil
	}
	return time.Time{}, fmt.Errorf("timex: invalid time %q", raw)
}

func parseDuration(raw string) (time.Duration, error) {
	if raw == "" {
		return 0, nil
	}
	if !strings.ContainsRune(raw, 'd') {
		d, err := time.ParseDuration(raw)
		if err != nil {
			return 0, fmt.Errorf("invalid duration %q: %w", raw, err)
		}
		return d, nil
	}

	sign := int64(1)
	body := raw
	if strings.HasPrefix(body, "-") {
		sign = -1
		body = body[1:]
	} else if strings.HasPrefix(body, "+") {
		body = body[1:]
	}

	daysPart, rest, _ := strings.Cut(body, "d")
	days, err := cast.ToInt64E(daysPart)
	if err != nil || strings.ContainsRune(daysPart, '.') || days < 0 || days > math.MaxInt64/int64(24*time.Hour) {
		return 0, fmt.Errorf("invalid duration %q", raw)
	}

	total := time.Duration(days) * 24 * time.Hour
	if rest != "" {
		if strings.HasPrefix(rest, "-") || strings.HasPrefix(rest, "+") {
			return 0, fmt.Errorf("invalid duration %q", raw)
		}
		rem, err := time.ParseDuration(rest)
		if err != nil || rem < 0 || int64(rem) > math.MaxInt64-int64(total) {
			return 0, fmt.Errorf("invalid duration %q", raw)
		}
		total += rem
	}
	return time.Duration(sign) * total, nil
}
