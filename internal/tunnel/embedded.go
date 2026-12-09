package tunnel

import (
	"context"
	"crypto/ecdh"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"time"

	"github.com/amnezia-vpn/amneziawg-go/v3/tun/netstack"
)

const (
	joinHeader     = "EclipseJoin1"
	pathRequest    = "EclipsePath1"
	pathResponse   = "EclipsePath2"
	joinSize       = len(joinHeader) + 32 + sha256.Size
	invitationWait = 5 * time.Minute
	pathProbeWait  = 5 * time.Second
	pathProbeRetry = 200 * time.Millisecond
)

// NewInvitation creates a one-session host identity and authorization secret.
func NewInvitation(endpoints ...netip.AddrPort) (string, *ecdh.PrivateKey, PeerCode, error) {
	key, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return "", nil, PeerCode{}, err
	}
	code := PeerCode{Endpoints: endpoints, HostKey: [32]byte(key.PublicKey().Bytes())}
	if _, err := rand.Read(code.Secret[:]); err != nil {
		return "", nil, PeerCode{}, err
	}
	line, err := EncodePeerCode(code)
	return line, key, code, err
}

func invitationPacket(header string, payload [32]byte, secret [32]byte) []byte {
	packet := make([]byte, 0, len(header)+len(payload)+sha256.Size)
	packet = append(packet, header...)
	packet = append(packet, payload[:]...)
	mac := hmac.New(sha256.New, secret[:])
	mac.Write(packet)
	return mac.Sum(packet)
}

type guestJoin struct {
	key      [32]byte
	endpoint netip.AddrPort
}

// awaitJoin serves authenticated path probes without claiming the invitation.
// A guest claims it only after it sends a separate join for the selected path.
func awaitJoin(ctx context.Context, socket *net.UDPConn, key *ecdh.PrivateKey, code PeerCode) (guestJoin, error) {
	defer socket.SetDeadline(time.Time{})
	var packet [joinSize + 1]byte
	for ctx.Err() == nil {
		if err := socket.SetDeadline(time.Now().Add(pathProbeRetry)); err != nil {
			return guestJoin{}, err
		}
		n, endpoint, err := socket.ReadFromUDPAddrPort(packet[:])
		if err != nil {
			if e, ok := err.(net.Error); ok && e.Timeout() {
				continue
			}
			return guestJoin{}, err
		}
		if n != joinSize {
			continue
		}
		value := [32]byte(packet[len(joinHeader) : len(joinHeader)+32])
		switch string(packet[:len(joinHeader)]) {
		case pathRequest:
			if hmac.Equal(packet[:n], invitationPacket(pathRequest, value, code.Secret)) {
				_, _ = socket.WriteToUDPAddrPort(invitationPacket(pathResponse, value, code.Secret), endpoint)
			}
		case joinHeader:
			if !hmac.Equal(packet[:n], invitationPacket(joinHeader, value, code.Secret)) {
				continue
			}
			publicKey, err := ecdh.X25519().NewPublicKey(value[:])
			if err != nil {
				continue
			}
			if _, err := key.ECDH(publicKey); err == nil {
				return guestJoin{key: value, endpoint: endpoint}, nil
			}
		}
	}
	return guestJoin{}, ctx.Err()
}

// JoinInvitation checks the advertised paths and starts AmneziaWG over the
// socket that reached the host.
func JoinInvitation(ctx context.Context, code PeerCode) (*netstack.Net, func(), error) {
	socket, endpoint, err := selectGuestPath(ctx, code)
	if err != nil {
		return nil, nil, err
	}
	key, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		socket.Close()
		return nil, nil, err
	}
	packet := invitationPacket(joinHeader, [32]byte(key.PublicKey().Bytes()), code.Secret)
	if _, err := socket.WriteToUDPAddrPort(packet, endpoint); err != nil {
		socket.Close()
		return nil, nil, fmt.Errorf("send direct invitation: %w", err)
	}
	retry, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(400 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-retry.Done():
				return
			case <-ticker.C:
				_, _ = socket.WriteToUDPAddrPort(packet, endpoint)
			}
		}
	}()
	defer func() {
		cancel()
		<-done
	}()
	return openPeer(ctx, false, key, socket, code.HostKey, code.Secret, endpoint)
}

func selectGuestPath(ctx context.Context, code PeerCode) (*net.UDPConn, netip.AddrPort, error) {
	if len(code.Endpoints) == 0 {
		return nil, netip.AddrPort{}, errPeerCode
	}
	probe, cancel := context.WithTimeout(ctx, pathProbeWait)
	defer cancel()

	type path struct {
		socket   *net.UDPConn
		endpoint netip.AddrPort
		err      error
	}
	results := make(chan path, len(code.Endpoints))
	for _, endpoint := range code.Endpoints {
		go func() {
			socket, err := probeGuestPath(probe, endpoint, code.Secret)
			results <- path{socket, endpoint, err}
		}()
	}
	var selected path
	var pathErrors error
	for range code.Endpoints {
		result := <-results
		if result.socket == nil {
			pathErrors = errors.Join(pathErrors, result.err)
			continue
		}
		if selected.socket != nil || ctx.Err() != nil {
			result.socket.Close()
			continue
		}
		selected = result
		cancel()
	}
	if selected.socket == nil {
		if err := ctx.Err(); err != nil {
			return nil, netip.AddrPort{}, err
		}
		return nil, netip.AddrPort{}, pathErrors
	}
	return selected.socket, selected.endpoint, nil
}

func probeGuestPath(ctx context.Context, endpoint netip.AddrPort, secret [32]byte) (_ *net.UDPConn, err error) {
	var nonce [32]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return nil, err
	}
	socket, err := listenGuest(endpoint)
	if err != nil {
		return nil, err
	}
	defer func() {
		if err != nil {
			_ = socket.Close()
		}
	}()
	request := invitationPacket(pathRequest, nonce, secret)
	response := invitationPacket(pathResponse, nonce, secret)
	var packet [joinSize + 1]byte
	for ctx.Err() == nil {
		if err := socket.SetDeadline(time.Now().Add(pathProbeRetry)); err != nil {
			return nil, err
		}
		if _, err := socket.WriteToUDPAddrPort(request, endpoint); err != nil {
			return nil, err
		}
		for ctx.Err() == nil {
			n, from, err := socket.ReadFromUDPAddrPort(packet[:])
			if err != nil {
				if e, ok := err.(net.Error); ok && e.Timeout() {
					break
				}
				return nil, err
			}
			if from == endpoint && hmac.Equal(packet[:n], response) {
				if err := socket.SetDeadline(time.Time{}); err != nil {
					return nil, err
				}
				return socket, nil
			}
		}
	}
	return nil, ErrNoPath
}
