package tunnel

import (
	"context"
	"crypto/ecdh"
	"errors"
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
	errNoAuth  = errors.New("tunnel: peer not authenticated (probe 0x45/0x43 failed)")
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
	if !host {
		if err := probeHost(ctx, stack, netip.AddrPortFrom(peer, probePort)); err != nil {
			stop()
			return nil, nil, err
		}
		return stack, stop, nil
	}

	// The guest initiates the handshake. Host keepalives begin only after
	// the encrypted probe so simultaneous handshakes cannot collide.
	closeProbe, err := acceptProbe(ctx, stack, netip.AddrPortFrom(own, probePort))
	if err != nil {
		stop()
		return nil, nil, err
	}
	if err := dev.IpcSet(fmt.Sprintf("public_key=%x\npersistent_keepalive_interval=2\n", remoteKey)); err != nil {
		closeProbe()
		stop()
		return nil, nil, fmt.Errorf("enable host keepalive: %w", err)
	}
	return stack, sync.OnceFunc(func() {
		closeProbe()
		stop()
	}), nil
}

func acceptProbe(ctx context.Context, stack *netstack.Net, local netip.AddrPort) (func(), error) {
	ln, err := stack.ListenTCPAddrPort(local)
	if err != nil {
		return nil, err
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
	select {
	case <-ready:
		return stop, nil
	case <-ctx.Done():
		stop()
		return nil, errNoAuth
	}
}

func probeHost(ctx context.Context, stack *netstack.Net, peerAddr netip.AddrPort) error {
	// Dial the opposite virtual address with 1s-bounded attempts until the
	// overall deadline; success requires reading the 0x43 reply.
	for ctx.Err() == nil {
		attempt, cancelAttempt := context.WithTimeout(ctx, time.Second)
		conn, err := stack.DialContextTCPAddrPort(attempt, peerAddr)
		cancelAttempt()
		if err == nil {
			conn.SetDeadline(time.Now().Add(time.Second))
			var b [1]byte
			_, writeErr := conn.Write([]byte{probeReq})
			if writeErr == nil {
				_, err = io.ReadFull(conn, b[:])
			}
			_ = conn.Close()
			if writeErr == nil && err == nil && b[0] == probeRep {
				return nil
			}
		}
		select {
		case <-time.After(dialRetryDelay):
		case <-ctx.Done():
		}
	}
	return errNoAuth
}
