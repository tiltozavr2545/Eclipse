package tunnel

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"fmt"
	"io"
	"net/netip"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/amnezia-vpn/amneziawg-go/v3/conn"
	"github.com/amnezia-vpn/amneziawg-go/v3/device"
	"github.com/amnezia-vpn/amneziawg-go/v3/tun/netstack"
)

type testPeer struct {
	addr netip.Addr
	port uint16
	key  *ecdh.PrivateKey
	dev  *device.Device
	net  *netstack.Net
}

func newTestPeer(t *testing.T, address string) testPeer {
	t.Helper()
	p := testPeer{addr: netip.MustParseAddr(address)}
	var err error
	p.key, err = ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tun, stack, err := netstack.CreateNetTUN([]netip.Addr{p.addr}, nil, 1420)
	if err != nil {
		t.Fatal(err)
	}
	p.net = stack
	p.dev = device.NewDevice(tun, conn.NewDefaultBind(), device.NewLogger(device.LogLevelSilent, ""))
	t.Cleanup(p.dev.Close)
	if err := p.dev.IpcSet(fmt.Sprintf("private_key=%x\nlisten_port=0\n", p.key.Bytes())); err != nil {
		t.Fatal(err)
	}
	if err := p.dev.Up(); err != nil {
		t.Fatal(err)
	}
	state, err := p.dev.IpcGet()
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(state, "\n") {
		if port, ok := strings.CutPrefix(line, "listen_port="); ok {
			value, err := strconv.ParseUint(port, 10, 16)
			if err == nil && value != 0 {
				p.port = uint16(value)
				return p
			}
		}
	}
	t.Fatal("tunnel did not select a UDP port")
	return testPeer{}
}

func TestUserspaceTunnel(t *testing.T) {
	alice, bob := newTestPeer(t, "10.77.0.1"), newTestPeer(t, "10.77.0.2")
	for _, pair := range [][2]testPeer{{alice, bob}, {bob, alice}} {
		local, remote := pair[0], pair[1]
		config := fmt.Sprintf("public_key=%x\nallowed_ip=%s/32\nendpoint=127.0.0.1:%d\n",
			remote.key.PublicKey().Bytes(), remote.addr, remote.port)
		if err := local.dev.IpcSet(config); err != nil {
			t.Fatal(err)
		}
	}

	t.Run("TCP", func(t *testing.T) { testTCP(t, alice, bob) })
	t.Run("UDP", func(t *testing.T) { testUDP(t, alice, bob) })
}

func testTCP(t *testing.T, alice, bob testPeer) {
	target := netip.AddrPortFrom(bob.addr, 7788)
	listener, err := bob.net.ListenTCPAddrPort(target)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	const payload = "eclipse test"
	sent := make(chan error, 1)
	go func() {
		accepted, err := listener.Accept()
		if err == nil {
			defer accepted.Close()
			accepted.SetWriteDeadline(time.Now().Add(5 * time.Second))
			_, err = io.WriteString(accepted, payload)
		}
		sent <- err
	}()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	client, err := alice.net.DialContextTCPAddrPort(ctx, target)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	deadline, _ := ctx.Deadline()
	client.SetReadDeadline(deadline)
	reply := make([]byte, len(payload))
	if _, err := io.ReadFull(client, reply); err != nil || string(reply) != payload {
		t.Fatalf("unexpected tunnel payload %q: %v", reply, err)
	}
	if err := <-sent; err != nil {
		t.Fatal(err)
	}
}

func testUDP(t *testing.T, alice, bob testPeer) {
	target := netip.AddrPortFrom(bob.addr, 7789)
	server, err := bob.net.ListenUDPAddrPort(target)
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	client, err := alice.net.DialUDPAddrPort(netip.AddrPort{}, target)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	deadline := time.Now().Add(5 * time.Second)
	if err := server.SetDeadline(deadline); err != nil {
		t.Fatal(err)
	}
	if err := client.SetDeadline(deadline); err != nil {
		t.Fatal(err)
	}
	const payload = "eclipse test"
	buffer := make([]byte, len(payload)+1)
	if _, err := client.Write([]byte(payload)); err != nil {
		t.Fatal(err)
	}
	n, from, err := server.ReadFrom(buffer)
	if err != nil || string(buffer[:n]) != payload {
		t.Fatalf("unexpected UDP request: %q, %v", buffer[:n], err)
	}
	if _, err := server.WriteTo(buffer[:n], from); err != nil {
		t.Fatal(err)
	}
	n, err = client.Read(buffer)
	if err != nil || string(buffer[:n]) != payload {
		t.Fatalf("unexpected UDP response: %q, %v", buffer[:n], err)
	}
}
