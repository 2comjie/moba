package rpc

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"net"
	"sync"

	"github.com/2comjie/moba-server/internal/endpoint"
	"github.com/2comjie/moba-server/internal/registry"
	"github.com/2comjie/ntool/logx"
	"github.com/spf13/cast"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

type cachedConn struct {
	addr string
	conn *grpc.ClientConn
}

type Dialer struct {
	center  *registry.Center
	options []grpc.DialOption

	mu    sync.Mutex
	conns map[string]cachedConn
}

func NewDialer(center *registry.Center, options ...grpc.DialOption) *Dialer {
	if center == nil {
		logx.Fatal("nil registry center")
	}
	if len(options) == 0 {
		options = []grpc.DialOption{grpc.WithTransportCredentials(insecure.NewCredentials())}
	}
	return &Dialer{
		center:  center,
		options: options,
		conns:   make(map[string]cachedConn),
	}
}

func (d *Dialer) To(service string, index int) (*grpc.ClientConn, error) {
	ep, found := d.center.Get(service, index)
	if !found {
		return nil, fmt.Errorf("rpc: node %s:%d not registered", service, index)
	}
	return d.conn(ep)
}

func (d *Dialer) Any(service string) (*grpc.ClientConn, error) {
	nodes := d.center.List(service)
	if len(nodes) == 0 {
		return nil, fmt.Errorf("rpc: no available node for service %s", service)
	}
	return d.conn(nodes[rand.IntN(len(nodes))])
}

// LeastLoad 选择负载最低的节点并返回其 Endpoint 与连接 供选服与建房同时获取目标节点外网地址
func (d *Dialer) LeastLoad(service string) (endpoint.Endpoint, *grpc.ClientConn, error) {
	ep, found := d.center.PickLeastLoad(service)
	if !found {
		return endpoint.Endpoint{}, nil, fmt.Errorf("rpc: no available node for service %s", service)
	}
	conn, err := d.conn(ep)
	if err != nil {
		return endpoint.Endpoint{}, nil, err
	}
	return ep, conn, nil
}

func (d *Dialer) List(service string) []endpoint.Endpoint {
	return d.center.List(service)
}

func (d *Dialer) conn(ep endpoint.Endpoint) (*grpc.ClientConn, error) {
	nodeKey := fmt.Sprintf("%s:%d", ep.Service, ep.Index)
	addr := net.JoinHostPort(ep.RpcHost, cast.ToString(ep.RpcPort))

	var staleConn *grpc.ClientConn
	defer func() {
		if staleConn != nil {
			_ = staleConn.Close()
		}
	}()

	d.mu.Lock()
	defer d.mu.Unlock()

	if d.conns == nil {
		return nil, errors.New("rpc: dialer closed")
	}

	if cached, ok := d.conns[nodeKey]; ok {
		if cached.addr == addr {
			return cached.conn, nil
		}
		// 节点重启后随机端口变化 淘汰并延后到锁外关闭旧连接防止泄漏
		staleConn = cached.conn
		delete(d.conns, nodeKey)
	}

	conn, err := grpc.NewClient(addr, d.options...)
	if err != nil {
		return nil, err
	}
	d.conns[nodeKey] = cachedConn{addr: addr, conn: conn}
	return conn, nil
}

func (d *Dialer) Close() error {
	d.mu.Lock()
	conns := d.conns
	d.conns = nil
	d.mu.Unlock()

	var err error
	for _, item := range conns {
		err = errors.Join(err, item.conn.Close())
	}
	return err
}
