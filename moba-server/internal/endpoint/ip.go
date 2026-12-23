package endpoint

import (
	"fmt"
	"math/rand"
	"net"

	"github.com/2comjie/ntool/logx"
)

func LocalIPv4s() (privateIps []string, publicIps []string) {
	interfaces, err := net.Interfaces()
	if err != nil {
		logx.Fatalf("endpoint: 获取网卡列表失败 error=%v", err)
	}
	var eth0PrivateIps []string
	for _, iface := range interfaces {
		addresses, err := iface.Addrs()
		if err != nil {
			logx.Fatalf("endpoint: 获取网卡地址失败 name=%s error=%v", iface.Name, err)
		}
		for _, a := range addresses {
			if ipnet, ok := a.(*net.IPNet); ok && !ipnet.IP.IsLoopback() && ipnet.IP.To4() != nil {
				if ipnet.IP.IsPrivate() {
					if iface.Name == "eth0" {
						eth0PrivateIps = append(eth0PrivateIps, ipnet.IP.String())
					} else {
						privateIps = append(privateIps, ipnet.IP.String())
					}
				} else {
					publicIps = append(publicIps, ipnet.IP.String())
				}
			}
		}
	}
	privateIps = append(eth0PrivateIps, privateIps...)
	return
}

func isPortAvailable(port uint16) bool {
	// 检查 TCP
	tcpAddr := fmt.Sprintf(":%d", port)
	tcpListener, err := net.Listen("tcp", tcpAddr)
	if err != nil {
		return false
	}
	defer tcpListener.Close()

	// 检查 UDP
	udpAddr := fmt.Sprintf(":%d", port)
	udpConn, err := net.ListenPacket("udp", udpAddr)
	if err != nil {
		return false
	}
	defer udpConn.Close()

	return true
}

func AutoPublicPort() uint16 {
	maxRetries := 100 // 最多尝试100次
	var lastPort uint16
	for i := 0; i < maxRetries; i++ {
		port := 26100 + uint16(rand.Int31n(900))
		lastPort = port
		if isPortAvailable(port) {
			return port
		}
	}
	// 超出重试次数，返回最后一次尝试的端口
	return lastPort
}

func AutoInternalPort() uint16 {
	maxRetries := 100 // 最多尝试100次
	var lastPort uint16
	for i := 0; i < maxRetries; i++ {
		port := 25000 + uint16(rand.Int31n(900))
		lastPort = port
		if isPortAvailable(port) {
			return port
		}
	}
	// 超出重试次数，返回最后一次尝试的端口
	return lastPort
}

func AutoInternalAndWhiteListPort() uint16 {
	maxRetries := 100 // 最多尝试100次
	var lastPort uint16
	for i := 0; i < maxRetries; i++ {
		port := 20001 + uint16(rand.Int31n(900))
		lastPort = port
		if isPortAvailable(port) {
			return port
		}
	}
	// 超出重试次数，返回最后一次尝试的端口
	return lastPort
}
