package tunnel

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/netip"
	"sync"

	"github.com/amnezia-vpn/amneziawg-go/v3/tun/netstack"
)

const BundledStreamPort = 24060

// StartBridge exposes only the GameStream ports on loopback or inside the tunnel.
func StartBridge(ctx context.Context, stack *netstack.Net, host bool) (func(), error) {
	ctx, cancel := context.WithCancel(ctx)
	var sockets []io.Closer
	var workers sync.WaitGroup
	closeAll := sync.OnceFunc(func() {
		cancel()
		for _, socket := range sockets {
			_ = socket.Close()
		}
		workers.Wait()
	})
	loopback := netip.MustParseAddr("127.0.0.1")
	for _, port := range []uint16{BundledStreamPort - 5, BundledStreamPort, BundledStreamPort + 21} {
		osAddr := netip.AddrPortFrom(loopback, port)
		tunnelAddr := netip.AddrPortFrom(vHostAddr, port)
		var listener net.Listener
		var dial func(context.Context) (net.Conn, error)
		var err error
		if host {
			listener, err = stack.ListenTCPAddrPort(tunnelAddr)
			dial = func(ctx context.Context) (net.Conn, error) {
				return (&net.Dialer{}).DialContext(ctx, "tcp4", osAddr.String())
			}
		} else {
			listener, err = net.ListenTCP("tcp4", net.TCPAddrFromAddrPort(osAddr))
			dial = func(ctx context.Context) (net.Conn, error) {
				return stack.DialContextTCPAddrPort(ctx, tunnelAddr)
			}
		}
		if err != nil {
			closeAll()
			return nil, fmt.Errorf("GameStream TCP port %d: %w", port, err)
		}
		sockets = append(sockets, listener)
		workers.Go(func() { _ = bridgeTCP(ctx, listener, dial) })
	}
	for _, port := range []uint16{BundledStreamPort + 9, BundledStreamPort + 10, BundledStreamPort + 11, BundledStreamPort + 13, BundledStreamPort + 21} {
		osAddr := netip.AddrPortFrom(loopback, port)
		tunnelAddr := netip.AddrPortFrom(vHostAddr, port)
		var inbound net.PacketConn
		var outbound net.Conn
		var err error
		if host {
			inbound, err = stack.ListenUDPAddrPort(tunnelAddr)
		} else {
			inbound, err = net.ListenUDP("udp4", net.UDPAddrFromAddrPort(osAddr))
		}
		if err != nil {
			closeAll()
			return nil, fmt.Errorf("GameStream UDP listener %d: %w", port, err)
		}
		if socket, ok := inbound.(*net.UDPConn); ok {
			tuneUDP(socket)
		}
		sockets = append(sockets, inbound)
		if host {
			outbound, err = net.DialUDP("udp4", nil, net.UDPAddrFromAddrPort(osAddr))
		} else {
			// A restarted guest bridge must keep the source port the host learned.
			outbound, err = stack.DialUDPAddrPort(netip.AddrPortFrom(vGuestAddr, port), tunnelAddr)
		}
		if err != nil {
			closeAll()
			return nil, fmt.Errorf("GameStream UDP peer %d: %w", port, err)
		}
		if socket, ok := outbound.(*net.UDPConn); ok {
			tuneUDP(socket)
		}
		sockets = append(sockets, outbound)
		workers.Go(func() { _ = bridgeUDP(ctx, inbound, outbound) })
	}
	return closeAll, nil
}
