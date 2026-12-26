package rpc

import (
	"testing"
	"time"

	"github.com/2comjie/moba-server/internal/consts"
	"github.com/2comjie/moba-server/internal/endpoint"
	"github.com/2comjie/moba-server/internal/registry"
	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"google.golang.org/grpc/connectivity"
)

func TestDialerReplacesStaleConnWhenNodePortChanges(t *testing.T) {
	mr := miniredis.RunT(t)
	newRC := func() *redis.Client {
		rc := redis.NewClient(&redis.Options{Addr: mr.Addr()})
		t.Cleanup(func() { _ = rc.Close() })
		return rc
	}

	provider := registry.New(newRC())
	defer provider.Close()

	ep := endpoint.Endpoint{
		Service: consts.ServiceGame,
		Index:   0,
		RpcHost: "127.0.0.1",
		RpcPort: 31001,
		Load:    3,
	}
	if err := provider.Register(ep); err != nil {
		t.Fatal(err)
	}

	consumerCenter := registry.New(newRC())
	defer consumerCenter.Close()

	dialer := NewDialer(consumerCenter)
	defer func() { _ = dialer.Close() }()

	conn1, err := dialer.To(consts.ServiceGame, 0)
	if err != nil {
		t.Fatalf("Dialer.To failed: %v", err)
	}
	connSame, err := dialer.To(consts.ServiceGame, 0)
	if err != nil || connSame != conn1 {
		t.Fatalf("expected cached connection reuse, err=%v", err)
	}

	// 模拟节点更新为新随机端口 验证旧连接被自动关闭且返回新连接
	ep.RpcPort = 31002
	if err := provider.Register(ep); err != nil {
		t.Fatal(err)
	}

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		got, _ := consumerCenter.Get(consts.ServiceGame, 0)
		if got.RpcPort == 31002 {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}

	pickedEp, conn2, err := dialer.LeastLoad(consts.ServiceGame)
	if err != nil {
		t.Fatalf("Dialer.LeastLoad failed: %v", err)
	}
	if pickedEp.RpcPort != 31002 || conn2 == conn1 {
		t.Fatalf("expected new conn on port 31002, picked=%+v sameConn=%v", pickedEp, conn2 == conn1)
	}
	if conn1.GetState() != connectivity.Shutdown {
		t.Fatalf("expected stale conn1 to be closed (Shutdown), got state=%v", conn1.GetState())
	}
}
