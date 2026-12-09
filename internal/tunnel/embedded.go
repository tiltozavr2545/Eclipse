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

const joinHeader = "EclipseJoin1"
const joinSize = len(joinHeader) + 32 + sha256.Size

// NewInvitation creates a one-session host identity and authorization secret.
func NewInvitation(endpoint netip.AddrPort) (string, *ecdh.PrivateKey, PeerCode, error) {
	key, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return "", nil, PeerCode{}, err
	}
	code := PeerCode{Endpoint: endpoint, HostKey: [32]byte(key.PublicKey().Bytes())}
	if _, err := rand.Read(code.Secret[:]); err != nil {
		return "", nil, PeerCode{}, err
	}
	line, err := EncodePeerCode(code)
	return line, key, code, err
}

func joinPacket(guestKey [32]byte, code PeerCode) []byte {
	packet := make([]byte, 0, joinSize)
	packet = append(packet, joinHeader...)
	packet = append(packet, guestKey[:]...)
	mac := hmac.New(sha256.New, code.Secret[:])
	mac.Write(packet)
	return mac.Sum(packet)
}

// AcceptInvitation listens on the advertised socket and accepts one authorized
// guest. The same socket then carries AmneziaWG to the observed source endpoint.
func AcceptInvitation(ctx context.Context, socket *net.UDPConn, key *ecdh.PrivateKey, code PeerCode) (*netstack.Net, func(), error) {
	const wait = 5 * time.Minute
	deadline := time.Now().Add(wait)
	var packet [joinSize + 1]byte
	for ctx.Err() == nil && time.Now().Before(deadline) {
		_ = socket.SetReadDeadline(time.Now().Add(500 * time.Millisecond))
		n, endpoint, err := socket.ReadFromUDPAddrPort(packet[:])
		if err != nil {
			if e, ok := err.(net.Error); ok && e.Timeout() {
				continue
			}
			return nil, nil, err
		}
		if n != joinSize {
			continue
		}
		remoteKey := [32]byte(packet[len(joinHeader) : len(joinHeader)+32])
		if !hmac.Equal(packet[:n], joinPacket(remoteKey, code)) {
			continue
		}
		publicKey, err := ecdh.X25519().NewPublicKey(remoteKey[:])
		if err != nil {
			continue
		}
		if _, err := key.ECDH(publicKey); err != nil {
			continue
		}
		if err := socket.SetReadDeadline(time.Time{}); err != nil {
			return nil, nil, err
		}
		return openPeer(ctx, true, key, socket, remoteKey, code.Secret, endpoint)
	}
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	return nil, nil, errors.New("invitation expired while waiting for the guest")
}

// JoinInvitation sends an authenticated join directly to the host before
// verifying encrypted traffic on the same socket.
func JoinInvitation(ctx context.Context, socket *net.UDPConn, code PeerCode) (*netstack.Net, func(), error) {
	key, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return nil, nil, err
	}
	packet := joinPacket([32]byte(key.PublicKey().Bytes()), code)
	if _, err := socket.WriteToUDPAddrPort(packet, code.Endpoint); err != nil {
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
				_, _ = socket.WriteToUDPAddrPort(packet, code.Endpoint)
			}
		}
	}()
	defer func() {
		cancel()
		<-done
	}()
	return openPeer(ctx, false, key, socket, code.HostKey, code.Secret, code.Endpoint)
}
