package tunnel

import (
	"crypto/ecdh"
	"fmt"
	"net"
	"net/netip"

	"github.com/amnezia-vpn/amneziawg-go/v3/device"
	"github.com/amnezia-vpn/amneziawg-go/v3/tun/netstack"
)

const (
	// A 1200-byte inner packet plus the UDP, IPv6 and AmneziaWG headers
	// fits within a 1280-byte outer IP packet.
	tunnelMTU = 1200
	// StreamPacketSize leaves room for the inner IP, UDP and media headers.
	StreamPacketSize = 1088
)

// startPeer brings up a WireGuard session using the selected socket.
func startPeer(socket *net.UDPConn, local, remote netip.Addr, key *ecdh.PrivateKey, remoteKey, secret [32]byte, endpoint netip.AddrPort, host bool) (*netstack.Net, *device.Device, error) {
	if socket == nil {
		return nil, nil, fmt.Errorf("tunnel: missing UDP socket")
	}
	fail := func(err error) (*netstack.Net, *device.Device, error) {
		_ = socket.Close()
		return nil, nil, err
	}
	if !local.Is4() || !remote.Is4() || !endpoint.IsValid() || endpoint.Port() == 0 {
		return fail(fmt.Errorf("tunnel addresses must be IPv4 and peer endpoint must be valid"))
	}
	if key == nil || key.Curve() != ecdh.X25519() {
		return fail(fmt.Errorf("tunnel: expected X25519 private key"))
	}
	tuneUDP(socket)
	tun, stack, err := netstack.CreateNetTUN([]netip.Addr{local}, nil, tunnelMTU)
	if err != nil {
		return fail(fmt.Errorf("create netstack tun: %w", err))
	}
	dev := device.NewDevice(tun, NewDirectBind(socket), device.NewLogger(device.LogLevelSilent, ""))
	cfg := fmt.Sprintf("private_key=%x\npublic_key=%x\npreshared_key=%x\nallowed_ip=%s/32\nendpoint=%s\n",
		key.Bytes(), remoteKey, secret, remote, endpoint)
	if !host {
		cfg += "persistent_keepalive_interval=2\n"
	}
	if err := dev.IpcSet(cfg); err != nil {
		dev.Close()
		return fail(fmt.Errorf("ipc set peer config: %w", err))
	}
	if err := dev.Up(); err != nil {
		dev.Close()
		return fail(fmt.Errorf("bring up device: %w", err))
	}
	return stack, dev, nil
}
