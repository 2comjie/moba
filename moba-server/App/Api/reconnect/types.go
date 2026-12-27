package reconnect

type State int32

const (
	StateIdle     State = 0
	StateTeam     State = 1
	StateMatching State = 2
	StateBattle   State = 3
)

type GetReconnectInfoReq struct{}

type GetReconnectInfoRsp struct {
	ServerTimeSec int64     `json:"server_time_sec"`
	State         State     `json:"state"`
	GateInfo      *GateInfo `json:"gate_info"`
}

type GateInfo struct {
	Host   string `json:"host"`
	Port   int    `json:"port"`
	Ticket string `json:"ticket"`
}
