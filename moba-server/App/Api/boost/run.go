package boost

import (
	"context"
	"time"

	"github.com/2comjie/moba-server/App/Api/service"
	"github.com/2comjie/moba-server/internal/boost"
	networkConf "github.com/2comjie/moba-server/internal/config/network"
	"github.com/2comjie/ntool/logx"
	"github.com/2comjie/ntool/util"
)

func Run() {
	confCenter := boost.Init()
	networkConf.InitApi(confCenter)

	server := service.NewServer()
	server.Start()

	util.WaitUntilSignaled()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := server.Shutdown(ctx); err != nil {
		logx.Errorf("api shutdown failed err=%v", err)
	}
}
