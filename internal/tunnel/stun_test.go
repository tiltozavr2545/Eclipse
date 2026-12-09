package tunnel

import (
	"bytes"
	"encoding/binary"
	"errors"
	"net"
	"testing"
	"time"
)

// startFakeSTUNServer runs a deterministic loopback STUN server that answers
// every valid Binding request with a correct Binding response echoing the
// request transaction ID and the observed source address, and echoes back any
// other datagram verbatim. corrupt, when non-nil, mutates the response bytes
// before they are sent so negative paths can be exercised.
func startFakeSTUNServer(t *testing.T, corrupt func([]byte)) *net.UDPAddr {
	t.Helper()
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	go func() {
		buf := make([]byte, 1500)
		for {
			n, from, err := conn.ReadFromUDP(buf)
			if err != nil {
				return
			}
			resp, ok := fakeSTUNResponse(buf[:n], from)
			if !ok {
				// Echo non-STUN datagrams to prove the socket carries UDP after discovery.
				if _, err := conn.WriteToUDP(buf[:n], from); err != nil {
					return
				}
				continue
			}
			if corrupt != nil {
				corrupt(resp)
			}
			if _, err := conn.WriteToUDP(resp, from); err != nil {
				return
			}
		}
	}()
	return conn.LocalAddr().(*net.UDPAddr)
}

func fakeSTUNResponse(req []byte, from *net.UDPAddr) ([]byte, bool) {
	if len(req) != stunHeaderSize ||
		binary.BigEndian.Uint16(req[0:2]) != stunBindingRequest ||
		binary.BigEndian.Uint32(req[4:8]) != stunMagicCookie {
		return nil, false
	}
	resp := make([]byte, stunHeaderSize+12)
	binary.BigEndian.PutUint16(resp[0:2], stunBindingResponse)
	binary.BigEndian.PutUint16(resp[2:4], 12) // one 12-byte attribute
	binary.BigEndian.PutUint32(resp[4:8], stunMagicCookie)
	copy(resp[8:20], req[8:20]) // echo the transaction ID
	// XOR-MAPPED-ADDRESS attribute: type, length=8, reserved, family, port, address.
	binary.BigEndian.PutUint16(resp[20:22], stunAttrXORMappedAddress)
	binary.BigEndian.PutUint16(resp[22:24], 8)
	resp[25] = 0x01 // IPv4 family
	ip := from.IP.To4()
	if ip == nil {
		return nil, false
	}
	binary.BigEndian.PutUint16(resp[26:28], uint16(from.Port)^uint16(stunMagicCookie>>16))
	binary.BigEndian.PutUint32(resp[28:32], binary.BigEndian.Uint32(ip)^stunMagicCookie)
	return resp, true
}

func newLoopbackUDPConn(t *testing.T) *net.UDPConn {
	t.Helper()
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

func TestBindingDiscoveryHappyPath(t *testing.T) {
	server := startFakeSTUNServer(t, nil)
	client := newLoopbackUDPConn(t)

	before := client.LocalAddr().String()
	mapped, err := BindingDiscovery(client, server, 2*time.Second)
	if err != nil {
		t.Fatalf("discovery failed: %v", err)
	}
	local := client.LocalAddr().(*net.UDPAddr)
	if !mapped.IP.Equal(local.IP) || mapped.Port != local.Port {
		t.Fatalf("mapped address %v does not match socket identity %v", mapped, local)
	}
	// The helper must not close or replace the socket: same port, still usable.
	if client.LocalAddr().String() != before {
		t.Fatalf("socket port changed: %s -> %s", before, client.LocalAddr())
	}

	// The same socket must still carry plain UDP afterwards.
	if err := client.SetDeadline(time.Now().Add(2 * time.Second)); err != nil {
		t.Fatal(err)
	}
	payload := []byte("eclipse post-discovery")
	if _, err := client.WriteToUDP(payload, server); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, len(payload))
	n, from, err := client.ReadFromUDP(buf)
	if err != nil || !bytes.Equal(buf[:n], payload) || !from.IP.Equal(server.IP) || from.Port != server.Port {
		t.Fatalf("post-discovery UDP failed: %q from %v, err=%v", buf[:n], from, err)
	}
}

func TestBindingDiscoveryRejectsBadResponses(t *testing.T) {
	tests := []struct {
		name    string
		corrupt func([]byte)
	}{
		{"transaction ID mismatch", func(resp []byte) { resp[19] ^= 0xff }},
		{"wrong message type", func(resp []byte) { resp[1] ^= 0xff }},
		{"wrong cookie", func(resp []byte) { resp[7] ^= 0xff }},
		{"oversized header length", func(resp []byte) { binary.BigEndian.PutUint16(resp[2:4], 100) }},
		{"attribute length mismatch", func(resp []byte) { binary.BigEndian.PutUint16(resp[22:24], 12) }},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			server := startFakeSTUNServer(t, tc.corrupt)
			client := newLoopbackUDPConn(t)
			start := time.Now()
			mapped, err := BindingDiscovery(client, server, time.Second)
			if err == nil {
				t.Fatalf("accepted corrupt response as mapped address %v", mapped)
			}
			if !errors.Is(err, ErrSTUNTimeout) && !errors.Is(err, ErrSTUNBadResponse) {
				t.Fatalf("unexpected error: %v", err)
			}
			if elapsed := time.Since(start); elapsed > 5*time.Second {
				t.Fatalf("discovery was not bounded: %v", elapsed)
			}
			// The socket must remain open and usable despite the rejection.
			if client.LocalAddr() == nil {
				t.Fatal("socket unusable after rejection")
			}
		})
	}
}

func TestParseBindingResponseSourceValidation(t *testing.T) {
	server := &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 3478}
	var txID [12]byte
	for i := range txID {
		txID[i] = byte(i)
	}
	msg, ok := fakeSTUNResponse(bindingRequestWithTxID(&txID), &net.UDPAddr{IP: server.IP, Port: 40000})
	if !ok {
		t.Fatal("fake STUN response generation failed")
	}
	// Correct source, correct transaction ID: accepted.
	if _, ok := parseBindingResponse(msg, &net.UDPAddr{IP: server.IP, Port: server.Port}, server.IP.To4(), server.Port, &txID); !ok {
		t.Fatal("valid response rejected")
	}
	// Foreign source port must be rejected.
	if _, ok := parseBindingResponse(msg, &net.UDPAddr{IP: server.IP, Port: server.Port + 1}, server.IP.To4(), server.Port, &txID); ok {
		t.Fatal("foreign source port accepted")
	}
	// Foreign source address must be rejected.
	if _, ok := parseBindingResponse(msg, &net.UDPAddr{IP: net.IPv4(10, 0, 0, 1), Port: server.Port}, server.IP.To4(), server.Port, &txID); ok {
		t.Fatal("foreign source address accepted")
	}
}

func bindingRequestWithTxID(txID *[12]byte) []byte {
	req := make([]byte, stunHeaderSize)
	binary.BigEndian.PutUint16(req[0:2], stunBindingRequest)
	binary.BigEndian.PutUint32(req[4:8], stunMagicCookie)
	copy(req[8:20], txID[:])
	return req
}
