package tunnel

import (
	"bytes"
	"context"
	"encoding/binary"
	"net"
	"net/netip"
	"testing"
	"time"
)

func TestGatewayUDPMapping(t *testing.T) {
	const internalPort, externalPort = 41000, 42000
	external := netip.MustParseAddr("203.0.113.17")
	for _, protocol := range []string{"PCP", "NAT-PMP"} {
		t.Run(protocol, func(t *testing.T) {
			server := newLoopbackUDPConn(t)
			gateway := server.LocalAddr().(*net.UDPAddr).AddrPort()
			requests := make(chan []byte, 12)
			go func() {
				var packet [128]byte
				for {
					n, from, err := server.ReadFromUDPAddrPort(packet[:])
					if err != nil {
						return
					}
					req := bytes.Clone(packet[:n])
					requests <- req
					var reply []byte
					switch {
					case n == 60 && req[0] == 2 && req[1] == 1:
						if protocol == "NAT-PMP" {
							reply = []byte{0, 0x81, 0, 1, 0, 0, 0, 1}
							break
						}
						reply = make([]byte, 60)
						reply[0], reply[1] = 2, 0x81
						copy(reply[4:8], req[4:8])
						copy(reply[24:42], req[24:42])
						binary.BigEndian.PutUint16(reply[42:44], externalPort)
						ip := external.As16()
						copy(reply[44:], ip[:])
						// Ignore a reply for a different nonce from the same gateway.
						reply[24] ^= 0x80
						_, _ = server.WriteToUDPAddrPort(reply, from)
						reply[24] ^= 0x80
					case n == 2 && req[0] == 0 && req[1] == 0:
						reply = make([]byte, 12)
						reply[1] = 0x80
						copy(reply[8:], external.AsSlice())
					case n == 12 && req[0] == 0 && req[1] == 1:
						reply = make([]byte, 16)
						reply[1] = 0x81
						copy(reply[8:10], req[4:6])
						binary.BigEndian.PutUint16(reply[10:12], externalPort)
						copy(reply[12:], req[8:12])
					default:
						continue
					}
					_, _ = server.WriteToUDPAddrPort(reply, from)
				}
			}()

			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			endpoint, release, err := mapGatewayUDP(ctx, gateway, gateway.Addr(), internalPort, 0, func() {})
			if err != nil {
				t.Fatal(err)
			}
			release()
			if want := netip.AddrPortFrom(external, externalPort); endpoint != want {
				t.Fatalf("mapped endpoint = %s, want %s", endpoint, want)
			}
			wantRequests := 2
			if protocol == "NAT-PMP" {
				wantRequests = 4
			}
			if len(requests) != wantRequests {
				t.Fatalf("received %d requests, want %d", len(requests), wantRequests)
			}

			probe := <-requests
			if protocol == "PCP" {
				deletion := <-requests
				if binary.BigEndian.Uint32(probe[4:8]) != requestedLease || probe[36] != 17 ||
					binary.BigEndian.Uint16(probe[40:42]) != internalPort ||
					netip.AddrFrom16([16]byte(probe[8:24])).Unmap() != gateway.Addr() {
					t.Fatalf("invalid PCP MAP request: %x", probe)
				}
				if !bytes.Equal(probe[24:42], deletion[24:42]) || binary.BigEndian.Uint32(deletion[4:8]) != 0 ||
					binary.BigEndian.Uint16(deletion[42:44]) != externalPort {
					t.Fatalf("invalid PCP MAP deletion: %x", deletion)
				}
				return
			}

			address, create, deletion := <-requests, <-requests, <-requests
			if !bytes.Equal(address, []byte{0, 0}) || binary.BigEndian.Uint32(create[8:12]) != requestedLease ||
				binary.BigEndian.Uint16(create[4:6]) != internalPort || !bytes.Equal(create[:6], deletion[:6]) ||
				binary.BigEndian.Uint16(deletion[6:8]) != 0 || binary.BigEndian.Uint32(deletion[8:12]) != 0 {
				t.Fatalf("invalid NAT-PMP exchange: address %x, create %x, delete %x", address, create, deletion)
			}
		})
	}
}

func TestGatewayLeaseRenewsThenDeletes(t *testing.T) {
	first := netip.MustParseAddrPort("203.0.113.17:42000")
	renewed := netip.MustParseAddrPort("203.0.113.17:42001")
	type request struct {
		endpoint netip.AddrPort
		lifetime uint32
	}
	requests := make(chan request, 2)
	changed, invalidate := context.WithCancel(t.Context())
	defer invalidate()
	release := maintainLease(udpLease{first, 40 * time.Millisecond}, func(_ context.Context, endpoint netip.AddrPort, lifetime uint32) (udpLease, error) {
		requests <- request{endpoint, lifetime}
		return udpLease{renewed, time.Hour}, nil
	}, invalidate)
	t.Cleanup(release)
	select {
	case renewal := <-requests:
		if renewal != (request{first, requestedLease}) {
			t.Fatalf("unexpected renewal: %+v", renewal)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("lease was not renewed")
	}
	select {
	case <-changed.Done():
	case <-time.After(time.Second):
		t.Fatal("changed endpoint did not invalidate the advertised mapping")
	}
	release()
	if len(requests) != 1 {
		t.Fatal("lease was not deleted exactly once")
	}
	if deletion := <-requests; deletion != (request{renewed, 0}) {
		t.Fatalf("unexpected deletion: %+v", deletion)
	}
}
