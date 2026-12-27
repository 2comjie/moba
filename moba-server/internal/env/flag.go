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
var GameListenAddr string

const (
	Local = "Local"
	Prod  = "Prod"
)

func init() {
	Env = flag.String("Env", Local)
	ServerName = flag.String("ServerName", "")
	ServerIndex = flag.Int("ServerIndex", -1)
	ConfigFile = flag.String("ConfigFile", "")
	RpcHost = flag.String("RpcHost", "0.0.0.0")
	RpcListenAddr = flag.String("RpcListenAddr", "127.0.0.1:0")
	ApiListenAddr = flag.String("ApiListenAddr", "127.0.0.1:8080")
	GateListenAddr = flag.String("GateListenAddr", "127.0.0.1:7100")
	GameListenAddr = flag.String("GameListenAddr", "127.0.0.1:7200")

	ExternalHost = flag.String("ExternalHost", "")
	if ExternalHost == "" && Env == Local {
		ExternalHost = "127.0.0.1"
	}
}

func MustValidate() {
	if ServerName == "" || ServerIndex < 0 {
		logx.Fatalf("env: ServerName or ServerIndex is invalid (name=%q index=%d)", ServerName, ServerIndex)
	}
}

func IsOnline() bool {
	return Env == Prod
}
