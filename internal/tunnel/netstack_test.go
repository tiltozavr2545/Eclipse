package tunnel

import (
	"context"
	"io"
	"net"
	"net/netip"
	"testing"
	"time"

	"github.com/amnezia-vpn/amneziawg-go/v3/tun/netstack"
)

type testPeer struct {
	addr netip.Addr
	net  *netstack.Net
}

func openTestTunnel(t *testing.T) (testPeer, testPeer) {
	t.Helper()
	hostSocket := newLoopbackUDPConn(t)
	guestSocket := newLoopbackUDPConn(t)
	endpoint := hostSocket.LocalAddr().(*net.UDPAddr).AddrPort()
	line, key, invitation, err := NewInvitation(endpoint)
	if err != nil {
		t.Fatal(err)
	}
	code, err := ParsePeerCode(line)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := guestSocket.WriteToUDPAddrPort(make([]byte, joinSize), endpoint); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	type directPeer struct {
		stack *netstack.Net
		stop  func()
		err   error
	}
	hostReady := make(chan directPeer, 1)
	go func() {
		stack, stop, err := AcceptInvitation(ctx, hostSocket, key, invitation)
		hostReady <- directPeer{stack, stop, err}
	}()
	guestStack, stopGuest, guestErr := JoinInvitation(ctx, guestSocket, code)
	hostPeer := <-hostReady
	if hostPeer.stop != nil {
		t.Cleanup(hostPeer.stop)
	}
	if stopGuest != nil {
		t.Cleanup(stopGuest)
	}
	if guestErr != nil || hostPeer.err != nil {
		t.Fatalf("direct connection: host %v, guest %v", hostPeer.err, guestErr)
	}
	return testPeer{vHostAddr, hostPeer.stack}, testPeer{vGuestAddr, guestStack}
}

func TestUserspaceTunnel(t *testing.T) {
	alice, bob := openTestTunnel(t)
	t.Run("TCP", func(t *testing.T) { testTCP(t, alice, bob) })
	t.Run("UDP", func(t *testing.T) { testUDP(t, alice, bob) })
}

func testTCP(t *testing.T, alice, bob testPeer) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	deadline, _ := ctx.Deadline()
	target := netip.AddrPortFrom(bob.addr, 7788)
	listener, err := bob.net.ListenTCPAddrPort(target)
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	echo, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer echo.Close()
	_ = echo.SetDeadline(deadline)
	bridgeDone := make(chan error, 1)
	go func() {
		bridgeDone <- bridgeTCP(ctx, listener, func(ctx context.Context) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "tcp4", echo.Addr().String())
		})
	}()
	const payload = "eclipse test"
	sent := make(chan error, 1)
	go func() {
		conn, err := echo.AcceptTCP()
		if err == nil {
			defer conn.Close()
			_ = conn.SetDeadline(deadline)
			_, err = io.Copy(conn, conn)
		}
		sent <- err
	}()

	client, err := alice.net.DialContextTCPAddrPort(ctx, target)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	_ = client.SetDeadline(deadline)
	if _, err := io.WriteString(client, payload); err != nil {
		t.Fatal(err)
	}
	if err := client.CloseWrite(); err != nil {
		t.Fatal(err)
	}
	reply, err := io.ReadAll(client)
	if err != nil || string(reply) != payload {
		t.Fatalf("unexpected tunnel payload %q: %v", reply, err)
	}
	if err := <-sent; err != nil {
		t.Fatal(err)
	}
	cancel()
	select {
	case <-bridgeDone:
	case <-time.After(time.Second):
		t.Fatal("TCP bridge did not close on cancellation")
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
	// Exercise the same native UDP hop used to reach Sunshine.
	echo := newLoopbackUDPConn(t)
	_ = echo.SetDeadline(deadline)
	outbound, err := net.DialUDP("udp4", nil, echo.LocalAddr().(*net.UDPAddr))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithDeadline(context.Background(), deadline)
	defer cancel()
	bridgeDone := make(chan error, 1)
	go func() { bridgeDone <- bridgeUDP(ctx, server, outbound) }()
	const payload = "eclipse test"
	buffer := make([]byte, len(payload)+1)
	if _, err := client.Write([]byte(payload)); err != nil {
		t.Fatal(err)
	}
	n, from, err := echo.ReadFromUDP(buffer)
	if err != nil || string(buffer[:n]) != payload {
		t.Fatalf("unexpected UDP request: %q, %v", buffer[:n], err)
	}
	if _, err := echo.WriteToUDP(buffer[:n], from); err != nil {
		t.Fatal(err)
	}
	n, err = client.Read(buffer)
	if err != nil || string(buffer[:n]) != payload {
		t.Fatalf("unexpected UDP response: %q, %v", buffer[:n], err)
	}
	cancel()
	select {
	case <-bridgeDone:
	case <-time.After(time.Second):
		t.Fatal("UDP bridge did not close on cancellation")
	}
}
