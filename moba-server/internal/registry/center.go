package registry

import (
	"context"
	"crypto/rand"
	_ "embed"
	"encoding/json"
	"fmt"
	mathrand "math/rand/v2"
	"sync"
	"time"

	"github.com/2comjie/moba-server/internal/endpoint"
	"github.com/2comjie/moba-server/internal/env"
	"github.com/2comjie/moba-server/internal/errcode"
	"github.com/2comjie/ntool/logx"
	"github.com/redis/go-redis/v9"
)

//go:embed register.lua
var registerScript string

//go:embed renew.lua
var renewScript string

//go:embed unregister.lua
var unregisterScript string

const (
	defaultLeaseSec       = 10
	defaultSyncIntervalMs = 5000
)

type Registration struct {
	nodeId   string
	owner    string
	endpoint endpoint.Endpoint
	cancel   context.CancelFunc
}

type Center struct {
	rc     redis.UniversalClient
	ctx    context.Context
	cancel context.CancelFunc

	endpointKey    string
	ownersKey      string
	changesChannel string

	leaseDuration time.Duration
	syncInterval  time.Duration

	mu        sync.RWMutex
	endpoints map[string]map[int]endpoint.Endpoint

	registrationMu sync.Mutex
	registration   *Registration
	loadFn         func() int
}

func New(rc redis.UniversalClient) *Center {
	if rc == nil {
		logx.Fatalf("registry: nil redis client")
	}

	ctx, cancel := context.WithCancel(context.Background())
	// 使用统一 HashTag 确保 Redis Cluster 下双 Key 脚本落在同一槽位
	tag := "{moba:" + env.Env + "}"

	c := &Center{
		rc:             rc,
		ctx:            ctx,
		cancel:         cancel,
		endpointKey:    tag + ":endpoints",
		ownersKey:      tag + ":owners",
		changesChannel: tag + ":changed",
		leaseDuration:  defaultLeaseSec * time.Second,
		syncInterval:   defaultSyncIntervalMs * time.Millisecond,
	}

	// 启动前先同步拉取一次 消除首次定时刷新前的服务发现空窗期
	if err := c.refresh(c.ctx); err != nil {
		logx.Warnf("registry: initial refresh failed err=%v", err)
	}
	go c.watch()
	return c
}

func (c *Center) Close() {
	c.cancel()
}

func (c *Center) SetLoadFunc(fn func() int) {
	c.registrationMu.Lock()
	c.loadFn = fn
	c.registrationMu.Unlock()
}

func (c *Center) List(service string) []endpoint.Endpoint {
	c.mu.RLock()
	defer c.mu.RUnlock()

	nodes := c.endpoints[service]
	result := make([]endpoint.Endpoint, 0, len(nodes))
	for _, ep := range nodes {
		result = append(result, ep)
	}
	return result
}

func (c *Center) Get(service string, index int) (endpoint.Endpoint, bool) {
	c.mu.RLock()
	ep, ok := c.endpoints[service][index]
	c.mu.RUnlock()
	return ep, ok
}

// PickLeastLoad 选择当前负载最低的节点 同负载时水塘抽样随机打散避免冷启动集中打到单节点
func (c *Center) PickLeastLoad(service string) (endpoint.Endpoint, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()

	nodes := c.endpoints[service]
	if len(nodes) == 0 {
		return endpoint.Endpoint{}, false
	}

	var chosen endpoint.Endpoint
	tieCount := 0
	for _, ep := range nodes {
		if tieCount == 0 || ep.Load < chosen.Load {
			chosen = ep
			tieCount = 1
		} else if ep.Load == chosen.Load {
			tieCount++
			if mathrand.IntN(tieCount) == 0 {
				chosen = ep
			}
		}
	}
	return chosen, true
}

