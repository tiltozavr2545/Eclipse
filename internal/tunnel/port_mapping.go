package tunnel

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"time"
)

const (
	requestedLease = 7200
	pcpMapSize     = 60
)

type udpLease struct {
	endpoint netip.AddrPort
	lifetime time.Duration
}

type leaseRequest func(context.Context, netip.AddrPort, uint32) (udpLease, error)

// mapGatewayUDP maps the session port through a local gateway. A returned
// lease owns its renewal and deletion until the caller releases it.
func mapGatewayUDP(ctx context.Context, gateway netip.AddrPort, local netip.Addr, port uint16, interfaceIndex int, endpointChanged func()) (netip.AddrPort, func(), error) {
	var nonce [12]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return netip.AddrPort{}, nil, err
	}
	dialer := &net.Dialer{
		LocalAddr: net.UDPAddrFromAddrPort(netip.AddrPortFrom(local, 0)),
		Control:   interfaceControl(interfaceIndex, false, false),
	}
	pcp := func(ctx context.Context, previous netip.AddrPort, lifetime uint32) (udpLease, error) {
		return requestPCP(ctx, dialer, gateway, local, port, nonce, previous, lifetime)
	}
	pmp := func(ctx context.Context, previous netip.AddrPort, lifetime uint32) (udpLease, error) {
		return requestNATPMP(ctx, dialer, gateway, port, previous, lifetime)
	}

	pcpCtx, cancel := context.WithTimeout(ctx, 650*time.Millisecond)
	lease, pcpErr := acquireLease(pcpCtx, pcp)
	cancel()
	if pcpErr == nil {
		return lease.endpoint, maintainLease(lease, pcp, endpointChanged), nil
	}
	lease, pmpErr := acquireLease(ctx, pmp)
	if pmpErr == nil {
		return lease.endpoint, maintainLease(lease, pmp, endpointChanged), nil
	}
	return netip.AddrPort{}, nil, errors.Join(fmt.Errorf("PCP: %w", pcpErr), fmt.Errorf("NAT-PMP: %w", pmpErr))
}

func acquireLease(ctx context.Context, request leaseRequest) (udpLease, error) {
	lease, err := request(ctx, netip.AddrPort{}, requestedLease)
	if err != nil {
		return udpLease{}, err
	}
	if lease.endpoint.Addr().Is4() && !publicAddress(lease.endpoint.Addr()) {
		deleteLease(request, lease.endpoint)
		return udpLease{}, ErrGatewayNotPublic
	}
	if !lease.endpoint.Addr().Is4() || lease.endpoint.Port() == 0 || lease.lifetime < 5*time.Second {
		deleteLease(request, lease.endpoint)
		return udpLease{}, errors.New("gateway did not grant a usable public IPv4 mapping")
	}
	return lease, nil
}

func maintainLease(lease udpLease, request leaseRequest, endpointChanged func()) func() {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer func() { deleteLease(request, lease.endpoint) }()
		delay := lease.lifetime / 2
		for {
			timer := time.NewTimer(delay)
			select {
			case <-ctx.Done():
				timer.Stop()
				return
			case <-timer.C:
			}

			if ctx.Err() != nil {
				return
			}
			// Let an in-flight router update finish before deleting the mapping.
			renew, stop := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
			updated, err := request(renew, lease.endpoint, requestedLease)
			stop()
			if err != nil || updated.lifetime == 0 {
				if errors.Is(err, ErrGatewayNotPublic) {
					endpointChanged()
				}
				delay = min(lease.lifetime/4, 30*time.Second)
				continue
			}
			if updated.endpoint != lease.endpoint {
				endpointChanged()
			}
			lease = updated
			delay = lease.lifetime / 2
		}
	}()
	return func() {
		cancel()
		<-done
	}
}

func deleteLease(request leaseRequest, endpoint netip.AddrPort) {
	ctx, cancel := context.WithTimeout(context.Background(), 750*time.Millisecond)
	defer cancel()
	_, _ = request(ctx, endpoint, 0)
}

