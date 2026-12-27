package module

import (
	"github.com/2comjie/moba-server/internal/ratelimit"
	"github.com/2comjie/moba-server/internal/registry"
	"github.com/labstack/echo/v5"
	"github.com/robfig/cron/v3"
)

type CommonArgs struct {
	Engine      *echo.Echo
	OpenGroup   *echo.Group // 免登录路由组
	ClientGroup *echo.Group // 已登录路由组
	Cron        *cron.Cron
	Limiter     *ratelimit.Limiter
	Center      *registry.Center
}
