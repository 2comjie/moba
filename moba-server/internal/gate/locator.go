package gate

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"sync"
	"time"

	"github.com/2comjie/moba-server/internal/env"
	"github.com/2comjie/moba-server/internal/eventbus"
	"github.com/2comjie/ntool/logx"
	"github.com/hashicorp/golang-lru/v2/simplelru"
	"github.com/redis/go-redis/v9"
)

type cachedRoute struct {
	route   Route
	expires time.Time
}

type Locator struct {
	rc      redis.UniversalClient
	keys    [routeBuckets]string
	channel string

	mu        sync.Mutex
	listening bool
	local     *simplelru.LRU[uint64, cachedRoute]
	flights   map[uint64]chan struct{}

	ctx    context.Context
	cancel context.CancelFunc
	done   chan struct{}
}

func NewLocator(rc redis.UniversalClient) *Locator {
	if rc == nil {
		logx.Fatal("gate: nil redis client")
	}
	local, err := simplelru.NewLRU[uint64, cachedRoute](10000, nil)
	if err != nil {
		logx.Fatalf("gate: init route cache failed err=%v", err)
	}

	prefix := "moba:" + env.Env
	ctx, cancel := context.WithCancel(context.Background())
	l := &Locator{
		rc:      rc,
		keys:    buildRouteKeys(prefix),
		channel: eventbus.New(rc, prefix).Channel(RouteChangedTopic),
		local:   local,
		flights: make(map[uint64]chan struct{}),
		ctx:     ctx,
		cancel:  cancel,
		done:    make(chan struct{}),
	}

	sub := rc.Subscribe(ctx, l.channel)
	// 启动时同步等待订阅就绪 避免首次写入本地缓存与失效订阅之间产生丢通知窗口
	subCtx, subCancel := context.WithTimeout(ctx, 2*time.Second)
	if _, err := sub.Receive(subCtx); err != nil {
		logx.Warnf("gate: initial route subscription failed err=%v", err)
	} else {
		l.listening = true
	}
	subCancel()

	go l.watch(sub)
	return l
}

func (l *Locator) Locate(ctx context.Context, uid uint64) (Route, bool, error) {
	return l.lookup(ctx, uid, "")
}

func (l *Locator) Refresh(ctx context.Context, uid uint64, previous Route) (Route, bool, error) {
	return l.lookup(ctx, uid, previous.Token)
}

func (l *Locator) lookup(ctx context.Context, uid uint64, staleToken string) (Route, bool, error) {
	for {
		if err := ctx.Err(); err != nil {
			return Route{}, false, err
		}
		if err := l.ctx.Err(); err != nil {
			return Route{}, false, err
		}

		l.mu.Lock()
		if entry, ok := l.local.Get(uid); ok {
			if time.Now().Before(entry.expires) && (staleToken == "" || entry.route.Token != staleToken) {
				l.mu.Unlock()
				return entry.route, true, nil
			}
			l.local.Remove(uid)
		}
		if !l.listening {
			l.mu.Unlock()
			return l.loadFromRedis(ctx, uid)
		}
		if pending := l.flights[uid]; pending != nil {
			l.mu.Unlock()
			select {
			case <-pending:
				continue
			case <-ctx.Done():
				return Route{}, false, ctx.Err()
			case <-l.ctx.Done():
				return Route{}, false, l.ctx.Err()
			}
		}
		pending := make(chan struct{})
		l.flights[uid] = pending
		l.mu.Unlock()

		queryCtx, cancel := context.WithTimeout(l.ctx, 5*time.Second)
		route, found, err := l.loadFromRedis(queryCtx, uid)
		cancel()

		l.mu.Lock()
		isCurrent := l.listening && l.flights[uid] == pending
		if l.flights[uid] == pending {
			delete(l.flights, uid)
			close(pending)
		}
		if isCurrent && err == nil && found && (staleToken == "" || route.Token != staleToken) {
			l.local.Add(uid, cachedRoute{
				route:   route,
				expires: time.Now().Add(5 * time.Minute),
			})
		}
		l.mu.Unlock()

		if err != nil {
			return Route{}, false, err
		}
		// 若查询期间收到顶号失效通知或订阅重连 丢弃本次旧回源结果并重新读取最新归属
		if isCurrent {
			return route, found, nil
		}
	}
}

func (l *Locator) loadFromRedis(ctx context.Context, uid uint64) (Route, bool, error) {
	raw, err := l.rc.HGet(ctx, l.keys[uid%routeBuckets], strconv.FormatUint(uid, 10)).Bytes()
	if errors.Is(err, redis.Nil) {
		return Route{}, false, nil
	}
	if err != nil {
		return Route{}, false, err
	}

	var route Route
	if err := json.Unmarshal(raw, &route); err != nil {
		return Route{}, false, fmt.Errorf("gate: invalid route uid=%d: %w", uid, err)
	}
	if route.InstanceId == "" || route.Token == "" {
		return Route{}, false, fmt.Errorf("gate: incomplete route uid=%d", uid)
	}
	return route, true, nil
}

func (l *Locator) watch(sub *redis.PubSub) {
	defer close(l.done)
	defer sub.Close()

	events := sub.ChannelWithSubscriptions()
	for {
		select {
		case <-l.ctx.Done():
			return
		case event, open := <-events:
			if !open {
				l.mu.Lock()
				l.listening = false
				l.resetLocalLocked()
				l.mu.Unlock()
				return
			}
			switch msg := event.(type) {
			case *redis.Subscription:
				// 断线重连重新订阅后清空本地缓存 消除断连期间漏收失效通知导致的脏路由
				l.mu.Lock()
				l.listening = true
				l.resetLocalLocked()
				l.mu.Unlock()
			case *redis.Message:
				var change RouteChange
				if err := json.Unmarshal([]byte(msg.Payload), &change); err != nil {
					logx.Warnf("gate: invalid route change payload err=%v", err)
					continue
				}
				l.onRouteChanged(change)
			}
		}
	}
}

func (l *Locator) onRouteChanged(event RouteChange) {
	if event.Uid == 0 || event.OldToken == "" {
		return
	}

	l.mu.Lock()
	defer l.mu.Unlock()

	if entry, ok := l.local.Get(event.Uid); ok && entry.route.Token == event.OldToken {
		l.local.Remove(event.Uid)
	}
	if pending := l.flights[event.Uid]; pending != nil {
		delete(l.flights, event.Uid)
		close(pending)
	}
}

func (l *Locator) resetLocalLocked() {
	l.local.Purge()
	for uid, pending := range l.flights {
		delete(l.flights, uid)
		close(pending)
	}
}

func (l *Locator) Close() {
	l.cancel()
	<-l.done
}
