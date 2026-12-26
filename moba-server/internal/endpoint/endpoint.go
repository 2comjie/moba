package endpoint

import (
	"net"

	"github.com/2comjie/ntool/errorx"
)

type Endpoint struct {
	Service      string `json:"service"`
	Index        int    `json:"index"`
	RpcHost      string `json:"rpc_host"`
	RpcPort      int    `json:"rpc_port"`
	ExternalHost string `json:"external_host"`
	NetTcpPort   int    `json:"net_tcp_port"`
	Load         int    `json:"load"`
}

func (e *Endpoint) SetRpcAddr(addr *net.TCPAddr, host string) errorx.IErr {
	if host == "" || net.ParseIP(host).IsUnspecified() {
		host = addr.IP.String()
		if addr.IP.IsUnspecified() {
			privateIps, _ := LocalIPv4s()
			if len(privateIps) == 0 {
				return errorx.NewStringErr("未找到内网 IPv4，请通过 -RpcHost 指定 RPC 地址")
			}
			host = privateIps[0]
		}
	}
	e.RpcHost = host
	e.RpcPort = addr.Port
	return nil
}