func requestPCP(ctx context.Context, dialer *net.Dialer, gateway netip.AddrPort, local netip.Addr, port uint16, nonce [12]byte, previous netip.AddrPort, lifetime uint32) (udpLease, error) {
	var request [pcpMapSize]byte
	request[0], request[1] = 2, 1
	binary.BigEndian.PutUint32(request[4:8], lifetime)
	client := local.As16()
	copy(request[8:24], client[:])
	copy(request[24:36], nonce[:])
	request[36] = 17 // UDP
	binary.BigEndian.PutUint16(request[40:42], port)
	binary.BigEndian.PutUint16(request[42:44], previous.Port())
	suggested := previous.Addr()
	if !suggested.IsValid() {
		suggested = netip.IPv4Unspecified()
	}
	ip := suggested.As16()
	copy(request[44:], ip[:])

	reply, err := exchangeGateway(ctx, dialer, gateway, request[:], 0, func(packet []byte) bool {
		if len(packet) >= 4 && packet[0] == 0 && binary.BigEndian.Uint16(packet[2:4]) == 1 {
			return true // NAT-PMP Unsupported Version
		}
		if len(packet) < 24 || packet[0] != 2 || packet[1] != 0x81 {
			return false
		}
		if len(packet) == 24 {
			return packet[3] != 0
		}
		return len(packet) >= pcpMapSize && len(packet) <= 1100 && len(packet)%4 == 0 &&
			bytes.Equal(packet[24:36], nonce[:]) && packet[36] == 17 && binary.BigEndian.Uint16(packet[40:42]) == port
	})
	if err != nil {
		return udpLease{}, err
	}
	if reply[0] == 0 {
		return udpLease{}, errors.New("gateway supports NAT-PMP")
	}
	if reply[3] != 0 {
		return udpLease{}, fmt.Errorf("gateway rejected MAP with result %d", reply[3])
	}
	if lifetime == 0 {
		return udpLease{}, nil
	}
	addr := netip.AddrFrom16([16]byte(reply[44:60])).Unmap()
	return udpLease{
		netip.AddrPortFrom(addr, binary.BigEndian.Uint16(reply[42:44])),
		time.Duration(binary.BigEndian.Uint32(reply[4:8])) * time.Second,
	}, nil
}

func requestNATPMP(ctx context.Context, dialer *net.Dialer, gateway netip.AddrPort, port uint16, previous netip.AddrPort, lifetime uint32) (udpLease, error) {
	var external netip.Addr
	if lifetime != 0 {
		reply, err := exchangeNATPMP(ctx, dialer, gateway, []byte{0, 0}, 12, 0)
		if err != nil {
			return udpLease{}, err
		}
		external = netip.AddrFrom4([4]byte(reply[8:12]))
		if !publicAddress(external) {
			return udpLease{}, ErrGatewayNotPublic
		}
	}
	var request [12]byte
	request[1] = 1 // Map UDP
	binary.BigEndian.PutUint16(request[4:6], port)
	if lifetime != 0 {
		binary.BigEndian.PutUint16(request[6:8], previous.Port())
	}
	binary.BigEndian.PutUint32(request[8:12], lifetime)
	reply, err := exchangeNATPMP(ctx, dialer, gateway, request[:], 16, port)
	if err != nil || lifetime == 0 {
		return udpLease{}, err
	}
	return udpLease{
		netip.AddrPortFrom(external, binary.BigEndian.Uint16(reply[10:12])),
		time.Duration(binary.BigEndian.Uint32(reply[12:16])) * time.Second,
	}, nil
}

func exchangeNATPMP(ctx context.Context, dialer *net.Dialer, gateway netip.AddrPort, request []byte, size int, port uint16) ([]byte, error) {
	reply, err := exchangeGateway(ctx, dialer, gateway, request, 250*time.Millisecond, func(packet []byte) bool {
		if len(packet) < 8 || packet[0] != 0 || packet[1] != request[1]|0x80 {
			return false
		}
		if len(packet) == 8 {
			return binary.BigEndian.Uint16(packet[2:4]) != 0
		}
		return len(packet) == size && (port == 0 || binary.BigEndian.Uint16(packet[8:10]) == port)
	})
	if err != nil {
		return nil, err
	}
	if result := binary.BigEndian.Uint16(reply[2:4]); result != 0 {
		return nil, fmt.Errorf("gateway rejected request with result %d", result)
	}
	return reply, nil
}

func exchangeGateway(ctx context.Context, dialer *net.Dialer, gateway netip.AddrPort, request []byte, retry time.Duration, matches func([]byte) bool) ([]byte, error) {
	socket, err := dialer.DialContext(ctx, "udp4", gateway.String())
	if err != nil {
		return nil, err
	}
	defer socket.Close()
	stop := context.AfterFunc(ctx, func() { _ = socket.Close() })
	defer stop()

	deadline, ok := ctx.Deadline()
	if !ok {
		deadline = time.Now().Add(2 * time.Second)
	}
	var buffer [1101]byte // One byte beyond the maximum PCP message size.
	for ctx.Err() == nil && time.Now().Before(deadline) {
		until := deadline
		if retry > 0 {
			until = time.Now().Add(retry)
			if deadline.Before(until) {
				until = deadline
			}
			retry *= 2
		}
		if err := socket.SetDeadline(until); err != nil {
			return nil, err
		}
		if _, err := socket.Write(request); err != nil {
			return nil, err
		}
		for {
			n, err := socket.Read(buffer[:])
			if err != nil {
				if netErr, ok := err.(net.Error); ok && netErr.Timeout() {
					break
				}
				if ctx.Err() != nil {
					return nil, ctx.Err()
				}
				return nil, err
			}
			if matches(buffer[:n]) {
				return buffer[:n], nil
			}
		}
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return nil, errors.New("gateway did not respond")
}
