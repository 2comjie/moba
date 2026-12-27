package rpc_ins

import (
	"github.com/2comjie/moba-server/internal/config/external"
	"github.com/2comjie/moba-server/internal/gate"
	"github.com/2comjie/moba-server/internal/registry"
	"github.com/2comjie/moba-server/internal/rpc"
	"github.com/2comjie/ntool/logx"
)

var (
	dialer      *rpc.Dialer
	gateLocator *gate.Locator
	Gate        *gate.Client
)

func Init(center *registry.Center) {
	if center == nil {
		logx.Fatal("nil registry center")
	}
	dialer = rpc.NewDialer(center)
}

func InitGate() {
	if dialer == nil {
		logx.Fatal("rpc_ins.Init must be called before InitGate")
	}
	gateLocator = gate.NewLocator(external.RedisGame)
	Gate = gate.NewClient(gateLocator, dialer)
}

func Dialer() *rpc.Dialer {
	if dialer == nil {
		logx.Fatal("rpc_ins.Init must be called before Dialer")
	}
	return dialer
}

func Close() error {
	if gateLocator != nil {
		gateLocator.Close()
		gateLocator = nil
		Gate = nil
	}
	if dialer != nil {
		d := dialer
		dialer = nil
		return d.Close()
	}
	return nil
}
