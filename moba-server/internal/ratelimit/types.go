package ratelimit

import "time"

type Scope uint8

const (
	ScopeLocal Scope = 1
	ScopeRedis Scope = 2
)

func (s Scope) Valid() bool {
	return s == ScopeLocal || s == ScopeRedis
}

func (s Scope) String() string {
	switch s {
	case ScopeLocal:
		return "local"
	case ScopeRedis:
		return "redis"
	default:
		return "unknown"
	}
}

type By uint8

const (
	ByRoute  By = 1
	ByUid    By = 2
	ByDevice By = 3
	ByIp     By = 4
)

func (b By) Valid() bool {
	return b >= ByRoute && b <= ByIp
}

func (b By) String() string {
	switch b {
	case ByRoute:
		return "route"
	case ByUid:
		return "uid"
	case ByDevice:
		return "device"
	case ByIp:
		return "ip"
	default:
		return "unknown"
	}
}

type Result uint8

const (
	ResultAllow          Result = 1
	ResultReject         Result = 2
	ResultDryRunReject   Result = 3
	ResultDegradedAllow  Result = 4
	ResultDegradedReject Result = 5
)

func (r Result) Valid() bool {
	return r >= ResultAllow && r <= ResultDegradedReject
}

func (r Result) String() string {
	switch r {
	case ResultAllow:
		return "allow"
	case ResultReject:
		return "reject"
	case ResultDryRunReject:
		return "dry_run_reject"
	case ResultDegradedAllow:
		return "degraded_allow"
	case ResultDegradedReject:
		return "degraded_reject"
	default:
		return "unknown"
	}
}

// Policy 描述单条限流规则 在 Window 窗口内允许最多 Limit 次请求（GCRA 平滑速率 突发上限等于 Limit）
type Policy struct {
	Name   string
	Scope  Scope
	By     By
	Limit  int
	Window time.Duration
	DryRun bool
}

func (p Policy) Valid() bool {
	return p.Name != "" && p.Scope.Valid() && p.By.Valid() && p.Limit > 0 && p.Window > 0
}

type Subject struct {
	Uid      uint64
	DeviceId string
	Ip       string
}

type Decision struct {
	Allowed    bool
	Result     Result
	PolicyName string
	Limit      int
	Remaining  int
	RetryAfter time.Duration
	Degraded   bool
}
