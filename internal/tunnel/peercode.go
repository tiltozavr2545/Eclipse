package tunnel

import (
	"encoding/base64"
	"encoding/binary"
	"errors"
	"net/netip"
	"slices"
	"strings"
)

const (
	peerCodePrefix = "eclipse2:"
	multiEndpoint  = 0
	maxEndpoints   = 6
	keyBytes       = 64
)

// PeerCode is a self-contained invitation with the host's public key and a
// single-use authorization secret shared across all advertised endpoints.
type PeerCode struct {
	Endpoints []netip.AddrPort
	HostKey   [32]byte
	Secret    [32]byte
}

var errPeerCode = errors.New("tunnel: invalid peer code")

// The multi-endpoint header precedes at most six IPv6 addresses and ports.
var maxPeerCodeLen = len(peerCodePrefix) + base64.RawURLEncoding.EncodedLen(2+maxEndpoints*(1+16+2)+keyBytes)

// EncodePeerCode preserves the single-endpoint wire format. A zero family
// byte followed by a count introduces a list of endpoints in the same format.
func EncodePeerCode(code PeerCode) (string, error) {
	if len(code.Endpoints) == 0 || len(code.Endpoints) > maxEndpoints || code.HostKey == [32]byte{} || code.Secret == [32]byte{} {
		return "", errPeerCode
	}
	var body []byte
	if len(code.Endpoints) > 1 {
		body = append(body, multiEndpoint, byte(len(code.Endpoints)))
	}
	for i, endpoint := range code.Endpoints {
		if !validInvitationEndpoint(endpoint) || slices.Contains(code.Endpoints[:i], endpoint) {
			return "", errPeerCode
		}
		addr := endpoint.Addr()
		family := byte(6)
		if addr.Is4() {
			family = 4
		}
		body = append(body, family)
		body = append(body, addr.AsSlice()...)
		body = binary.BigEndian.AppendUint16(body, endpoint.Port())
	}
	body = append(body, code.HostKey[:]...)
	body = append(body, code.Secret[:]...)
	return peerCodePrefix + base64.RawURLEncoding.EncodeToString(body), nil
}

func validInvitationEndpoint(endpoint netip.AddrPort) bool {
	addr := endpoint.Addr()
	return endpoint.Port() != 0 && !addr.Is4In6() && addr.Zone() == "" && (addr.IsGlobalUnicast() || addr.IsLoopback())
}

// ParsePeerCode accepts both layouts and checks the length before allocating.
func ParsePeerCode(line string) (PeerCode, error) {
	var code PeerCode
	encoded, ok := strings.CutPrefix(line, peerCodePrefix)
	if !ok || len(line) > maxPeerCodeLen {
		return code, errPeerCode
	}
	body, err := base64.RawURLEncoding.Strict().DecodeString(encoded)
	if err != nil || len(body) <= keyBytes || base64.RawURLEncoding.EncodeToString(body) != encoded {
		return code, errPeerCode
	}
	count := 1
	if body[0] == multiEndpoint {
		count = int(body[1])
		body = body[2:]
		if count < 2 || count > maxEndpoints {
			return code, errPeerCode
		}
	}
	for range count {
		endpoint, rest := decodeInvitationEndpoint(body)
		if !validInvitationEndpoint(endpoint) || slices.Contains(code.Endpoints, endpoint) {
			return PeerCode{}, errPeerCode
		}
		code.Endpoints = append(code.Endpoints, endpoint)
		body = rest
	}
	if len(body) != keyBytes {
		return PeerCode{}, errPeerCode
	}
	copy(code.HostKey[:], body[:32])
	copy(code.Secret[:], body[32:])
	if code.HostKey == [32]byte{} || code.Secret == [32]byte{} {
		return PeerCode{}, errPeerCode
	}
	return code, nil
}

func decodeInvitationEndpoint(body []byte) (netip.AddrPort, []byte) {
	if len(body) <= keyBytes {
		return netip.AddrPort{}, nil
	}
	var size int
	switch body[0] {
	case 4:
		size = 4
	case 6:
		size = 16
	default:
		return netip.AddrPort{}, nil
	}
	end := 1 + size
	if len(body) < end+2+keyBytes {
		return netip.AddrPort{}, nil
	}
	addr, _ := netip.AddrFromSlice(body[1:end])
	return netip.AddrPortFrom(addr, binary.BigEndian.Uint16(body[end:end+2])), body[end+2:]
}
