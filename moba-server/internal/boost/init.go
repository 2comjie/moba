package boost

import (
	"path/filepath"

	"github.com/2comjie/moba-server/conf"
	"github.com/2comjie/moba-server/internal/config/external"
	"github.com/2comjie/moba-server/internal/env"
	"github.com/2comjie/nconf"
	"github.com/2comjie/nconf/embedfs"
	"github.com/2comjie/nconf/file"
	"github.com/2comjie/ntool/logx"
	"github.com/2comjie/ntool/util"
)

func Init() nconf.Config {
	env.MustValidate()

	center, err := NewConfigCenter()
	if err != nil {
		logx.Fatalf("初始化配置中心失败 error=%v", err)
	}
	external.Init(center)
	return center
}

func NewConfigCenter() (nconf.Config, error) {
	var source nconf.Source
	if env.Env == env.Prod {
		source = embedfs.NewSource(conf.Prod, env.Env)
	} else {
		rootDir, err := util.GetModuleRootDir()
		if err != nil {
			return nil, err
		}
		source = file.NewSource(filepath.Join(rootDir, "conf", env.Env))
	}

	sources := []nconf.Source{source}
	if env.ConfigFile != "" {
		sources = append(sources, file.NewSource(env.ConfigFile))
	}

	center := nconf.New(nconf.WithSource(sources...))
	if err := center.Load(); err != nil {
		return nil, err
	}
	return center, nil
}
