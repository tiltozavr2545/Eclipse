package tunnel

import (
	"context"
	"crypto/ecdh"
	"errors"
	"net"
	"net/netip"
	"sync"

	"github.com/amnezia-vpn/amneziawg-go/v3/tun/netstack"
)

type hostPath struct {
	socket   *net.UDPConn
	endpoint netip.AddrPort
	release  func()
}

func (p *hostPath) close() {
	if p.socket != nil {
		_ = p.socket.Close()
		p.socket = nil
	}
	if p.release != nil {
		p.release()
		p.release = nil
	}
}

// HostListeners owns the UDP sockets and router mappings for one invitation.
type HostListeners struct {
	paths []hostPath
}

func (h *HostListeners) Close() {
	h.closeUnused(-1)
}

func (h *HostListeners) closeUnused(selected int) {
	var cleanup sync.WaitGroup
	for i := range h.paths {
		if i != selected {
			cleanup.Go(h.paths[i].close)
		}
	}
	cleanup.Wait()
}

func (h *HostListeners) NewInvitation() (string, *ecdh.PrivateKey, PeerCode, error) {
	endpoints := make([]netip.AddrPort, 0, len(h.paths))
	for _, path := range h.paths {
		endpoints = append(endpoints, path.endpoint)
	}
	return NewInvitation(endpoints...)
}

// Accept answers probes on every advertised address. Only the socket that
// receives the first authenticated join is retained for the session.
func (h *HostListeners) Accept(ctx context.Context, key *ecdh.PrivateKey, code PeerCode) (*netstack.Net, func(), error) {
	if len(h.paths) == 0 {
		return nil, nil, errors.New("no UDP listener for the invitation")
	}
	wait, cancel := context.WithTimeout(ctx, invitationWait)
	defer cancel()
	type result struct {
		index int
		guest guestJoin
		err   error
	}
	results := make(chan result, len(h.paths))
	for i, path := range h.paths {
		go func() {
			guest, err := awaitJoin(wait, path.socket, key, code)
			results <- result{i, guest, err}
		}()
	}
	var selected *result
	var lastError error
	for range h.paths {
		result := <-results
		if result.err != nil {
			lastError = result.err
		} else if selected == nil && wait.Err() == nil {
			selected = &result
			cancel()
		}
	}
	if selected == nil {
		if ctx.Err() != nil {
			return nil, nil, ctx.Err()
		}
		if wait.Err() != nil {
			return nil, nil, errors.New("invitation expired while waiting for the guest")
		}
		return nil, nil, lastError
	}
	h.closeUnused(selected.index)
	return openPeer(ctx, true, key, h.paths[selected.index].socket, selected.guest.key, code.Secret, selected.guest.endpoint)
}
