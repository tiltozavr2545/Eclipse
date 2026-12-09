package tunnel

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"time"
)

var (
	sharedIPv4 = netip.MustParsePrefix("100.64.0.0/10")
	globalIPv6 = netip.MustParsePrefix("2000::/3")
)

func publicAddress(ip netip.Addr) bool {
	if ip.Is4() {
		return ip.IsGlobalUnicast() && !ip.IsPrivate() && !sharedIPv4.Contains(ip)
	}
	return globalIPv6.Contains(ip) && ip.Zone() == ""
}

// ListenGuest opens a UDP socket in the address family advertised by the host.
func ListenGuest(endpoint netip.AddrPort) (*net.UDPConn, error) {
	network := "udp4"
	if endpoint.Addr().Is6() {
		network = "udp6"
	}
	return net.ListenUDP(network, nil)
}

// ListenHost obtains a local socket and the endpoint to put in an invitation.
// UPnP is used only on local private networks. An override allows a host to use
// a UDP port already forwarded by their router.
func ListenHost(ctx context.Context, override netip.AddrPort) (*net.UDPConn, netip.AddrPort, func(), error) {
	if override.IsValid() {
		if override.Port() == 0 || !publicAddress(override.Addr()) {
			return nil, netip.AddrPort{}, nil, errors.New("manual endpoint requires a public address and UDP port")
		}
		ip := netip.IPv4Unspecified()
		if override.Addr().Is6() {
			ip = netip.IPv6Unspecified()
		}
		socket, err := listenOn(ip, override.Port())
		return socket, override, func() {}, err
	}
	interfaces, err := net.Interfaces()
	if err != nil {
		return nil, netip.AddrPort{}, nil, err
	}
	var private []netip.Prefix
	var ipv6 netip.Addr
	for _, iface := range interfaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&(net.FlagLoopback|net.FlagPointToPoint) != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addrs {
			prefix, err := netip.ParsePrefix(addr.String())
			if err != nil {
				continue
			}
			ip := prefix.Addr()
			switch {
			case ip.Is4() && publicAddress(ip):
				if socket, err := listenOn(ip, 0); err == nil {
					return socket, socket.LocalAddr().(*net.UDPAddr).AddrPort(), func() {}, nil
				}
			case ip.Is4() && ip.IsPrivate() && iface.Flags&net.FlagMulticast != 0:
				private = append(private, prefix)
			case !ipv6.IsValid() && ip.Is6() && publicAddress(ip):
				ipv6 = ip
			}
		}
	}
	var mapError error
	discover, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	for _, prefix := range private {
		if discover.Err() != nil {
			break
		}
		socket, endpoint, release, err := mapLocalIPv4(discover, prefix)
		if err == nil {
			return socket, endpoint, release, nil
		}
		mapError = err
	}
	if ipv6.IsValid() {
		if socket, err := listenOn(ipv6, 0); err == nil {
			return socket, socket.LocalAddr().(*net.UDPAddr).AddrPort(), func() {}, nil
		}
	}
	if ctx.Err() != nil {
		return nil, netip.AddrPort{}, nil, ctx.Err()
	}
	if mapError != nil {
		return nil, netip.AddrPort{}, nil, fmt.Errorf("no public UDP endpoint: %w", mapError)
	}
	return nil, netip.AddrPort{}, nil, errors.New("no public UDP endpoint; check IPv6, router port forwarding, or CGNAT")
}

func mapLocalIPv4(ctx context.Context, prefix netip.Prefix) (*net.UDPConn, netip.AddrPort, func(), error) {
	gateway, err := discoverIGD(ctx, prefix)
	if err != nil {
		return nil, netip.AddrPort{}, nil, err
	}
	socket, err := listenOn(prefix.Addr(), 0)
	if err != nil {
		return nil, netip.AddrPort{}, nil, err
	}
	port := socket.LocalAddr().(*net.UDPAddr).AddrPort().Port()
	endpoint, release, err := gateway.mapUDP(ctx, prefix.Addr(), port)
	if err != nil {
		_ = socket.Close()
		return nil, netip.AddrPort{}, nil, err
	}
	return socket, endpoint, release, nil
}

func listenOn(ip netip.Addr, port uint16) (*net.UDPConn, error) {
	network := "udp4"
	if ip.Is6() {
		network = "udp6"
	}
	return net.ListenUDP(network, net.UDPAddrFromAddrPort(netip.AddrPortFrom(ip, port)))
}
