package tunnel

import (
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"time"
)

// Minimal IPv4 STUN (RFC 5389) Binding discovery for Eclipse AmneziaWG direct
// streaming. The helper operates on an existing *net.UDPConn: it never closes
// or replaces the socket, so the same socket can later carry AmneziaWG traffic.

const stunMagicCookie = 0x2112A442

const (
	stunBindingRequest  = 0x0001
	stunBindingResponse = 0x0101

	stunAttrXORMappedAddress = 0x0020

	// stunHeaderSize is type(2) + length(2) + cookie(4) + transaction ID(12).
	stunHeaderSize     = 20
	stunAttrHeaderSize = 4
)

var (
	// ErrSTUNTimeout means no valid Binding response arrived within the bound wait.
	ErrSTUNTimeout = errors.New("stun: no valid binding response before deadline")
	// ErrSTUNBadResponse marks a datagram that arrived but failed validation.
	ErrSTUNBadResponse = errors.New("stun: malformed binding response")
)

// BindingDiscovery sends a STUN Binding request over conn (an already bound
// socket, typically the one the AmneziaWG receiver will reuse) toward server
// and returns the server-observed public address from the
// XOR-MAPPED-ADDRESS attribute. The wait is bounded by timeout. net.UDPConn
// exposes no deadline getter, so "restoring" means the read deadline is
// cleared (no deadline) before returning; callers that need a deadline should
// set it after discovery returns.
func BindingDiscovery(conn *net.UDPConn, server *net.UDPAddr, timeout time.Duration) (*net.UDPAddr, error) {
	if conn == nil {
		return nil, errors.New("stun: nil connection")
	}
	if server == nil || server.IP.To4() == nil {
		return nil, errors.New("stun: server must be an IPv4 address")
	}
	if timeout <= 0 {
		return nil, errors.New("stun: timeout must be positive")
	}
	serverIP4 := server.IP.To4()

	// Bound the wait; the deadline is cleared again before returning.
	if err := conn.SetReadDeadline(time.Now().Add(timeout)); err != nil {
		return nil, fmt.Errorf("stun: set read deadline: %w", err)
	}
	defer func() { _ = conn.SetReadDeadline(time.Time{}) }()

	var txID [12]byte
	if _, err := rand.Read(txID[:]); err != nil {
		return nil, fmt.Errorf("stun: generate transaction ID: %w", err)
	}
	request := make([]byte, stunHeaderSize)
	binary.BigEndian.PutUint16(request[0:2], stunBindingRequest)
	binary.BigEndian.PutUint32(request[4:8], stunMagicCookie)
	copy(request[8:20], txID[:])
	if _, err := conn.WriteToUDP(request, server); err != nil {
		return nil, fmt.Errorf("stun: send binding request: %w", err)
	}

	// Drain until the bounded deadline; datagrams that fail validation are
	// discarded (spoofed or unrelated traffic must not abort discovery).
	buf := make([]byte, 1500)
	for {
		n, from, err := conn.ReadFromUDP(buf)
		if err != nil {
			return nil, ErrSTUNTimeout
		}
		if addr, ok := parseBindingResponse(buf[:n], from, serverIP4, server.Port, &txID); ok {
			return addr, nil
		}
	}
}

// parseBindingResponse validates source, type, cookie, transaction ID, header
// and attribute lengths, and extracts the IPv4 XOR-MAPPED-ADDRESS.
func parseBindingResponse(msg []byte, from *net.UDPAddr, serverIP4 net.IP, serverPort int, txID *[12]byte) (*net.UDPAddr, bool) {
	// Source validation: the response must come from the STUN server we queried.
	srcIP4 := from.IP.To4()
	if srcIP4 == nil || !srcIP4.Equal(serverIP4) || from.Port != serverPort {
		return nil, false
	}
	if len(msg) < stunHeaderSize {
		return nil, false
	}
	if binary.BigEndian.Uint16(msg[0:2]) != stunBindingResponse {
		return nil, false
	}
	if binary.BigEndian.Uint32(msg[4:8]) != stunMagicCookie {
		return nil, false
	}
	// Random transaction ID validation.
	var gotTxID [12]byte
	copy(gotTxID[:], msg[8:20])
	if gotTxID != *txID {
		return nil, false
	}
	// Header length must be a multiple of 4 and cover exactly the payload.
	length := binary.BigEndian.Uint16(msg[2:4])
	if int(length)%stunAttrHeaderSize != 0 || len(msg) != stunHeaderSize+int(length) {
		return nil, false
	}

	// Walk attributes with 4-byte alignment enforcement.
	for off := stunHeaderSize; off+stunAttrHeaderSize <= len(msg); {
		attrType := binary.BigEndian.Uint16(msg[off : off+2])
		attrLen := int(binary.BigEndian.Uint16(msg[off+2 : off+4]))
		// Attributes are 4-byte aligned: pad the value length up before advancing.
		padded := (attrLen + 3) &^ 3
		if off+stunAttrHeaderSize+padded > len(msg) {
			return nil, false
		}
		if attrType == stunAttrXORMappedAddress {
			if attrLen != 8 {
				return nil, false // IPv4 XOR-MAPPED-ADDRESS value is exactly 8 bytes.
			}
			value := msg[off+stunAttrHeaderSize : off+stunAttrHeaderSize+attrLen]
			if value[0] != 0 || value[1] != 0x01 {
				return nil, false // reserved byte and IPv4 family (0x01)
			}
			port := binary.BigEndian.Uint16(value[2:4]) ^ uint16(stunMagicCookie>>16)
			ip := binary.BigEndian.Uint32(value[4:8]) ^ stunMagicCookie
			if port == 0 {
				return nil, false
			}
			return &net.UDPAddr{IP: net.IPv4(byte(ip>>24), byte(ip>>16&0xff), byte(ip>>8&0xff), byte(ip&0xff)), Port: int(port)}, true
		}
		off += stunAttrHeaderSize + padded
	}
	return nil, false
}
