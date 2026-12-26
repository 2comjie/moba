package gate

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/2comjie/moba-server/internal/consts"
	"github.com/2comjie/moba-server/internal/endpoint"
	"github.com/2comjie/moba-server/internal/errcode"
	"github.com/2comjie/moba-server/internal/registry"
	"github.com/2comjie/moba-server/internal/rpc"
	packetpb "github.com/2comjie/moba-server/pb/packet"
	gatepb "github.com/2comjie/moba-server/pb/rpc/gate"
	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func newTestRedis(t *testing.T, mr *miniredis.Miniredis) *redis.Client {
	t.Helper()
	rc := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rc.Close() })
	return rc
}

func waitCondition(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(15 * time.Millisecond)
	}
	t.Fatal("condition not met before timeout")
}

func TestTicketStoreIssueConsumeAndIsolation(t *testing.T) {
	mr := miniredis.RunT(t)
	store := NewTicketStore(newTestRedis(t, mr))
	ctx := context.Background()

	if _, err := store.Issue(ctx, 0, 0); !errors.Is(err, errcode.ErrInvalidParam) {
		t.Fatalf("expected ErrInvalidParam for uid=0, got=%v", err)
	}
	if _, err := store.Consume(ctx, 0, "short"); !errors.Is(err, errcode.ErrInvalidParam) {
		t.Fatalf("expected ErrInvalidParam for malformed ticket, got=%v", err)
	}

	tk, err := store.Issue(ctx, 10086, 0)
	if err != nil {
		t.Fatalf("Issue failed: %v", err)
	}

	// 跨网关节点编号消费必须拒绝 且不能消耗原网关节点下的有效票据
	if _, err := store.Consume(ctx, 1, tk); !errors.Is(err, errcode.ErrInvalidTicket) {
		t.Fatalf("expected ErrInvalidTicket on wrong gateIdx, got=%v", err)
	}

	uid, err := store.Consume(ctx, 0, tk)
	if err != nil || uid != 10086 {
		t.Fatalf("Consume failed: uid=%d err=%v", uid, err)
	}

	// GETDEL 一次性消费 重放同一票据必须拒绝
	if _, err := store.Consume(ctx, 0, tk); !errors.Is(err, errcode.ErrInvalidTicket) {
		t.Fatalf("expected ErrInvalidTicket on replay, got=%v", err)
	}
}

func TestBinderRenewUnbindAndLocatorCacheInvalidation(t *testing.T) {
	mr := miniredis.RunT(t)
	ctx := context.Background()

	binder := NewBinder(newTestRedis(t, mr))
	locator := NewLocator(newTestRedis(t, mr))
	defer locator.Close()

	const uidCached = uint64(20001)
	routeInitial := Route{GateIndex: 0, InstanceId: "gate-0", Token: "tok-initial"}
	if err := binder.Bind(ctx, uidCached, routeInitial); err != nil {
		t.Fatalf("Bind initial failed: %v", err)
	}

	got, found, err := locator.Locate(ctx, uidCached)
	if err != nil || !found || got != routeInitial {
		t.Fatalf("Locate initial mismatch: found=%v got=%+v err=%v", found, got, err)
	}

	// 绕过 PubSub 直接删除底层 Redis Key 验证后续读取确实命中了进程内本地缓存
	mr.Del(binder.keys[uidCached%routeBuckets])
	gotCached, found, err := locator.Locate(ctx, uidCached)
	if err != nil || !found || gotCached != routeInitial {
		t.Fatalf("expected local cache hit without Redis roundtrip, found=%v got=%+v err=%v", found, gotCached, err)
	}

	const uidMigrating = uint64(20002)
	routeOld := Route{GateIndex: 0, InstanceId: "gate-0", Token: "tok-old"}
	routeNew := Route{GateIndex: 1, InstanceId: "gate-1", Token: "tok-new"}
	if err := binder.Bind(ctx, uidMigrating, routeOld); err != nil {
		t.Fatalf("Bind routeOld failed: %v", err)
	}
	if got, found, err := locator.Locate(ctx, uidMigrating); err != nil || !found || got != routeOld {
		t.Fatalf("Locate routeOld failed: found=%v got=%+v err=%v", found, got, err)
	}

	// 玩家顶号重绑到新网关 验证 bind.lua 发布变更通知后 Locator 本地旧缓存自动失效
	if err := binder.Bind(ctx, uidMigrating, routeNew); err != nil {
		t.Fatalf("Bind routeNew failed: %v", err)
	}
	waitCondition(t, func() bool {
		cur, ok, err := locator.Locate(ctx, uidMigrating)
		return err == nil && ok && cur == routeNew
	})

	// 旧连接延迟断开调 Unbind 时 不得误删新连接归属
	if err := binder.Unbind(ctx, uidMigrating, routeOld); err != nil {
		t.Fatalf("Unbind stale route failed: %v", err)
	}

	const uidActive = uint64(20003)
	routeActive := Route{GateIndex: 0, InstanceId: "gate-0", Token: "tok-active"}
	if err := binder.Bind(ctx, uidActive, routeActive); err != nil {
		t.Fatalf("Bind routeActive failed: %v", err)
	}

	lost, err := binder.Renew(ctx, []Binding{
		{Uid: uidMigrating, Route: routeOld},
		{Uid: uidActive, Route: routeActive},
	})
	if err != nil {
		t.Fatalf("Renew failed: %v", err)
	}
	if _, isLost := lost[uidMigrating]; !isLost {
		t.Fatalf("expected displaced uid %d in lost set, got=%v", uidMigrating, lost)
	}
	if _, isLost := lost[uidActive]; isLost {
		t.Fatalf("unexpected active uid %d in lost set", uidActive)
	}

	if err := binder.Unbind(ctx, uidMigrating, routeNew); err != nil {
		t.Fatalf("Unbind current route failed: %v", err)
	}
}

