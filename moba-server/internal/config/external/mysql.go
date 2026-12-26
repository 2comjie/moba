package external

import (
	"database/sql"

	"github.com/2comjie/ntool/logx"
	_ "github.com/go-sql-driver/mysql"
)

var MysqlUser *sql.DB

type MysqlConf struct {
	DSN      string `json:"dsn"`
	OpenConn int    `json:"open_conn"`
	IdleConn int    `json:"idle_conn"`
}

func newMysqlClient(name string) *sql.DB {
	config := mysqlConf.Load()[name]
	if config.DSN == "" {
		logx.Fatalf("external.mysql.%s 缺少 DSN", name)
	}
	db, err := sql.Open("mysql", config.DSN)
	if err != nil {
		logx.Fatalf("初始化 external.mysql.%s 失败 error=%v", name, err)
	}
	db.SetMaxOpenConns(config.OpenConn)
	db.SetMaxIdleConns(config.IdleConn)
	return db
}
