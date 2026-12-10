package tunnel

import (
	"net"
	"net/netip"
	"testing"

	"golang.org/x/sys/unix"
)

func TestInterfaceBoundInvitation(t *testing.T) {
	iface, err := net.InterfaceByName("lo0")
	if err != nil {
		t.Fatalf("loopback interface not found: %v", err)
	}
	for _, family := range []struct {
		name      string
		address   string
		level     int
		option    int
		multicast bool
	}{
		{"IPv4", "127.0.0.1:0", unix.IPPROTO_IP, unix.IP_BOUND_IF, true},
		{"IPv6", "[::1]:0", unix.IPPROTO_IPV6, unix.IPV6_BOUND_IF, false},
	} {
		t.Run(family.name, func(t *testing.T) {
			socket, err := listenInterfaceUDP(t.Context(), netip.MustParseAddrPort(family.address), iface.Index, family.multicast)
			if err != nil {
				t.Fatalf("listen on lo0: %v", err)
			}
			t.Cleanup(func() { _ = socket.Close() })

			raw, err := socket.SyscallConn()
			if err != nil {
				t.Fatal(err)
			}
			var bound int
			var optionErr error
			if err := raw.Control(func(fd uintptr) {
				bound, optionErr = unix.GetsockoptInt(int(fd), family.level, family.option)
			}); err != nil {
				t.Fatal(err)
			}
			if optionErr != nil {
				t.Fatalf("read bound interface: %v", optionErr)
			}
			if bound != iface.Index {
				t.Fatalf("bound interface is %d, want lo0 index %d", bound, iface.Index)
			}

			host, guest := openTestInvitation(t, socket, false)
			t.Run("TCP", func(t *testing.T) { testTCP(t, host, guest) })
			t.Run("UDP", func(t *testing.T) { testUDP(t, host, guest) })
		})
	}
}
