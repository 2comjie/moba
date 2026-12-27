package session

import (
	"context"
	"crypto/rand"
	"sync"
	"time"

	networkConf "github.com/2comjie/moba-server/internal/config/network"
	"github.com/2comjie/moba-server/internal/errcode"
	"github.com/2comjie/moba-server/internal/gate"
	"github.com/2comjie/moba-server/internal/packet"
	"github.com/2comjie/moba-server/internal/timex"
	clientpb "github.com/2comjie/moba-server/pb/client"
	"github.com/2comjie/nnet"
	"github.com/2comjie/ntool/errorx"
	"github.com/2comjie/ntool/logx"
	"github.com/redis/go-redis/v9"
)

type Manager struct {
	gateIndex         int
	conf              networkConf.Gate
	binder            *gate.Binder
	dupLoginKickFrame []byte
	shutdownKickFrame []byte

	// 同网关同 Uid 分段加锁 串行化 Redis 路由写入与本地会话发布 避免双端并发绑定造成状态反转
	bindLocks [256]sync.Mutex

	mu      sync.RWMutex
	pending map[*Session]time.Time
	byUid   map[uint64]*Session

	bgCtx    context.Context
	bgCancel context.CancelFunc
	bgWg     sync.WaitGroup
}

func NewManager(gateIndex int, conf networkConf.Gate, rc redis.UniversalClient) *Manager {
	if conf.SendQueueSize <= 0 {
		logx.Fatalf("发送队列容量必须大于 0 queue_size %d", conf.SendQueueSize)
	}
	return &Manager{
		gateIndex:         gateIndex,
		conf:              conf,
		binder:            gate.NewBinder(rc),
		dupLoginKickFrame: mustEncodeKick(clientpb.KickReason_KickReasonDuplicateLogin, "账号已在其他设备登录"),
		shutdownKickFrame: mustEncodeKick(clientpb.KickReason_KickReasonServerShutdown, "服务器维护中，请稍后重连"),
		pending:           make(map[*Session]time.Time),
		byUid:             make(map[uint64]*Session),
	}
}

func mustEncodeKick(reason clientpb.KickReason, msg string) []byte {
	push, err := packet.NewPush(uint32(clientpb.RouterId_Kick), &clientpb.KickPush{
		Reason: reason,
		Msg:    msg,
	})
	if err != nil {
		logx.Fatalf("build kick push failed err %+v", err)
	}
	frame, err := packet.Encode(push)
	if err != nil {
		logx.Fatalf("encode kick push failed err %+v", err)
	}
	return frame
}

func (m *Manager) Start() {
	m.bgCtx, m.bgCancel = context.WithCancel(context.Background())
	m.bgWg.Go(m.tickLoop)
	m.bgWg.Go(func() {
		m.binder.WatchRouteChanges(m.bgCtx, func(ev gate.RouteChange) {
			if ev.Uid == 0 || ev.OldToken == "" {
				return
			}
			m.kickIfMatch(ev.Uid, ev.OldToken)
		})
	})
}

func (m *Manager) Close() {
	if m.bgCancel != nil {
		m.bgCancel()
		m.bgWg.Wait()
	}

	m.mu.Lock()
	pending := make([]*Session, 0, len(m.pending))
	for s := range m.pending {
		pending = append(pending, s)
	}
	clear(m.pending)

	bound := make([]*Session, 0, len(m.byUid))
	for _, s := range m.byUid {
		bound = append(bound, s)
	}
	clear(m.byUid)
	m.mu.Unlock()

	for _, s := range pending {
		_ = s.Close()
	}
	for _, s := range bound {
		s.CloseWithFrame(m.shutdownKickFrame)
	}
}

func (m *Manager) Open(conn nnet.Connection) (*Session, errorx.IErr) {
	s := &Session{
		conn:      conn,
		sendQueue: make(chan []byte, m.conf.SendQueueSize),
		done:      make(chan struct{}),
	}
	s.Touch()

	m.mu.Lock()
	if m.conf.MaxConn > 0 && len(m.pending)+len(m.byUid) >= m.conf.MaxConn {
		m.mu.Unlock()
		return nil, errcode.ErrTooManyConnections
	}
	m.pending[s] = time.Now()
	m.mu.Unlock()

	err := conn.AddCloseCallback(func(_ nnet.Connection) error {
		s.stop(nil)
		m.remove(s)
		if uid := s.Uid(); uid != 0 {
			m.unbindRoute(uid, s.Route())
		}
		return nil
	})
	if err != nil {
		m.remove(s)
		return nil, errcode.ErrInternal.Wrap(err)
	}
	go s.writeLoop()
	return s, nil
}

// Bind 原子完成路由注册与本地发布 并踢掉同网关旧连接
func (m *Manager) Bind(ctx context.Context, uid uint64, s *Session, rspFrame []byte) errorx.IErr {
	if uid == 0 {
		return errcode.ErrInvalidParam.WithMsg("Uid 不能为 0")
	}

	route := gate.Route{
		GateIndex: m.gateIndex,
		Token:     rand.Text(),
	}

	lock := &m.bindLocks[uid%uint64(len(m.bindLocks))]
	lock.Lock()

	bindCtx, cancel := context.WithTimeout(ctx, time.Second)
	err := m.binder.Bind(bindCtx, uid, route)
	cancel()
	if err != nil {
		lock.Unlock()
		m.unbindRoute(uid, route)
		logx.Errorf("bind gate route failed uid %d err %+v", uid, err)
		return errcode.ErrUnavailable.WithMsg("网关绑定暂不可用").Wrap(err)
	}

	previous, bizErr := m.bindLocal(uid, s, route, rspFrame)
	lock.Unlock()
	if bizErr != nil {
		m.unbindRoute(uid, route)
		return bizErr
	}
	if previous != nil {
		previous.CloseWithFrame(m.dupLoginKickFrame)
	}
	return nil
}

