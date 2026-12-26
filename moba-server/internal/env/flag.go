package env

import (
	"github.com/2comjie/ntool/flag"
	"github.com/2comjie/ntool/logx"
)

var Env string
var ServerName string
var ServerIndex int
var ConfigFile string

var ExternalHost string
var RpcHost string
var RpcListenAddr string
var ApiListenAddr string
var GateListenAddr string

const (
	Local = "Local"
	Prod  = "Prod"
)

func init() {
	Env = flag.String("Env", "Local")
	ServerName = flag.String("ServerName", "")
	ServerIndex = flag.Int("ServerIndex", -1)
	ConfigFile = flag.String("ConfigFile", "")
	RpcHost = flag.String("RpcHost", "0.0.0.0")
	RpcListenAddr = flag.String("RpcListenAddr", "127.0.0.1:0")
	ApiListenAddr = flag.String("ApiListenAddr", "127.0.0.1:8080")
	GateListenAddr = flag.String("GateListenAddr", "127.0.0.1:7100")

	ExternalHost = flag.String("ExternalHost", "")
	if ExternalHost == "" && Env == Local {
		ExternalHost = "127.0.0.1"
	}

	if ServerName == "" || ServerIndex == -1 {
		logx.Fatalf("ServerName or ServerIndex is empty")
	}
}
