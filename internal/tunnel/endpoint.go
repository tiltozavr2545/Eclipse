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

type directCandidate struct {
	address        netip.Addr
	interfaceIndex int
}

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
		socket, err := listenInterfaceUDP(ctx, netip.AddrPortFrom(ip, override.Port()), 0, false)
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
	var direct [2][]directCandidate
	for _, iface := range interfaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&(net.FlagLoopback|net.FlagPointToPoint) != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		var localIPv4 netip.Prefix
		ipv6Index := 0
		for _, addr := range addrs {
			prefix, err := netip.ParsePrefix(addr.String())
			if err != nil {
				continue
			}
			ip := prefix.Addr()
			switch {
			case publicAddress(ip):
				family := 0
				index := iface.Index
				if ip.Is6() {
					family = 1
					if ipv6Index == 0 {
						ipv6Index, err = ipv6InterfaceIndex(ctx, iface.Index)
						if err != nil {
							ipv6Index = -1
						}
					}
					if ipv6Index < 0 {
						continue
					}
					index = ipv6Index
				}
				if !slices.ContainsFunc(direct[family], func(candidate directCandidate) bool { return candidate.address == ip }) {
					direct[family] = append(direct[family], directCandidate{ip, index})
				}
			case !localIPv4.IsValid() && ip.Is4() && (ip.IsPrivate() || sharedIPv4.Contains(ip)):
				localIPv4 = prefix
			}
		}
		if localIPv4.IsValid() && len(private) < maxEndpoints {
			private = append(private, localInterface{localIPv4, iface.Index})
		}
	}

	directLimit := maxEndpoints
	if len(private) != 0 {
		directLimit--
	}
	bind := func(candidate directCandidate) (*net.UDPConn, error) {
		return listenInterfaceUDP(ctx, netip.AddrPortFrom(candidate.address, 0), candidate.interfaceIndex, false)
	}
	host.addDirectPaths(&direct, directLimit, bind)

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
			mapError = errors.Join(mapError, res.err)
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
	host.addDirectPaths(&direct, maxEndpoints, bind)
	if len(host.paths) != 0 {
		return host, nil
	}
	if mapError != nil {
		return nil, fmt.Errorf("%w: %w", ErrNoHostEndpoint, mapError)
	}
	return nil, ErrNoHostEndpoint
}

// Alternate families so that many addresses of one family do not crowd out the other.
func (h *HostListeners) addDirectPaths(direct *[2][]directCandidate, limit int, bind func(directCandidate) (*net.UDPConn, error)) {
	for len(h.paths) < limit && len(direct[0])+len(direct[1]) != 0 {
		for family := range direct {
			for len(direct[family]) != 0 && len(h.paths) < limit {
				candidate := direct[family][0]
				direct[family] = direct[family][1:]
				socket, err := bind(candidate)
				if err != nil {
					continue
				}
				endpoint := socket.LocalAddr().(*net.UDPAddr).AddrPort()
				h.paths = append(h.paths, hostPath{socket: socket, endpoint: endpoint})
				break
			}
		}
	}
}

func mapLocalIPv4(ctx context.Context, prefix netip.Prefix, interfaceIndex int) (hostPath, error) {
	local := prefix.Addr()
	socket, err := listenInterfaceUDP(ctx, netip.AddrPortFrom(local, 0), interfaceIndex, false)
	if err != nil {
		return hostPath{}, err
	}
	port := socket.LocalAddr().(*net.UDPAddr).AddrPort().Port()
	changed, invalidate := context.WithCancel(context.Background())
	mapped := func(endpoint netip.AddrPort, release func()) hostPath {
		return hostPath{socket: socket, endpoint: endpoint, changed: changed, release: func() {
			release()
			invalidate()
		}}
	}

	mapping, cancel := context.WithTimeout(ctx, 2*time.Second)
	gateway, mappingErr := ipv4Gateway(mapping, interfaceIndex)
	if mappingErr == nil {
		endpoint, release, err := mapGatewayUDP(mapping, netip.AddrPortFrom(gateway, 5351), local, port, interfaceIndex, invalidate)
		if err == nil {
			cancel()
			return mapped(endpoint, release), nil
		}
		mappingErr = err
	}
	cancel()

	igd, err := discoverIGD(ctx, prefix, interfaceIndex)
	if err == nil {
		endpoint, release, err := igd.mapUDP(ctx, local, port, invalidate)
		if err == nil {
			return mapped(endpoint, release), nil
		}
		socket.Close()
		invalidate()
		return hostPath{}, errors.Join(mappingErr, err)
	}
	socket.Close()
	invalidate()
	return hostPath{}, errors.Join(mappingErr, err)
}
