package version

import (
	"context"
	"time"

	"github.com/2comjie/moba-server/App/Api/module"
	versionConf "github.com/2comjie/moba-server/internal/config/version"
	"github.com/2comjie/moba-server/internal/httpx"
	"github.com/2comjie/moba-server/internal/ratelimit"
	"github.com/2comjie/ntool/errorx"
	"github.com/2comjie/ntool/logx"
)

type Server struct{}

func NewServer(args module.CommonArgs) *Server {
	if args.Limiter == nil {
		logx.Fatal("nil limiter")
	}
	s := &Server{}
	s.initRouter(args)
	return s
}

func (s *Server) initRouter(args module.CommonArgs) {
	check := args.Limiter.Compile("/open/version",
		ratelimit.Policy{Name: "route", Scope: ratelimit.ScopeLocal, By: ratelimit.ByRoute, Limit: 3000, Window: time.Second},
		ratelimit.Policy{Name: "ip_burst", Scope: ratelimit.ScopeLocal, By: ratelimit.ByIp, Limit: 10, Window: time.Second},
	)
	httpx.Post(args.OpenGroup, "/version", s.GetVersion, httpx.RateLimitMiddleware(check))
}

func (s *Server) GetVersion(ctx context.Context, _ *GetVersionReq) (*GetVersionRsp, errorx.IErr) {
	hdr := httpx.GetHeader(ctx)
	conf := versionConf.Get()

	now := time.Now()
	zone, offsetSec := now.Zone()
	rsp := &GetVersionRsp{
		ServerTimeSec:      now.Unix(),
		ServerTimeZone:     zone,
		ServerUtcOffsetMin: int32(offsetSec / 60),
		InDebugWhiteList:   conf.InDebugWhiteList(hdr.DeviceId, 0),
		NewApiAddress:      conf.ReviewApiAddress(hdr.Platform, hdr.AppVersion, hdr.DeviceId, 0),
	}

	if blocked, msg := conf.IsMaintenanceBlocked(hdr.Platform, hdr.DeviceId, 0); blocked {
		rsp.Maintain = true
		rsp.MaintainMsg = msg
		return rsp, nil
	}

	rsp.LatestCodeVersion, rsp.CodeForceUpdate = conf.CheckCodeVersion(hdr.Platform, hdr.AppVersion)
	rsp.LatestResVersion, rsp.LatestResAddress = conf.SelectResource(hdr.Platform, hdr.AppVersion)
	return rsp, nil
}
