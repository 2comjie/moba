package gate

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/2comjie/moba-server/internal/consts"
	"github.com/2comjie/moba-server/internal/rpc"
	packetpb "github.com/2comjie/moba-server/pb/packet"
	gatepb "github.com/2comjie/moba-server/pb/rpc/gate"
	"github.com/2comjie/ntool/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type Client struct {
	locator *Locator
	dialer  *rpc.Dialer
}

func NewClient(locator *Locator, dialer *rpc.Dialer) *Client {
	if locator == nil || dialer == nil {
		logx.Fatal("gate: nil locator or dialer")
	}
	return &Client{
		locator: locator,
		dialer:  dialer,
	}
}

// PushUid 按玩家当前网关归属定向推送 若网关反馈连接已迁移则回源刷新路由并重试一次
func (c *Client) PushUid(ctx context.Context, uid uint64, message *packetpb.Push) error {
	if uid == 0 || message.GetHeader().GetRouterId() == 0 {
		return status.Error(codes.InvalidArgument, "missing uid or push router_id")
	}

	route, found, err := c.locator.Locate(ctx, uid)
	if err != nil {
		return err
	}
	if !found {
		return status.Error(codes.NotFound, "player not connected to gate")
	}

	err = c.push(ctx, route, uid, message)
	if status.Code(err) != codes.NotFound {
		return err
	}

	latest, found, refreshErr := c.locator.Refresh(ctx, uid, route)
	if refreshErr != nil {
		return refreshErr
	}
	if !found || latest == route {
		return err
	}
	return c.push(ctx, latest, uid, message)
}

func (c *Client) push(ctx context.Context, route Route, uid uint64, message *packetpb.Push) error {
	conn, err := c.dialer.To(consts.ServiceGate, route.GateIndex)
	if err != nil {
		return err
	}
	_, err = gatepb.NewGateClient(conn).Push(ctx, &gatepb.PushReq{
		Uid:        uid,
		RouteToken: route.Token,
		Packet:     message,
	})
	return err
}

func (c *Client) Broadcast(ctx context.Context, message *packetpb.Push) (uint64, error) {
	if message.GetHeader().GetRouterId() == 0 {
		return 0, status.Error(codes.InvalidArgument, "missing push router_id")
	}

	gates := c.dialer.List(consts.ServiceGate)
	type callResult struct {
		rsp *gatepb.BroadcastRsp
		err error
	}
	results := make([]callResult, len(gates))

	var wg sync.WaitGroup
	for i, ep := range gates {
		wg.Go(func() {
			conn, err := c.dialer.To(consts.ServiceGate, ep.Index)
			if err != nil {
				results[i].err = err
				return
			}
			results[i].rsp, results[i].err = gatepb.NewGateClient(conn).Broadcast(ctx, message)
		})
	}
	wg.Wait()

	var queuedTotal uint64
	var failures []error
	for i, res := range results {
		if res.err != nil {
			failures = append(failures, fmt.Errorf("gate %d broadcast failed: %w", gates[i].Index, res.err))
			continue
		}
		queuedTotal += res.rsp.GetQueuedCount()
	}
	return queuedTotal, errors.Join(failures...)
}
