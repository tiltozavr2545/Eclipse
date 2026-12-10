package tunnel

import (
	"context"
	"errors"
	"io"
	"net"
	"net/netip"
	"sync/atomic"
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
	return openTestInvitation(t, newLoopbackUDPConn(t), false)
}

func openTestInvitation(t *testing.T, hostSocket *net.UDPConn, multiple bool) (testPeer, testPeer) {
	t.Helper()
	endpoint := hostSocket.LocalAddr().(*net.UDPAddr).AddrPort()
	return openTestInvitationAt(t, hostSocket, endpoint, multiple)
}

func openTestInvitationAt(t *testing.T, hostSocket *net.UDPConn, endpoint netip.AddrPort, multiple bool) (testPeer, testPeer) {
	t.Helper()
	host := &HostListeners{paths: []hostPath{{socket: hostSocket, endpoint: endpoint}}}
	t.Cleanup(host.Close)
	if multiple {
		unreachable := newLoopbackUDPConn(t)
		// The first advertised address accepts UDP at the OS but never replies.
		other := newLoopbackUDPConn(t)
		host.paths = append([]hostPath{{socket: other, endpoint: unreachable.LocalAddr().(*net.UDPAddr).AddrPort()}}, host.paths...)
	}
	line, key, invitation, err := host.NewInvitation()
	if err != nil {
		t.Fatal(err)
	}
	code, err := ParsePeerCode(line)
	if err != nil {
		t.Fatal(err)
	}
	invalid, err := listenGuest(endpoint)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = invalid.Close() })
	if _, err := invalid.WriteToUDPAddrPort(make([]byte, joinSize), endpoint); err != nil {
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
		stack, stop, err := host.Accept(ctx, key, invitation)
		hostReady <- directPeer{stack, stop, err}
	}()
	guestStack, stopGuest, guestErr := JoinInvitation(ctx, code)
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
	if multiple && host.paths[0].socket != nil {
		t.Fatal("unused host socket is still open")
	}
	return testPeer{vHostAddr, hostPeer.stack}, testPeer{vGuestAddr, guestStack}
}

func TestEncryptedPeerProbeRecoversAfterPacketLoss(t *testing.T) {
	hostSocket := newLoopbackUDPConn(t)
	proxy := newLoopbackUDPConn(t)
	hostAddr := hostSocket.LocalAddr().(*net.UDPAddr).AddrPort()
	proxyAddr := proxy.LocalAddr().(*net.UDPAddr).AddrPort()
	var drop atomic.Bool
	go func() {
		var guest netip.AddrPort
		buffer := make([]byte, 65536)
		for {
			n, from, err := proxy.ReadFromUDPAddrPort(buffer)
			if err != nil {
				return
			}
			target := guest
			if from != hostAddr {
				guest = from
				target = hostAddr
			}
			if target.IsValid() && !drop.Load() {
				_, _ = proxy.WriteToUDPAddrPort(buffer[:n], target)
			}
		}
	}()

	host, guest := openTestInvitationAt(t, hostSocket, proxyAddr, false)
	if err := CheckPeer(t.Context(), host.net, true); err != nil {
		t.Fatalf("host could not verify the guest before packet loss: %v", err)
	}
	drop.Store(true)
	if err := CheckPeer(t.Context(), guest.net, false); err == nil {
		t.Fatal("confirmed a peer while all UDP packets were dropped")
	}
	drop.Store(false)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	for _, peer := range []struct {
		stack *netstack.Net
		host  bool
	}{{host.net, true}, {guest.net, false}} {
		for {
			err := CheckPeer(ctx, peer.stack, peer.host)
			if err == nil {
				break
			}
			if ctx.Err() != nil {
				t.Fatalf("existing tunnel did not recover: %v", err)
			}
		}
	}
}

func TestUserspaceTunnel(t *testing.T) {
	alice, bob := openTestTunnel(t)
	t.Run("TCP", func(t *testing.T) { testTCP(t, alice, bob) })
	t.Run("UDP", func(t *testing.T) { testUDP(t, alice, bob) })
}

