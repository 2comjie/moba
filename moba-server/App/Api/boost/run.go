package boost

import (
	"github.com/2comjie/moba-server/internal/boost"
	networkConf "github.com/2comjie/moba-server/internal/config/network"
)

func Run() {
	boost.Init()
	confCenter := boost.Init()
	networkConf.InitApi(confCenter)

	// 创建服务

}
