package tunnel

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"slices"
	"time"
)

var (
	sharedIPv4     = netip.MustParsePrefix("100.64.0.0/10")
	globalIPv6     = netip.MustParsePrefix("2000::/3")
	errIPv4Gateway = errors.New("no IPv4 gateway on the local interface")
)

func publicAddress(ip netip.Addr) bool {
	if ip.Is4() {
		return ip.IsGlobalUnicast() && !ip.IsPrivate() && !sharedIPv4.Contains(ip)
	}
	return globalIPv6.Contains(ip) && ip.Zone() == ""
}

func listenGuest(endpoint netip.AddrPort) (*net.UDPConn, error) {
	if endpoint.Addr().Is6() {
		return net.ListenUDP("udp6", nil)
	}
	return net.ListenUDP("udp4", nil)
}

// ListenHost gathers reachable-address candidates for a single invitation.
// An explicit endpoint uses the nominated public port exclusively.
func ListenHost(ctx context.Context, override netip.AddrPort) (*HostListeners, error) {
	host := &HostListeners{}
	if override.IsValid() {
		if override.Port() == 0 || !publicAddress(override.Addr()) {
			return nil, errors.New("manual endpoint requires a public address and UDP port")
		}
		ip := netip.IPv4Unspecified()
		if override.Addr().Is6() {
			ip = netip.IPv6Unspecified()
		}
		socket, err := listenOn(ip, override.Port())
		if err != nil {
			return nil, err
		}
		host.paths = append(host.paths, hostPath{socket: socket, endpoint: override})
		return host, nil
	}

	interfaces, err := net.Interfaces()
	if err != nil {
		return nil, err
	}
	type localInterface struct {
		prefix netip.Prefix
		index  int
	}
	var private []localInterface
	var direct []netip.Addr
	for _, iface := range interfaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&(net.FlagLoopback|net.FlagPointToPoint) != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		var localIPv4 netip.Prefix
		for _, addr := range addrs {
			prefix, err := netip.ParsePrefix(addr.String())
			if err != nil {
				continue
			}
			ip := prefix.Addr()
			switch {
			case publicAddress(ip):
				direct = append(direct, ip)
			case !localIPv4.IsValid() && ip.Is4() && (ip.IsPrivate() || sharedIPv4.Contains(ip)):
				localIPv4 = prefix
			}
		}
		if localIPv4.IsValid() && len(private) < maxEndpoints {
			private = append(private, localInterface{localIPv4, iface.Index})
		}
	}

	// Reserve room for a candidate of each address family on multihomed hosts.
	for _, ipv6 := range []bool{false, true} {
		for _, ip := range direct {
			if ip.Is6() != ipv6 {
				continue
			}
			if socket, err := listenOn(ip, 0); err == nil {
				host.paths = append(host.paths, hostPath{socket: socket, endpoint: socket.LocalAddr().(*net.UDPAddr).AddrPort()})
				break
			}
		}
	}

	discover, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	type result struct {
		path hostPath
		err  error
	}
	results := make(chan result, len(private))
	for _, local := range private {
		go func() {
			path, err := mapLocalIPv4(discover, local.prefix, local.index)
			results <- result{path, err}
		}()
	}
	var mapError error
	for range private {
		res := <-results
		if res.err != nil {
			mapError = res.err
			continue
		}
		if len(host.paths) == maxEndpoints || slices.ContainsFunc(host.paths, func(path hostPath) bool { return path.endpoint == res.path.endpoint }) {
			res.path.close()
			continue
		}
		host.paths = append(host.paths, res.path)
	}
	if err := ctx.Err(); err != nil {
		host.Close()
		return nil, err
	}
	if len(host.paths) != 0 {
		return host, nil
	}
	if mapError != nil {
		return nil, fmt.Errorf("no public UDP endpoint: %w", mapError)
	}
	return nil, errors.New("no public UDP endpoint; check IPv6, router port forwarding, or CGNAT")
}

func mapLocalIPv4(ctx context.Context, prefix netip.Prefix, interfaceIndex int) (hostPath, error) {
	local := prefix.Addr()
	socket, err := listenOn(local, 0)
	if err != nil {
		return hostPath{}, err
	}
	port := socket.LocalAddr().(*net.UDPAddr).AddrPort().Port()

	mapping, cancel := context.WithTimeout(ctx, 2*time.Second)
	gateway, mappingErr := ipv4Gateway(mapping, interfaceIndex)
	if mappingErr == nil {
		endpoint, release, err := mapGatewayUDP(mapping, netip.AddrPortFrom(gateway, 5351), local, port)
		if err == nil {
			cancel()
			return hostPath{socket, endpoint, release}, nil
		}
		mappingErr = err
	}
	cancel()

	igd, err := discoverIGD(ctx, prefix)
	if err == nil {
		endpoint, release, err := igd.mapUDP(ctx, local, port)
		if err == nil {
			return hostPath{socket, endpoint, release}, nil
		}
		socket.Close()
		return hostPath{}, errors.Join(mappingErr, err)
	}
	socket.Close()
	return hostPath{}, errors.Join(mappingErr, err)
}

func listenOn(ip netip.Addr, port uint16) (*net.UDPConn, error) {
	network := "udp4"
	if ip.Is6() {
		network = "udp6"
	}
	return net.ListenUDP(network, net.UDPAddrFromAddrPort(netip.AddrPortFrom(ip, port)))
}
