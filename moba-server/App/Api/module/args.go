package module

import (
	"github.com/labstack/echo/v5"
	"github.com/robfig/cron/v3"
)

type CommonArgs struct {
	Engine      *echo.Echo
	OpenGroup   *echo.Group // 免登录路由组
	ClientGroup *echo.Group // 已登录路由组
	Cron        *cron.Cron
}
