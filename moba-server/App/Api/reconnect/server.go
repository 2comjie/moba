package reconnect

import (
	"context"
	"time"

	"github.com/2comjie/moba-server/App/Api/module"
	"github.com/2comjie/moba-server/internal/config/external"
	versionConf "github.com/2comjie/moba-server/internal/config/version"
	"github.com/2comjie/moba-server/internal/consts"
	"github.com/2comjie/moba-server/internal/errcode"
	"github.com/2comjie/moba-server/internal/gate"
	"github.com/2comjie/moba-server/internal/httpx"
	"github.com/2comjie/moba-server/internal/registry"
	"github.com/2comjie/ntool/errorx"
	"github.com/2comjie/ntool/logx"
	"github.com/2comjie/ntool/logx/logdef"
)

type Server struct {
	center      *registry.Center
	ticketStore *gate.TicketStore
}

func NewServer(args module.CommonArgs) *Server {
	if args.Center == nil {
		logx.Fatal("nil registry center")
	}

	s := &Server{
		center:      args.Center,
		ticketStore: gate.NewTicketStore(external.RedisGame),
	}
	s.initRouter(args)
	return s
}

func (s *Server) initRouter(args module.CommonArgs) {
	clientGroup := args.ClientGroup.Group("/reconnect")
	httpx.AuthedPost(clientGroup, "/info", s.GetReconnectInfo)
}

func (s *Server) GetReconnectInfo(ctx context.Context, uid uint64, _ *GetReconnectInfoReq) (*GetReconnectInfoRsp, errorx.IErr) {
	hdr := httpx.GetHeader(ctx)
	if blocked, msg := versionConf.Get().IsMaintenanceBlocked(hdr.Platform, hdr.DeviceId, uid); blocked {
		if msg != "" {
			return nil, errcode.ErrMaintenance.WithMsg(msg)
		}
		return nil, errcode.ErrMaintenance
	}

	gateEp, ok := s.center.PickLeastLoad(consts.ServiceGate)
	if !ok || gateEp.ExternalHost == "" || gateEp.NetTcpPort <= 0 {
		return nil, errcode.ErrUnavailable.WithMsg("暂无可用网关")
	}

	ticket, bizErr := s.ticketStore.Issue(ctx, uid, gateEp.Index)
	if bizErr != nil {
		return nil, bizErr
	}

	rsp := &GetReconnectInfoRsp{
		ServerTimeSec: time.Now().Unix(),
		State:         StateIdle,
		GateInfo: &GateInfo{
			Host:   gateEp.ExternalHost,
			Port:   gateEp.NetTcpPort,
			Ticket: ticket,
		},
	}
	httpx.Log(ctx).WithFields(logdef.Fields{
		"state":    rsp.State,
		"gate_idx": gateEp.Index,
	}).Info("reconnect info ok")
	return rsp, nil
}
