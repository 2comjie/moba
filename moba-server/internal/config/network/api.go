package network

import (
	"github.com/2comjie/nconf"
	"github.com/2comjie/ntool/logx"
)

type Api struct {
	AllowedOrigins    []string `json:"allowed_origins"`
	TrustedProxies    []string `json:"trusted_proxies"`
	MaxBodyBytes      int64    `json:"max_body_bytes"`
	SigningKey        string   `json:"signing_key"`
	AccessTokenTtlSec int64    `json:"access_token_ttl_sec"`
	LoginTokenTtlSec  int64    `json:"login_token_ttl_sec"`
}

var apiConf nconf.WatchedValue[Api]

func InitApi(center nconf.Config) {
	if err := apiConf.Init(center, "network.api"); err != nil {
		logx.Fatalf("初始化 network.api 失败 error=%v", err)
	}
}

func GetApiConf() Api {
	return apiConf.Load()
}
