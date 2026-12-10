package tunnel

import (
	"context"
	"errors"
	"math/bits"

	"golang.org/x/sys/windows"
)

func ipv6InterfaceIndex(ctx context.Context, index int) (int, error) {
	first, err := windowsAdapters(ctx, windows.AF_UNSPEC, 0)
	if err != nil {
		return 0, err
	}
	for adapter := first; adapter != nil; adapter = adapter.Next {
		// Match the index net.Interfaces chooses for this adapter.
		goIndex := adapter.IfIndex
		if goIndex == 0 {
			goIndex = adapter.Ipv6IfIndex
		}
		if int(goIndex) == index && adapter.Ipv6IfIndex != 0 {
			return int(adapter.Ipv6IfIndex), nil
		}
	}
	return 0, errors.New("no IPv6 index for interface")
}

func setSocketInterface(fd uintptr, index int, ipv6, multicast bool) error {
	// Both Winsock unicast interface options have the same option number.
	const unicastInterface = 31
	socket := windows.Handle(fd)
	if ipv6 {
		return windows.SetsockoptInt(socket, windows.IPPROTO_IPV6, unicastInterface, index)
	}
	// Winsock expects IPv4 interface indices in network byte order.
	option := int(bits.ReverseBytes32(uint32(index)))
	if err := windows.SetsockoptInt(socket, windows.IPPROTO_IP, unicastInterface, option); err != nil {
		return err
	}
	if multicast {
		return windows.SetsockoptInt(socket, windows.IPPROTO_IP, windows.IP_MULTICAST_IF, option)
	}
	return nil
}
