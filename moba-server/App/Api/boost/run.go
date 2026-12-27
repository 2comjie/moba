package boost

import (
	"context"
	"time"

	"github.com/2comjie/moba-server/App/Api/service"
	"github.com/2comjie/moba-server/internal/boost"
	networkConf "github.com/2comjie/moba-server/internal/config/network"
	versionConf "github.com/2comjie/moba-server/internal/config/version"
	"github.com/2comjie/ntool/logx"
	"github.com/2comjie/ntool/util"
)

func Run() {
	confCenter := boost.Init()
	networkConf.InitApi(confCenter)
	versionConf.Init(confCenter)

	server := service.NewServer()
	server.Start()

	util.WaitUntilSignaled()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := server.Shutdown(ctx); err != nil {
		logx.Errorf("shutdown failed err %+v", err)
	}
}
