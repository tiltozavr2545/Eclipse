package tunnel

import (
	"context"
	"crypto/ecdh"
	"fmt"
	"io"
	"net"
	"net/netip"
	"sync"
	"time"

	"github.com/amnezia-vpn/amneziawg-go/v3/tun/netstack"
)

const (
	probePort           = 48740
	probeReq       byte = 0x45 // 'E' — probe request
	probeRep       byte = 0x43 // 'C' — probe reply
	probeTimeout        = 15 * time.Second
	dialRetryDelay      = 200 * time.Millisecond
)

var (
	vHostAddr  = netip.MustParseAddr("10.77.0.1")
	vGuestAddr = netip.MustParseAddr("10.77.0.2")
)

// openPeer checks the encrypted data path before returning a live tunnel.
func openPeer(ctx context.Context, host bool, key *ecdh.PrivateKey, socket *net.UDPConn, remoteKey, secret [32]byte, remoteEndpoint netip.AddrPort) (*netstack.Net, func(), error) {
	own, peer := vHostAddr, vGuestAddr
	if !host {
		own, peer = vGuestAddr, vHostAddr
	}

	stack, dev, err := startPeer(socket, own, peer, key, remoteKey, secret, remoteEndpoint, host)
	if err != nil {
		return nil, nil, err
	}
	stop := sync.OnceFunc(func() { dev.Close(); _ = socket.Close() })
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	ready, closeProbe, err := serveProbe(stack, netip.AddrPortFrom(own, probePort))
	if err != nil {
		stop()
		return nil, nil, err
	}
	err = awaitPeer(ctx, stack, host, ready)
	if err == nil && host {
		// Host keepalives begin only after the guest's encrypted probe.
		if keepaliveErr := dev.IpcSet(fmt.Sprintf("public_key=%x\npersistent_keepalive_interval=2\n", remoteKey)); keepaliveErr != nil {
			err = fmt.Errorf("enable host keepalive: %w", keepaliveErr)
		}
	}
	if err != nil {
		closeProbe()
		stop()
		return nil, nil, err
	}
	return stack, sync.OnceFunc(func() {
		closeProbe()
		stop()
	}), nil
}

func serveProbe(stack *netstack.Net, local netip.AddrPort) (<-chan struct{}, func(), error) {
	ln, err := stack.ListenTCPAddrPort(local)
	if err != nil {
		return nil, nil, err
	}
	stop := func() { _ = ln.Close() }
	ready := make(chan struct{})
	reportReady := sync.OnceFunc(func() { close(ready) })
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			_ = conn.SetDeadline(time.Now().Add(time.Second))
			var request [1]byte
			if _, err := io.ReadFull(conn, request[:]); err == nil && request[0] == probeReq {
				if _, err := conn.Write([]byte{probeRep}); err == nil {
					reportReady()
				}
			}
			_ = conn.Close()
		}
	}()
	return ready, stop, nil
}

func awaitPeer(ctx context.Context, stack *netstack.Net, host bool, ready <-chan struct{}) error {
	if host {
		select {
		case <-ready:
			return nil
		case <-ctx.Done():
			return ErrTunnelProbe
		}
	}
	for ctx.Err() == nil {
		if err := CheckPeer(ctx, stack, false); err == nil {
			return nil
		}
		select {
		case <-time.After(dialRetryDelay):
		case <-ctx.Done():
		}
	}
	return ErrTunnelProbe
}

// CheckPeer verifies the running encrypted path with a bounded TCP exchange.
func CheckPeer(ctx context.Context, stack *netstack.Net, host bool) error {
	peer := vHostAddr
	if host {
		peer = vGuestAddr
	}
	attempt, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	conn, err := stack.DialContextTCPAddrPort(attempt, netip.AddrPortFrom(peer, probePort))
	if err != nil {
		return err
	}
	defer conn.Close()
	stop := context.AfterFunc(attempt, func() { _ = conn.Close() })
	defer stop()
	deadline, _ := attempt.Deadline()
	if err := conn.SetDeadline(deadline); err != nil {
		return err
	}
	if _, err := conn.Write([]byte{probeReq}); err != nil {
		return err
	}
	var reply [1]byte
	if _, err := io.ReadFull(conn, reply[:]); err != nil {
		return err
	}
	if reply[0] != probeRep {
		return ErrTunnelProbe
	}
	return nil
}
