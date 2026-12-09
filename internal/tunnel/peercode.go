package tunnel

import (
	"encoding/base64"
	"encoding/binary"
	"errors"
	"net/netip"
	"strings"
)

const peerCodePrefix = "eclipse1:"

// PeerCode is a compact, self-describing dial-in invitation:
// endpoint, ephemeral host X25519 key, and a single-use authorization secret.
type PeerCode struct {
	Endpoint netip.AddrPort
	HostKey  [32]byte
	Secret   [32]byte
}

var errPeerCode = errors.New("tunnel: invalid peer code")

// maxPeerCodeLen bounds the wire form before any allocation: prefix plus the
// base64 of the largest payload (family byte + 16-byte IPv6 + port + 64 key bytes).
var maxPeerCodeLen = len(peerCodePrefix) + base64.RawURLEncoding.EncodedLen(1+16+2+64)

func zero(k [32]byte) bool { return k == [32]byte{} }

// EncodePeerCode renders a PeerCode as "eclipse1:" + RawURL base64 of
// [family][address][port BE][hostKey][secret].
func EncodePeerCode(pc PeerCode) (string, error) {
	addr := pc.Endpoint.Addr()
	port := pc.Endpoint.Port()
	var fam byte
	var ip []byte
	switch {
	case addr.Is4():
		fam, ip = 4, addr.AsSlice()
	case addr.Is6() && !addr.Is4In6():
		fam, ip = 6, addr.AsSlice()
	default:
		return "", errPeerCode
	}
	if !(addr.IsGlobalUnicast() || addr.IsLoopback()) || addr.Zone() != "" || port == 0 || zero(pc.HostKey) || zero(pc.Secret) {
		return "", errPeerCode
	}
	buf := make([]byte, 0, 1+len(ip)+2+64)
	buf = append(buf, fam)
	buf = append(buf, ip...)
	buf = append(buf, byte(port>>8), byte(port))
	buf = append(buf, pc.HostKey[:]...)
	buf = append(buf, pc.Secret[:]...)
	return peerCodePrefix + base64.RawURLEncoding.EncodeToString(buf), nil
}

// ParsePeerCode reverses EncodePeerCode, enforcing exact payload lengths,
// canonical base64, nonzero port, unicast addresses, no zones, and no v4-mapped v6.
func ParsePeerCode(s string) (PeerCode, error) {
	var pc PeerCode
	if len(s) > maxPeerCodeLen || !strings.HasPrefix(s, peerCodePrefix) {
		return pc, errPeerCode
	}
	body := s[len(peerCodePrefix):]
	raw, err := base64.RawURLEncoding.DecodeString(body)
	if err != nil || base64.RawURLEncoding.EncodeToString(raw) != body {
		return pc, errPeerCode
	}
	if len(raw) == 0 {
		return pc, errPeerCode
	}
	var addressLength int
	switch raw[0] {
	case 4:
		addressLength = 4
	case 6:
		addressLength = 16
	default:
		return pc, errPeerCode
	}
	if len(raw) != 1+addressLength+2+64 {
		return pc, errPeerCode
	}
	end := 1 + addressLength
	addr, ok := netip.AddrFromSlice(raw[1:end])
	if !ok || !(addr.IsGlobalUnicast() || addr.IsLoopback()) || addr.Is4In6() {
		return pc, errPeerCode
	}
	port := binary.BigEndian.Uint16(raw[end : end+2])
	if port == 0 {
		return pc, errPeerCode
	}
	copy(pc.HostKey[:], raw[end+2:end+34])
	copy(pc.Secret[:], raw[end+34:])
	if zero(pc.HostKey) || zero(pc.Secret) {
		return pc, errPeerCode
	}
	pc.Endpoint = netip.AddrPortFrom(addr, port)
	return pc, nil
}
