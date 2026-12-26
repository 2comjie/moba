package external

import (
	"github.com/2comjie/nconf"
	"github.com/2comjie/ntool/logx"
)

var loggerConf nconf.WatchedValue[LoggerConf]
var redisConf nconf.WatchedValue[map[string]RedisConf]
var mysqlConf nconf.WatchedValue[map[string]MysqlConf]

func Init(center nconf.Config) {
	err := loggerConf.Init(center, "external.logger")
	if err != nil {
		logx.Fatalf("初始化 external.logger 失败 error=%v", err)
	}
	err = redisConf.Init(center, "external.redis")
	if err != nil {
		logx.Fatalf("初始化 external.redis 失败 error=%v", err)
	}
	err = mysqlConf.Init(center, "external.mysql")
	if err != nil {
		logx.Fatalf("初始化 external.mysql 失败 error=%v", err)
	}

	RedisRegistry = GetRedisConf("registry").NewClient()
	RedisGame = GetRedisConf("game").NewClient()
	MysqlUser = newMysqlClient("account")
}
