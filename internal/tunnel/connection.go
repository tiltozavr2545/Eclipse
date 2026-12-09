package tunnel

import (
	"context"
	"crypto/ecdh"
	"errors"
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
func openPeer(ctx context.Context, host bool, key *ecdh.PrivateKey, socket *net.UDPConn, remoteKey, secret [32]byte, remoteEndpoint netip.AddrPort) (stack *netstack.Net, stop func(), err error) {
	own, peer := vHostAddr, vGuestAddr
	if !host {
		own, peer = vGuestAddr, vHostAddr
	}

	stack, stopPeer, err := StartPeer(socket, own, peer, key, remoteKey, secret, remoteEndpoint)
	if err != nil {
		return nil, nil, err
	}
	ln, err := stack.ListenTCPAddrPort(netip.AddrPortFrom(own, probePort))
	if err != nil {
		stopPeer()
		return nil, nil, err
	}
	var once sync.Once
	stop = func() {
		once.Do(func() {
			_ = ln.Close()
			stopPeer()
		})
	}
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			_ = conn.SetDeadline(time.Now().Add(time.Second))
			var request [1]byte
			if _, err := io.ReadFull(conn, request[:]); err == nil && request[0] == probeReq {
				_, _ = conn.Write([]byte{probeRep})
			}
			_ = conn.Close()
		}
	}()

	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	peerAddr := netip.AddrPortFrom(peer, probePort)

	// Dial the opposite virtual address with 1s-bounded attempts until the
	// overall deadline; success requires reading the 0x43 reply.
	var ok bool
	for ctx.Err() == nil && !ok {
		attempt, cancelAttempt := context.WithTimeout(ctx, time.Second)
		conn, err := stack.DialContextTCPAddrPort(attempt, peerAddr)
		cancelAttempt()
		if err == nil {
			conn.SetDeadline(time.Now().Add(time.Second))
			var b [1]byte
			if _, werr := conn.Write([]byte{probeReq}); werr == nil {
				if _, rerr := io.ReadFull(conn, b[:]); rerr == nil && b[0] == probeRep {
					ok = true
				}
			}
			conn.Close()
		}
		if ok {
			break
		}
		select {
		case <-time.After(dialRetryDelay):
		case <-ctx.Done():
		}
	}
	if !ok {
		stop()
		return nil, nil, errNoAuth
	}
	return stack, stop, nil
}
