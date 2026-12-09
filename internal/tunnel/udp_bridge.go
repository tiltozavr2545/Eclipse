package tunnel

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"sync"
)

// bridgeUDP moves UDP datagrams between the listening inbound socket and the
// connected outbound peer socket, preserving datagram boundaries. Both sockets
// are closed on ctx cancellation or loop failure, and both loops are awaited.
// Only the first sender seen on inbound is accepted for this single-stream
// lifetime; replies from outbound go back to that address. The caller binds
// inbound on a loopback or private AmneziaWG netstack.
func bridgeUDP(ctx context.Context, inbound net.PacketConn, outbound net.Conn) error {
	var mu sync.Mutex
	var peer *net.UDPAddr
	var peerEndpoint netip.AddrPort
	var errs []error
	note := func(err error) { mu.Lock(); errs = append(errs, err); mu.Unlock() }
	shutdown := func() { inbound.Close(); outbound.Close() }

	var wg sync.WaitGroup
	wg.Add(2)
	stop := context.AfterFunc(ctx, shutdown)
	defer stop()
	defer shutdown()

	go func() { // inbound -> outbound
		defer wg.Done()
		buf := make([]byte, 65535)
		for {
			n, from, err := inbound.ReadFrom(buf)
			if isTransientUDP(err) {
				continue
			}
			if err != nil {
				note(err)
				shutdown()
				return
			}
			source, ok := from.(*net.UDPAddr)
			if !ok {
				continue
			}
			endpoint := source.AddrPort()
			mu.Lock()
			if peer == nil {
				peer, peerEndpoint = source, endpoint
			}
			allow := endpoint == peerEndpoint
			mu.Unlock()
			if !allow {
				continue
			}
			if _, err := outbound.Write(buf[:n]); err != nil && !isTransientUDP(err) {
				note(err)
				shutdown()
				return
			}
		}
	}()

	go func() { // outbound -> inbound, replies to the first sender
		defer wg.Done()
		buf := make([]byte, 65535)
		for {
			n, err := outbound.Read(buf)
			if isTransientUDP(err) {
				continue
			}
			if err != nil {
				note(err)
				shutdown()
				return
			}
			mu.Lock()
			target := peer
			mu.Unlock()
			if target == nil {
				continue
			}
			if _, err := inbound.WriteTo(buf[:n], target); err != nil && !isTransientUDP(err) {
				note(err)
				shutdown()
				return
			}
		}
	}()

	wg.Wait()
	for _, err := range errs {
		if !errors.Is(err, net.ErrClosed) && !errors.Is(err, context.Canceled) {
			return err
		}
	}
	return ctx.Err()
}
