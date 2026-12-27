package network

import (
	"github.com/2comjie/moba-server/internal/timex"
	"github.com/2comjie/nconf"
	"github.com/2comjie/ntool/logx"
)

type Gate struct {
	Tls            Tls                  `json:"tls"`
	MaxConn        int                  `json:"max_conn"`
	SendQueueSize  int                  `json:"send_queue_size"`
	ReadTimeout    timex.PrettyDuration `json:"read_timeout"`
	WriteTimeout   timex.PrettyDuration `json:"write_timeout"`
	UnboundTimeout timex.PrettyDuration `json:"unbound_timeout"`
	IdleTimeout    timex.PrettyDuration `json:"idle_timeout"`
}

type Tls struct {
	CertFile string `json:"cert_file"`
	KeyFile  string `json:"key_file"`
}

var gateConf nconf.WatchedValue[Gate]

func InitGate(center nconf.Config) {
	if err := gateConf.Init(center, "network.gate"); err != nil {
		logx.Fatalf("初始化 network.gate 失败 err %+v", err)
	}
}

func GetGateConf() Gate {
	return gateConf.Load()
}
