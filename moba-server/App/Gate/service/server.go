package service

import (
	"context"
	"crypto/tls"
	"errors"
	"net"

	"github.com/2comjie/moba-server/App/Gate/session"
	"github.com/2comjie/moba-server/internal/config/external"
	networkConf "github.com/2comjie/moba-server/internal/config/network"
	"github.com/2comjie/moba-server/internal/consts"
	"github.com/2comjie/moba-server/internal/endpoint"
	"github.com/2comjie/moba-server/internal/env"
	"github.com/2comjie/moba-server/internal/gate"
	"github.com/2comjie/moba-server/internal/registry"
	packetpb "github.com/2comjie/moba-server/pb/packet"
	gatepb "github.com/2comjie/moba-server/pb/rpc/gate"
	"github.com/2comjie/nnet"
	"github.com/2comjie/ntool/errorx"
	"github.com/2comjie/ntool/logx"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/proto"
)

type RouteHandler func(ctx context.Context, uid uint64, req *packetpb.Req) (proto.Message, errorx.IErr)

type Server struct {
	gatepb.UnimplementedGateServer

	loop      nnet.EventLoop
	rpcServer *grpc.Server
	center    *registry.Center
	sessions  *session.Manager
	ep        endpoint.Endpoint
	tickets   *gate.TicketStore
	routes    map[uint32]RouteHandler
	serveDone chan struct{}
}

func NewServer() *Server {
	conf := networkConf.GetGateConf()
	s := &Server{
		rpcServer: grpc.NewServer(),
		sessions:  session.NewManager(env.ServerIndex, conf, external.RedisGame),
		ep: endpoint.Endpoint{
			Service:      consts.ServiceGate,
			Index:        env.ServerIndex,
			ExternalHost: env.ExternalHost,
		},
		tickets: gate.NewTicketStore(external.RedisGame),
		routes:  make(map[uint32]RouteHandler),
	}

	opts := []nnet.Option{
		nnet.WithOnConnect(s.onConnect),
	}
	if readTimeout := conf.ReadTimeout.Duration(); readTimeout > 0 {
		opts = append(opts, nnet.WithReadTimeout(readTimeout))
	}
	if writeTimeout := conf.WriteTimeout.Duration(); writeTimeout > 0 {
		opts = append(opts, nnet.WithWriteTimeout(writeTimeout))
	}
	if tlsConf := loadTlsConfig(conf.Tls); tlsConf != nil {
		opts = append(opts, nnet.WithTLSConfig(tlsConf))
	}

	loop, err := nnet.NewEventLoop(s.onRequest, opts...)
	if err != nil {
		logx.Fatalf("init gate event loop failed err %+v", err)
	}
	s.loop = loop
	s.center = registry.New(external.RedisRegistry)
	gatepb.RegisterGateServer(s.rpcServer, s)
	return s
}

func loadTlsConfig(cfg networkConf.Tls) *tls.Config {
	if cfg.CertFile == "" && cfg.KeyFile == "" {
		return nil
	}
	if cfg.CertFile == "" || cfg.KeyFile == "" {
		logx.Fatal("gate tls cert_file and key_file must both be set or both empty")
	}
	cert, err := tls.LoadX509KeyPair(cfg.CertFile, cfg.KeyFile)
	if err != nil {
		logx.Fatalf("load tls key pair failed err %+v", err)
	}
	return &tls.Config{
		MinVersion:   tls.VersionTLS12,
		Certificates: []tls.Certificate{cert},
	}
}

func (s *Server) Start() {
	if s.ep.ExternalHost == "" {
		logx.Fatal("external host is required for gate")
	}
	tcpLis, err := net.Listen("tcp", env.GateListenAddr)
	if err != nil {
		logx.Fatalf("gate listen failed addr %s err %+v", env.GateListenAddr, err)
	}
	rpcLis, err := net.Listen("tcp", env.RpcListenAddr)
	if err != nil {
		_ = tcpLis.Close()
		logx.Fatalf("rpc listen failed addr %s err %+v", env.RpcListenAddr, err)
	}
	if bizErr := s.ep.SetRpcAddr(rpcLis.Addr().(*net.TCPAddr), env.RpcHost); bizErr != nil {
		_ = tcpLis.Close()
		_ = rpcLis.Close()
		logx.Fatalf("set rpc addr failed err %+v", bizErr)
	}
	s.ep.NetTcpPort = tcpLis.Addr().(*net.TCPAddr).Port
	s.center.SetLoadFunc(s.sessions.Count)
	if err := s.center.Register(s.ep); err != nil {
		_ = tcpLis.Close()
		_ = rpcLis.Close()
		s.center.Close()
		logx.Fatalf("register gate failed err %+v", err)
	}

	s.sessions.Start()
	s.serveDone = make(chan struct{})
	go func() {
		defer close(s.serveDone)
		if err := s.loop.Serve(tcpLis); err != nil {
			logx.Fatalf("gate serve exited err %+v", errors.Join(err, s.unregister()))
		}
	}()
	go func() {
		if err := s.rpcServer.Serve(rpcLis); err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			logx.Fatalf("rpc serve exited err %+v", errors.Join(err, s.unregister()))
		}
	}()
	logx.Infof("started tcp %s rpc %s service %s index %d", tcpLis.Addr(), rpcLis.Addr(), s.ep.Service, s.ep.Index)
}

func (s *Server) Shutdown(ctx context.Context) error {
	unregisterErr := s.unregister()

	stopRpc := context.AfterFunc(ctx, s.rpcServer.Stop)
	defer stopRpc()
	s.rpcServer.GracefulStop()

	s.sessions.Close()

	shutdownErr := s.loop.Shutdown(ctx)
	if s.serveDone != nil {
		select {
		case <-s.serveDone:
		case <-ctx.Done():
			return errors.Join(unregisterErr, shutdownErr, ctx.Err())
		}
	}
	return errors.Join(unregisterErr, shutdownErr)
}

func (s *Server) unregister() error {
	err := s.center.UnRegister()
	s.center.Close()
	return err
}