type fakeGateServer struct {
	gatepb.UnimplementedGateServer

	mu         sync.Mutex
	tokens     map[uint64]string
	pushed     map[uint64][]*packetpb.Push
	queuedBase uint64
	broadcasts atomic.Uint64
}

func newFakeGateServer(queuedBase uint64) *fakeGateServer {
	return &fakeGateServer{
		tokens:     make(map[uint64]string),
		pushed:     make(map[uint64][]*packetpb.Push),
		queuedBase: queuedBase,
	}
}

func (s *fakeGateServer) setSession(uid uint64, token string) {
	s.mu.Lock()
	if token == "" {
		delete(s.tokens, uid)
	} else {
		s.tokens[uid] = token
	}
	s.mu.Unlock()
}

func (s *fakeGateServer) pushCount(uid uint64) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.pushed[uid])
}

func (s *fakeGateServer) Push(_ context.Context, req *gatepb.PushReq) (*gatepb.PushRsp, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	curToken, ok := s.tokens[req.GetUid()]
	if !ok || curToken != req.GetRouteToken() {
		return nil, status.Error(codes.NotFound, "session migrated or closed")
	}
	s.pushed[req.GetUid()] = append(s.pushed[req.GetUid()], req.GetPacket())
	return &gatepb.PushRsp{}, nil
}

func (s *fakeGateServer) Broadcast(_ context.Context, _ *packetpb.Push) (*gatepb.BroadcastRsp, error) {
	s.broadcasts.Add(1)
	return &gatepb.BroadcastRsp{QueuedCount: s.queuedBase}, nil
}

func startFakeGateNode(t *testing.T, mr *miniredis.Miniredis, index int, srv *fakeGateServer) {
	t.Helper()
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen failed: %v", err)
	}
	grpcSrv := grpc.NewServer()
	gatepb.RegisterGateServer(grpcSrv, srv)
	go func() { _ = grpcSrv.Serve(lis) }()
	t.Cleanup(grpcSrv.Stop)

	center := registry.New(newTestRedis(t, mr))
	t.Cleanup(center.Close)

	tcpAddr := lis.Addr().(*net.TCPAddr)
	ep := endpoint.Endpoint{
		Service: consts.ServiceGate,
		Index:   index,
		RpcHost: "127.0.0.1",
		RpcPort: tcpAddr.Port,
	}
	if err := center.Register(ep); err != nil {
		t.Fatalf("register gate %d failed: %v", index, err)
	}
}

func TestClientPushUidStaleRouteFallbackAndBroadcast(t *testing.T) {
	mr := miniredis.RunT(t)
	ctx := context.Background()

	gate0 := newFakeGateServer(3)
	gate1 := newFakeGateServer(5)
	startFakeGateNode(t, mr, 0, gate0)
	startFakeGateNode(t, mr, 1, gate1)

	consumerCenter := registry.New(newTestRedis(t, mr))
	defer consumerCenter.Close()
	waitCondition(t, func() bool {
		return len(consumerCenter.List(consts.ServiceGate)) == 2
	})

	dialer := rpc.NewDialer(consumerCenter)
	defer func() { _ = dialer.Close() }()

	rc := newTestRedis(t, mr)
	binder := NewBinder(rc)
	locator := NewLocator(newTestRedis(t, mr))
	defer locator.Close()

	client := NewClient(locator, dialer)

	const uid = uint64(30001)
	route0 := Route{GateIndex: 0, InstanceId: "gate-0", Token: "tok-0"}
	gate0.setSession(uid, "tok-0")
	if err := binder.Bind(ctx, uid, route0); err != nil {
		t.Fatalf("Bind gate0 failed: %v", err)
	}

	msg := &packetpb.Push{
		Header: &packetpb.Header{RouterId: 1001},
		Body:   []byte("match-ready"),
	}
	if err := client.PushUid(ctx, uid, msg); err != nil {
		t.Fatalf("PushUid to gate0 failed: %v", err)
	}
	if gate0.pushCount(uid) != 1 {
		t.Fatalf("expected 1 push on gate0, got=%d", gate0.pushCount(uid))
	}

	// 模拟 PubSub 失效通知尚未到达前 玩家已切到 gate1 且旧 gate0 会话已关闭返回 NotFound
	gate0.setSession(uid, "")
	gate1.setSession(uid, "tok-1")
	route1Raw, err := json.Marshal(Route{GateIndex: 1, InstanceId: "gate-1", Token: "tok-1"})
	if err != nil {
		t.Fatal(err)
	}
	if err := rc.HSet(ctx, binder.keys[uid%routeBuckets], strconv.FormatUint(uid, 10), route1Raw).Err(); err != nil {
		t.Fatal(err)
	}

	if err := client.PushUid(ctx, uid, msg); err != nil {
		t.Fatalf("PushUid stale fallback to gate1 failed: %v", err)
	}
	if gate1.pushCount(uid) != 1 {
		t.Fatalf("expected 1 push on gate1 after Refresh retry, got=%d", gate1.pushCount(uid))
	}

	totalQueued, err := client.Broadcast(ctx, msg)
	if err != nil {
		t.Fatalf("Broadcast failed: %v", err)
	}
	if totalQueued != 8 || gate0.broadcasts.Load() != 1 || gate1.broadcasts.Load() != 1 {
		t.Fatalf("unexpected broadcast stats: totalQueued=%d g0=%d g1=%d", totalQueued, gate0.broadcasts.Load(), gate1.broadcasts.Load())
	}
}
