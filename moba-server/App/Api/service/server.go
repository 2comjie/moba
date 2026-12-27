package service

import (
	"context"
	"errors"
	"net"
	"net/http"

	"github.com/2comjie/moba-server/App/Api/account"
	"github.com/2comjie/moba-server/App/Api/module"
	"github.com/2comjie/moba-server/App/Api/reconnect"
	"github.com/2comjie/moba-server/App/Api/version"
	"github.com/2comjie/moba-server/internal/config/external"
	networkConf "github.com/2comjie/moba-server/internal/config/network"
	"github.com/2comjie/moba-server/internal/consts"
	"github.com/2comjie/moba-server/internal/endpoint"
	"github.com/2comjie/moba-server/internal/env"
	"github.com/2comjie/moba-server/internal/httpx"
	"github.com/2comjie/moba-server/internal/ratelimit"
	"github.com/2comjie/moba-server/internal/registry"
	"github.com/2comjie/moba-server/internal/rpc_ins"
	"github.com/2comjie/ntool/logx"
	"github.com/labstack/echo/v5"
	"github.com/robfig/cron/v3"
	"google.golang.org/grpc"
)

type Server struct {
	httpServer   *http.Server
	rpcServer    *grpc.Server
	cron         *cron.Cron
	limiter      *ratelimit.Limiter
	center       *registry.Center
	ep           endpoint.Endpoint
	accountSvr   *account.Server
	versionSvr   *version.Server
	reconnectSvr *reconnect.Server
}

func NewServer() *Server {
	conf := networkConf.GetApiConf()
	engine := httpx.NewEngine(conf)
	signer := httpx.NewTokenSigner(conf.SigningKey, conf.AccessTokenTtl.Duration())

	s := &Server{
		httpServer: &http.Server{Handler: engine},
		rpcServer:  grpc.NewServer(),
		cron:       cron.New(),
		limiter:    ratelimit.New(external.RedisGame),
		center:     registry.New(external.RedisRegistry),
		ep: endpoint.Endpoint{
			Service: consts.ServiceApi,
			Index:   env.ServerIndex,
		},
	}
	rpc_ins.Init(s.center)
	rpc_ins.InitGate()
	s.initModules(engine, signer)
	return s
}

func (s *Server) initModules(engine *echo.Echo, signer *httpx.TokenSigner) {
	args := module.CommonArgs{
		Engine:      engine,
		OpenGroup:   engine.Group("/open", httpx.ClientMiddleware()),
		ClientGroup: engine.Group("/client", httpx.ClientMiddleware(), httpx.PopAuthMiddleware(signer)),
		Cron:        s.cron,
		Limiter:     s.limiter,
		Center:      s.center,
	}
	s.accountSvr = account.NewServer(args, signer)
	s.versionSvr = version.NewServer(args)
	s.reconnectSvr = reconnect.NewServer(args)
}

func (s *Server) Start() {
	httpLis, err := net.Listen("tcp", env.ApiListenAddr)
	if err != nil {
		logx.Fatalf("http listen failed addr %s err %+v", env.ApiListenAddr, err)
	}
	rpcLis, err := net.Listen("tcp", env.RpcListenAddr)
	if err != nil {
		_ = httpLis.Close()
		logx.Fatalf("rpc listen failed addr %s err %+v", env.RpcListenAddr, err)
	}
	if bizErr := s.ep.SetRpcAddr(rpcLis.Addr().(*net.TCPAddr), env.RpcHost); bizErr != nil {
		_ = httpLis.Close()
		_ = rpcLis.Close()
		logx.Fatalf("set rpc addr failed err %+v", bizErr)
	}
	if err := s.center.Register(s.ep); err != nil {
		_ = httpLis.Close()
		_ = rpcLis.Close()
		s.center.Close()
		logx.Fatalf("register failed err %+v", err)
	}

	s.cron.Start()
	go func() {
		if err := s.httpServer.Serve(httpLis); !errors.Is(err, http.ErrServerClosed) {
			logx.Fatalf("http serve exited err %+v", errors.Join(err, s.unregister()))
		}
	}()
	go func() {
		if err := s.rpcServer.Serve(rpcLis); err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			logx.Fatalf("rpc serve exited err %+v", errors.Join(err, s.unregister()))
		}
	}()
	logx.Infof("started http %s rpc %s service %s index %d", httpLis.Addr(), rpcLis.Addr(), s.ep.Service, s.ep.Index)
}

func (s *Server) Shutdown(ctx context.Context) error {
	unregisterErr := s.unregister()
	s.limiter.Close()
	cronDone := s.cron.Stop()
	stopRpc := context.AfterFunc(ctx, s.rpcServer.Stop)
	defer stopRpc()

	httpErr := s.httpServer.Shutdown(ctx)
	s.rpcServer.GracefulStop()

	select {
	case <-cronDone.Done():
		return errors.Join(unregisterErr, httpErr, rpc_ins.Close())
	case <-ctx.Done():
		return errors.Join(unregisterErr, httpErr, rpc_ins.Close(), ctx.Err())
	}
}

func (s *Server) unregister() error {
	err := s.center.UnRegister()
	s.center.Close()
	return err
}