// bindLocal 先将绑定响应入队再发布归属 确保客户端收到 BindRsp 之前不会乱序收到业务推送
func (m *Manager) bindLocal(uid uint64, s *Session, route gate.Route, rspFrame []byte) (*Session, errorx.IErr) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if s.Uid() != 0 {
		return nil, errcode.ErrConflict.WithMsg("连接已完成绑定")
	}
	if _, ok := m.pending[s]; !ok {
		return nil, errcode.ErrSessionClosed
	}
	if bizErr := s.Send(rspFrame); bizErr != nil {
		return nil, bizErr
	}

	delete(m.pending, s)
	previous := m.byUid[uid]
	s.Touch()
	s.route = route
	s.uid.Store(uid)
	m.byUid[uid] = s
	return previous, nil
}

func (m *Manager) Count() int {
	m.mu.RLock()
	total := len(m.pending) + len(m.byUid)
	m.mu.RUnlock()
	return total
}

// Send 在同一把读锁内校验路由令牌并入队 避免推送误发给已顶号的新会话
func (m *Manager) Send(uid uint64, routeToken string, frame []byte) errorx.IErr {
	m.mu.RLock()
	defer m.mu.RUnlock()

	s := m.byUid[uid]
	if s == nil || (routeToken != "" && s.Route().Token != routeToken) {
		return errcode.ErrSessionClosed
	}
	return s.Send(frame)
}

func (m *Manager) Broadcast(frame []byte) uint64 {
	m.mu.RLock()
	defer m.mu.RUnlock()

	var queued uint64
	for _, s := range m.byUid {
		if err := s.Send(frame); err == nil {
			queued++
		}
	}
	return queued
}

func (m *Manager) tickLoop() {
	sweepTicker := time.NewTicker(time.Second)
	defer sweepTicker.Stop()

	renewTicker := time.NewTicker(gate.RenewInterval)
	defer renewTicker.Stop()

	unboundTimeout := m.conf.UnboundTimeout.Duration()
	idleTimeout := m.conf.IdleTimeout.Duration()

	for {
		select {
		case <-m.bgCtx.Done():
			return
		case <-sweepTicker.C:
			m.closeUnbound(unboundTimeout)
			m.closeIdle(idleTimeout)
		case <-renewTicker.C:
			m.renewRoutes()
		}
	}
}

func (m *Manager) renewRoutes() {
	m.mu.RLock()
	list := make([]*Session, 0, len(m.byUid))
	for _, s := range m.byUid {
		list = append(list, s)
	}
	m.mu.RUnlock()

	if len(list) == 0 {
		return
	}

	bindings := make([]gate.Binding, 0, len(list))
	for _, s := range list {
		bindings = append(bindings, gate.Binding{
			Uid:   s.Uid(),
			Route: s.Route(),
		})
	}

	ctx, cancel := context.WithTimeout(m.bgCtx, 2*time.Second)
	lost, err := m.binder.Renew(ctx, bindings)
	cancel()
	if err != nil {
		if m.bgCtx.Err() == nil {
			logx.Warnf("renew gate routes failed err %+v", err)
		}
		return
	}

	for _, s := range list {
		if _, replaced := lost[s.Uid()]; replaced {
			m.kickIfMatch(s.Uid(), s.Route().Token)
		}
	}
}

func (m *Manager) kickIfMatch(uid uint64, oldToken string) {
	m.mu.Lock()
	s := m.byUid[uid]
	if s == nil || s.Route().Token != oldToken {
		m.mu.Unlock()
		return
	}
	delete(m.byUid, uid)
	m.mu.Unlock()

	s.CloseWithFrame(m.dupLoginKickFrame)
}

func (m *Manager) closeUnbound(timeout time.Duration) {
	if timeout <= 0 {
		return
	}
	now := time.Now()
	var expired []*Session

	m.mu.Lock()
	for s, connectedAt := range m.pending {
		if now.Sub(connectedAt) >= timeout {
			delete(m.pending, s)
			expired = append(expired, s)
		}
	}
	m.mu.Unlock()

	for _, s := range expired {
		_ = s.Close()
	}
}

func (m *Manager) closeIdle(timeout time.Duration) {
	if timeout <= 0 {
		return
	}
	nowNs := timex.MonoNano()
	timeoutNs := timeout.Nanoseconds()
	var expired []*Session

	m.mu.RLock()
	for _, s := range m.byUid {
		if nowNs-s.lastActive.Load() >= timeoutNs {
			expired = append(expired, s)
		}
	}
	m.mu.RUnlock()

	for _, s := range expired {
		if timex.MonoNano()-s.lastActive.Load() >= timeoutNs {
			_ = s.Close()
		}
	}
}

func (m *Manager) remove(s *Session) {
	m.mu.Lock()
	defer m.mu.Unlock()

	delete(m.pending, s)
	if uid := s.Uid(); uid != 0 && m.byUid[uid] == s {
		delete(m.byUid, uid)
	}
}

func (m *Manager) unbindRoute(uid uint64, route gate.Route) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := m.binder.Unbind(ctx, uid, route); err != nil {
		logx.Warnf("unbind gate route failed uid %d err %+v", uid, err)
	}
}