func TestGuestBridgeRestartForwardsNewViewer(t *testing.T) {
	host, guest := openTestTunnel(t)
	const port = BundledStreamPort + 9
	hostListener, err := host.net.ListenUDPAddrPort(netip.AddrPortFrom(host.addr, port))
	if err != nil {
		t.Fatal(err)
	}
	defer hostListener.Close()

	echo := newLoopbackUDPConn(t)
	hostOutbound, err := net.DialUDP("udp4", nil, echo.LocalAddr().(*net.UDPAddr))
	if err != nil {
		t.Fatal(err)
	}
	defer hostOutbound.Close()
	hostDone := make(chan struct{})
	ctx, cancel := context.WithCancel(t.Context())
	go func() {
		defer close(hostDone)
		_ = bridgeUDP(ctx, hostListener, hostOutbound)
	}()
	defer func() {
		cancel()
		<-hostDone
	}()

	guestAddr := &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: port}
	first := newLoopbackUDPConn(t)
	second := newLoopbackUDPConn(t)
	for _, viewer := range []*net.UDPConn{first, second} {
		stopBridge, err := StartBridge(ctx, guest.net, false)
		if err != nil {
			t.Fatal(err)
		}
		defer stopBridge()
		deadline := time.Now().Add(2 * time.Second)
		_ = viewer.SetDeadline(deadline)
		_ = echo.SetDeadline(deadline)
		if _, err := viewer.WriteToUDP([]byte("viewer"), guestAddr); err != nil {
			t.Fatal(err)
		}
		var buffer [16]byte
		n, from, err := echo.ReadFromUDP(buffer[:])
		if err != nil || string(buffer[:n]) != "viewer" {
			t.Fatalf("host did not receive UDP from viewer: %q, %v", buffer[:n], err)
		}
		if _, err := echo.WriteToUDP([]byte("media"), from); err != nil {
			t.Fatal(err)
		}
		n, _, err = viewer.ReadFromUDP(buffer[:])
		if err != nil || string(buffer[:n]) != "media" {
			t.Fatalf("viewer did not receive host media: %q, %v", buffer[:n], err)
		}
		_ = viewer.Close()
		stopBridge()
	}
}

func TestInvitationFallsBackToReachableEndpoint(t *testing.T) {
	t.Run("IPv4", func(t *testing.T) {
		host, guest := openTestInvitation(t, newLoopbackUDPConn(t), true)
		testUDP(t, host, guest)
	})
	t.Run("IPv6", func(t *testing.T) {
		socket, err := net.ListenUDP("udp6", &net.UDPAddr{IP: net.IPv6loopback})
		if err != nil {
			t.Skipf("IPv6 loopback unavailable: %v", err)
		}
		t.Cleanup(func() { _ = socket.Close() })
		host, guest := openTestInvitation(t, socket, true)
		t.Run("TCP", func(t *testing.T) { testTCP(t, host, guest) })
		t.Run("UDP", func(t *testing.T) { testUDP(t, host, guest) })
	})
}

func TestInvitationReportsAChangedMapping(t *testing.T) {
	socket := newLoopbackUDPConn(t)
	mapping, invalidate := context.WithCancel(t.Context())
	defer invalidate()
	host := &HostListeners{paths: []hostPath{{socket: socket, endpoint: socket.LocalAddr().(*net.UDPAddr).AddrPort(), changed: mapping}}}
	t.Cleanup(host.Close)
	_, key, code, err := host.NewInvitation()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	time.AfterFunc(50*time.Millisecond, invalidate)
	if _, stop, err := host.Accept(ctx, key, code); !errors.Is(err, ErrHostEndpointChanged) {
		if stop != nil {
			stop()
		}
		t.Fatalf("Accept returned %v after the only mapping changed", err)
	}
	if _, _, _, err := host.NewInvitation(); !errors.Is(err, ErrHostEndpointChanged) {
		t.Fatalf("NewInvitation returned %v for the invalidated mapping", err)
	}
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
