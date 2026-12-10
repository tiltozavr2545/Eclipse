package tunnel

import (
	"context"
	"net"
	"net/netip"
	"syscall"
)

func interfaceControl(index int, ipv6, multicast bool) func(string, string, syscall.RawConn) error {
	if index == 0 {
		return nil
	}
	return func(_, _ string, socket syscall.RawConn) error {
		var optionErr error
		if err := socket.Control(func(fd uintptr) {
			optionErr = setSocketInterface(fd, index, ipv6, multicast)
		}); err != nil {
			return err
		}
		return optionErr
	}
}

func listenInterfaceUDP(ctx context.Context, address netip.AddrPort, index int, multicast bool) (*net.UDPConn, error) {
	ipv6 := address.Addr().Is6()
	network := "udp4"
	if ipv6 {
		network = "udp6"
	}
	listen := net.ListenConfig{Control: interfaceControl(index, ipv6, multicast)}
	conn, err := listen.ListenPacket(ctx, network, address.String())
	if err != nil {
		return nil, err
	}
	return conn.(*net.UDPConn), nil
}
