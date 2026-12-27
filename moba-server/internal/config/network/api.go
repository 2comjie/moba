package network

import (
	"github.com/2comjie/moba-server/internal/timex"
	"github.com/2comjie/nconf"
	"github.com/2comjie/ntool/logx"
)

type Api struct {
	AllowedOrigins []string             `json:"allowed_origins"`
	TrustedProxies []string             `json:"trusted_proxies"`
	MaxBodyBytes   int64                `json:"max_body_bytes"`
	SigningKey     string               `json:"signing_key"`
	AccessTokenTtl timex.PrettyDuration `json:"access_token_ttl"`
	LoginTokenTtl  timex.PrettyDuration `json:"login_token_ttl"`
}

var apiConf nconf.WatchedValue[Api]

func InitApi(center nconf.Config) {
	if err := apiConf.Init(center, "network.api"); err != nil {
		logx.Fatalf("初始化 network.api 失败 err %+v", err)
	}
}

func GetApiConf() Api {
	return apiConf.Load()
}
