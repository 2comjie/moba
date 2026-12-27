package gate

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"time"

	"github.com/2comjie/moba-server/internal/env"
	"github.com/2comjie/moba-server/internal/eventbus"
	"github.com/2comjie/ntool/logx"
	"github.com/redis/go-redis/v9"
)

//go:embed bind.lua
var bindScript string

//go:embed unbind.lua
var unbindScript string

//go:embed renew.lua
var renewScript string

const (
	routeBuckets      = 10
	routeLeaseSec     = 15
	RenewInterval     = 5 * time.Second
	routeChangedTopic = "gate:route:changed"
)

type Route struct {
	GateIndex int    `json:"gate_index"`
	Token     string `json:"token"`
}

type Binding struct {
	Uid   uint64
	Route Route
}

type RouteChange struct {
	Uid      uint64 `json:"uid,string"`
	OldToken string `json:"old_token"`
}

type Binder struct {
	rc             redis.UniversalClient
	bus            *eventbus.Bus
	keys           [routeBuckets]string
	changesChannel string
}

func NewBinder(rc redis.UniversalClient) *Binder {
	if rc == nil {
		logx.Fatal("nil redis client")
	}
	prefix := "moba:" + env.Env
	bus := eventbus.New(rc, prefix)
	return &Binder{
		rc:             rc,
		bus:            bus,
		keys:           buildRouteKeys(prefix),
		changesChannel: bus.Channel(routeChangedTopic),
	}
}

func buildRouteKeys(prefix string) [routeBuckets]string {
	var keys [routeBuckets]string
	for bucket := range keys {
		keys[bucket] = "{" + prefix + ":gate:route:" + strconv.Itoa(bucket) + "}:bindings"
	}
	return keys
}

func (b *Binder) Bind(ctx context.Context, uid uint64, route Route) error {
	if uid == 0 || route.Token == "" {
		return errors.New("missing uid or token")
	}
	raw, err := json.Marshal(route)
	if err != nil {
		return err
	}
	return b.rc.Eval(
		ctx,
		bindScript,
		[]string{b.keys[uid%routeBuckets]},
		strconv.FormatUint(uid, 10),
		raw,
		routeLeaseSec,
		b.changesChannel,
	).Err()
}

func (b *Binder) Unbind(ctx context.Context, uid uint64, route Route) error {
	raw, err := json.Marshal(route)
	if err != nil {
		return err
	}
	return b.rc.Eval(
		ctx,
		unbindScript,
		[]string{b.keys[uid%routeBuckets]},
		strconv.FormatUint(uid, 10),
		raw,
	).Err()
}

func (b *Binder) Renew(ctx context.Context, bindings []Binding) (map[uint64]struct{}, error) {
	if len(bindings) == 0 {
		return nil, nil
	}

	var buckets [routeBuckets][]Binding
	for _, item := range bindings {
		bucket := item.Uid % routeBuckets
		buckets[bucket] = append(buckets[bucket], item)
	}

	pipeline := b.rc.Pipeline()
	var cmds []*redis.Cmd
	for bucket, items := range buckets {
		for batch := range slices.Chunk(items, 256) {
			args := make([]any, 1, 1+2*len(batch))
			args[0] = routeLeaseSec
			for _, item := range batch {
				raw, err := json.Marshal(item.Route)
				if err != nil {
					return nil, err
				}
				args = append(args, strconv.FormatUint(item.Uid, 10), raw)
			}
			cmds = append(cmds, pipeline.Eval(ctx, renewScript, []string{b.keys[bucket]}, args...))
		}
	}

	if _, err := pipeline.Exec(ctx); err != nil {
		return nil, err
	}

	lost := make(map[uint64]struct{})
	for _, cmd := range cmds {
		uids, err := cmd.StringSlice()
		if err != nil {
			return nil, err
		}
		for _, rawUid := range uids {
			uid, err := strconv.ParseUint(rawUid, 10, 64)
			if err == nil && uid > 0 {
				lost[uid] = struct{}{}
			}
		}
	}
	return lost, nil
}

func (b *Binder) WatchRouteChanges(ctx context.Context, onChange func(RouteChange)) {
	for {
		_ = b.bus.Subscribe(ctx, routeChangedTopic, onChange)
		if ctx.Err() != nil {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Second):
		}
	}
}