func (c *Center) Register(ep endpoint.Endpoint) error {
	c.registrationMu.Lock()
	defer c.registrationMu.Unlock()

	if c.loadFn != nil {
		ep.Load = c.loadFn()
	}

	raw, err := json.Marshal(ep)
	if err != nil {
		return err
	}

	nodeId := fmt.Sprintf("%s:%d", ep.Service, ep.Index)
	reg := c.registration
	operation := "register"
	var owner string
	if reg == nil {
		owner = rand.Text()
	} else {
		if reg.nodeId != nodeId {
			return errcode.ErrConflict.WithMsg("修改节点标识前必须先注销当前节点")
		}
		operation = "update"
		owner = reg.owner
	}

	callCtx, cancel := context.WithTimeout(c.ctx, c.leaseDuration/3)
	defer cancel()

	result, err := c.rc.Eval(
		callCtx,
		registerScript,
		[]string{c.endpointKey, c.ownersKey},
		nodeId, owner, raw, int64(c.leaseDuration/time.Second), c.changesChannel, operation,
	).Int()
	if err != nil {
		return err
	}
	if result == 0 {
		if reg == nil {
			return errcode.ErrConflict.WithMsg("节点已被注册")
		}
		return errcode.ErrConflict.WithMsg("节点租约已失效")
	}

	if reg == nil {
		leaseCtx, stop := context.WithCancel(c.ctx)
		reg = &Registration{
			nodeId:   nodeId,
			owner:    owner,
			endpoint: ep,
			cancel:   stop,
		}
		c.registration = reg
		go c.renew(leaseCtx, reg)
	} else {
		reg.endpoint = ep
	}

	return nil
}

func (c *Center) UnRegister() error {
	c.registrationMu.Lock()
	defer c.registrationMu.Unlock()

	reg := c.registration
	if reg == nil {
		return nil
	}

	callCtx, cancel := context.WithTimeout(c.ctx, c.leaseDuration/3)
	defer cancel()

	err := c.rc.Eval(
		callCtx,
		unregisterScript,
		[]string{c.endpointKey, c.ownersKey},
		reg.nodeId, reg.owner, c.changesChannel,
	).Err()
	if err != nil {
		return err
	}

	reg.cancel()
	c.registration = nil
	return nil
}

func (c *Center) currentEndpointPayload(reg *Registration) string {
	c.registrationMu.Lock()
	if c.registration != reg {
		c.registrationMu.Unlock()
		return ""
	}
	ep := reg.endpoint
	loadFn := c.loadFn
	c.registrationMu.Unlock()

	if loadFn == nil {
		return ""
	}
	ep.Load = loadFn()
	raw, err := json.Marshal(ep)
	if err != nil {
		return ""
	}
	return string(raw)
}

func (c *Center) renew(ctx context.Context, reg *Registration) {
	interval := c.leaseDuration / 3
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	defer reg.cancel()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}

		payload := c.currentEndpointPayload(reg)

		callCtx, cancel := context.WithTimeout(ctx, interval)
		result, err := c.rc.Eval(
			callCtx,
			renewScript,
			[]string{c.endpointKey, c.ownersKey},
			reg.nodeId, reg.owner, int64(c.leaseDuration/time.Second), payload,
		).Int()
		cancel()

		if err != nil {
			logx.Warnf("registry: renew failed node=%s err=%v", reg.nodeId, err)
			continue
		}
		if result == 0 {
			logx.Warnf("registry: lease expired node=%s", reg.nodeId)
			return
		}
	}
}

func (c *Center) refresh(ctx context.Context) error {
	values, err := c.rc.HGetAll(ctx, c.endpointKey).Result()
	if err != nil {
		return err
	}

	endpoints := make(map[string]map[int]endpoint.Endpoint, len(values))
	for key, raw := range values {
		var ep endpoint.Endpoint
		if err := json.Unmarshal([]byte(raw), &ep); err != nil {
			logx.Warnf("registry: invalid endpoint key=%s err=%v", key, err)
			continue
		}
		nodes := endpoints[ep.Service]
		if nodes == nil {
			nodes = make(map[int]endpoint.Endpoint)
			endpoints[ep.Service] = nodes
		}
		nodes[ep.Index] = ep
	}

	c.mu.Lock()
	c.endpoints = endpoints
	c.mu.Unlock()
	return nil
}

func (c *Center) watch() {
	sub := c.rc.Subscribe(c.ctx, c.changesChannel)
	defer sub.Close()

	changes := sub.ChannelWithSubscriptions()
	tk := time.NewTicker(c.syncInterval)
	defer tk.Stop()

	for {
		select {
		case <-c.ctx.Done():
			return
		case <-tk.C:
		case _, open := <-changes:
			if !open {
				changes = nil
				continue
			}
		}

		if err := c.refresh(c.ctx); err != nil && c.ctx.Err() == nil {
			logx.Warnf("registry: refresh failed err=%v", err)
		}
	}
}
